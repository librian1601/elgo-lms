package opsbackup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// BackupOptions say what to back up and where to.
type BackupOptions struct {
	// Output is the archive to create. An existing file is never replaced.
	Output string
	// ConfigYAML is the content of elgo.yaml, with its secrets.
	ConfigYAML []byte
	ConfigMode ConfigMode
	// Passphrase is needed for ConfigEncrypted and is not stored.
	Passphrase  string
	DatabaseURL string
	// IncludeDump adds the content of the database, by means of pg_dump.
	IncludeDump bool
	Storage     storage.Options
	// IncludeStorage adds the content of the files of the local storage.
	IncludeStorage bool
	AppVersion     string
	Now            func() time.Time
}

// Backup writes an archive and returns its manifest. The archive appears under
// its name only once it is complete.
func Backup(ctx context.Context, options BackupOptions) (manifest Manifest, err error) {
	configContent, err := prepareConfig(options)
	if err != nil {
		return Manifest{}, fmt.Errorf("opsbackup.Backup: %w", err)
	}
	if options.IncludeStorage && options.Storage.Driver != storage.DriverLocal {
		return Manifest{}, errors.New("opsbackup.Backup: only the files of the local storage can be included; copy an S3 bucket with the tools of its provider")
	}
	if options.IncludeDump {
		if _, err = findTool("pg_dump"); err != nil {
			return Manifest{}, fmt.Errorf("opsbackup.Backup: %w", err)
		}
	}
	if _, err = os.Lstat(options.Output); err == nil {
		return Manifest{}, fmt.Errorf("opsbackup.Backup: %s: %w", options.Output, ErrExists)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return Manifest{}, fmt.Errorf("opsbackup.Backup: %w", err)
	}

	// CreateTemp makes it readable for its owner only.
	temp, err := os.CreateTemp(filepath.Dir(options.Output), ".elgo-backup-*.tmp")
	if err != nil {
		return Manifest{}, fmt.Errorf("opsbackup.Backup: %w", err)
	}
	defer func() {
		// After the rename there is nothing left to remove.
		if removeErr := os.Remove(temp.Name()); removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
			err = errors.Join(err, removeErr)
		}
	}()
	manifest, err = writeArchive(ctx, options, configContent, temp)
	if err == nil {
		err = temp.Sync()
	}
	if err = errors.Join(err, temp.Close()); err != nil {
		return Manifest{}, fmt.Errorf("opsbackup.Backup: %w", err)
	}
	if err = os.Rename(temp.Name(), options.Output); err != nil {
		return Manifest{}, fmt.Errorf("opsbackup.Backup: %w", err)
	}
	return manifest, nil
}

func prepareConfig(options BackupOptions) ([]byte, error) {
	switch options.ConfigMode {
	case ConfigRedacted:
		return redactConfig(options.ConfigYAML)
	case ConfigEncrypted:
		return encryptConfig(options.ConfigYAML, options.Passphrase)
	case ConfigPlain:
		return options.ConfigYAML, nil
	}
	return nil, fmt.Errorf("unknown config mode %q", options.ConfigMode)
}

func writeArchive(ctx context.Context, options BackupOptions, configContent []byte, out *os.File) (manifest Manifest, err error) {
	now := time.Now
	if options.Now != nil {
		now = options.Now
	}
	createdAt := now().UTC().Truncate(time.Second)
	w := newWriter(ctx, out, createdAt)
	manifest = Manifest{
		Format: Format, SchemaVersion: SchemaVersion, CreatedAt: createdAt,
		AppVersion: options.AppVersion, ConfigMode: options.ConfigMode,
	}
	if err = w.add(options.ConfigMode.path(), configContent); err != nil {
		return Manifest{}, err
	}
	if manifest.Database, err = writeDatabase(ctx, options, w); err != nil {
		return Manifest{}, err
	}
	// After the database: a file that is uploaded meanwhile is then at worst one
	// that no row mentions, rather than one that a row misses.
	listing, err := listStorage(ctx, options.Storage, options.IncludeStorage, w)
	if err != nil {
		return Manifest{}, err
	}
	if err = w.addJSON(storagePath, listing); err != nil {
		return Manifest{}, err
	}
	manifest.Storage = StorageSummary{
		Driver: listing.Driver, ObjectCount: len(listing.Objects), FilesIncluded: options.IncludeStorage,
	}
	for _, object := range listing.Objects {
		manifest.Storage.TotalBytes += object.Size
	}
	if err = w.finish(manifest); err != nil {
		return Manifest{}, err
	}
	manifest.Files = w.files
	return manifest, nil
}

func writeDatabase(ctx context.Context, options BackupOptions, w *writer) (summary DatabaseSummary, err error) {
	view, err := openSnapshot(ctx, options.DatabaseURL)
	if err != nil {
		return DatabaseSummary{}, err
	}
	defer func() { err = errors.Join(err, view.Close(ctx)) }()
	metadata, err := view.metadata(ctx)
	if err != nil {
		return DatabaseSummary{}, err
	}
	if err = w.addJSON(databasePath, metadata); err != nil {
		return DatabaseSummary{}, err
	}
	summary = DatabaseSummary{
		Dialect: metadata.Dialect, MigrationVersion: metadata.MigrationVersion,
		TableCounts: make(map[string]int64, len(metadata.Tables)),
	}
	for _, table := range metadata.Tables {
		summary.TableCounts[table.Name] = table.Rows
	}
	if !options.IncludeDump {
		return summary, nil
	}
	out, done, err := w.create(dumpPath)
	if err != nil {
		return DatabaseSummary{}, err
	}
	if err = view.dump(ctx, options.DatabaseURL, out); err != nil {
		return DatabaseSummary{}, err
	}
	done()
	summary.DumpIncluded, summary.DumpFile = true, dumpPath
	return summary, nil
}
