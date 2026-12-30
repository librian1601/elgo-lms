package opsbackup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// RestoreOptions say what to restore. Without a target, Restore only checks the
// archive.
type RestoreOptions struct {
	Input string
	// DryRun checks the archive and the targets and changes nothing.
	DryRun bool
	// Passphrase opens an encrypted elgo.yaml.
	Passphrase string
	// ConfigOut is where to write elgo.yaml.
	ConfigOut string
	// StorageDir is the directory of the local storage to fill.
	StorageDir string
	// RestoreDB loads the dump into an empty database.
	RestoreDB bool
	// DatabaseURL is that database. When empty, it is the one of the elgo.yaml in
	// the archive.
	DatabaseURL string
	// Force replaces existing files. It never applies to the database.
	Force bool
}

// Report says what an archive holds and what was, or would be, restored.
type Report struct {
	Manifest Manifest
	Actions  []Action
	Warnings []string
	// Done is false after a dry run.
	Done bool
}

// Action is one thing to restore.
type Action struct {
	What   string
	Target string
	// Blocker is why it cannot be done, or nil.
	Blocker error
}

// Restore checks the whole archive, then every target, and only then changes
// anything. After a dry run with an obstacle, the error names it as well.
func Restore(ctx context.Context, options RestoreOptions) (report Report, err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("opsbackup.Restore: %w", err)
		}
	}()
	a, err := openArchive(options.Input)
	if err != nil {
		return Report{}, err
	}
	defer func() { err = errors.Join(err, a.Close()) }()

	plan, err := newPlan(ctx, a, options)
	if err != nil {
		return Report{}, err
	}
	report = plan.report
	var blockers []error
	for _, action := range report.Actions {
		if action.Blocker != nil {
			blockers = append(blockers, action.Blocker)
		}
	}
	if len(blockers) > 0 {
		return report, errors.Join(blockers...)
	}
	if options.DryRun || len(report.Actions) == 0 {
		return report, nil
	}
	for _, step := range plan.steps {
		if err = step(ctx); err != nil {
			return report, err
		}
	}
	report.Done = true
	return report, nil
}

type plan struct {
	report Report
	steps  []func(context.Context) error
}

func (p *plan) add(what, target string, blocker error, step func(context.Context) error) {
	p.report.Actions = append(p.report.Actions, Action{What: what, Target: target, Blocker: blocker})
	p.steps = append(p.steps, step)
}

// newPlan reads and checks every file of the archive.
func newPlan(ctx context.Context, a *archive, options RestoreOptions) (*plan, error) {
	p := &plan{report: Report{Manifest: a.manifest}}
	configYAML, err := readConfig(ctx, a, options)
	if err != nil {
		return nil, err
	}
	var metadata databaseMetadata
	if err = readJSON(ctx, a, databasePath, &metadata); err != nil {
		return nil, err
	}
	var listing storageManifest
	if err = readJSON(ctx, a, storagePath, &listing); err != nil {
		return nil, err
	}
	if err = checkListing(a, listing); err != nil {
		return nil, err
	}
	for _, file := range a.manifest.Files {
		// The others were checked while they were read above.
		if file.Path == dumpPath || strings.HasPrefix(file.Path, objectsPrefix) {
			if err = a.verify(ctx, file.Path); err != nil {
				return nil, err
			}
		}
	}

	// The configuration comes last: with it, the server considers itself installed.
	if options.RestoreDB {
		p.planDatabase(ctx, a, configYAML, options)
	}
	if options.StorageDir != "" {
		p.planStorage(a, listing, options)
	}
	if options.ConfigOut != "" {
		p.planConfig(configYAML, options)
	}
	return p, nil
}

// readConfig returns elgo.yaml, or nil when it is encrypted and nobody asked
// for it.
func readConfig(ctx context.Context, a *archive, options RestoreOptions) ([]byte, error) {
	raw, err := a.read(ctx, a.manifest.ConfigMode.path(), maxConfigBytes)
	if err != nil {
		return nil, err
	}
	if a.manifest.ConfigMode == ConfigEncrypted {
		if options.Passphrase == "" && options.ConfigOut == "" && (!options.RestoreDB || options.DatabaseURL != "") {
			return nil, nil
		}
		if raw, err = decryptConfig(raw, options.Passphrase); err != nil {
			return nil, err
		}
	}
	if _, err = config.ParseFile(raw); err != nil {
		return nil, archiveErrorf("elgo.yaml: %v", err)
	}
	return raw, nil
}

func readJSON(ctx context.Context, a *archive, name string, into any) error {
	raw, err := a.read(ctx, name, maxDocumentBytes)
	if err != nil {
		return err
	}
	return decodeStrict(name, raw, into)
}

// checkListing compares the list of stored files with the files of the archive.
func checkListing(a *archive, listing storageManifest) error {
	summary := a.manifest.Storage
	total, included := int64(0), 0
	seen := make(map[string]bool, len(listing.Objects))
	for _, object := range listing.Objects {
		if err := storage.ValidateKey(object.Key); err != nil || seen[object.Key] || object.Size < 0 {
			return archiveErrorf("%s lists the unusable or repeated file %q", storagePath, object.Key)
		}
		seen[object.Key] = true
		total += object.Size
		if !summary.FilesIncluded {
			continue
		}
		file, ok := a.listed[objectsPrefix+object.Key]
		if !ok || file.Size != object.Size || file.SHA256 != object.SHA256OrETag {
			return archiveErrorf("the file %q is missing or differs from %s", object.Key, storagePath)
		}
		included++
	}
	objects := 0
	for name := range a.listed {
		if strings.HasPrefix(name, objectsPrefix) {
			objects++
		}
	}
	if included != objects || len(listing.Objects) != summary.ObjectCount || total != summary.TotalBytes || listing.Driver != summary.Driver {
		return archiveErrorf("%s does not match %s", storagePath, manifestPath)
	}
	return nil
}

func (p *plan) planConfig(content []byte, options RestoreOptions) {
	var blocker error
	if _, err := os.Lstat(options.ConfigOut); err == nil && !options.Force {
		blocker = fmt.Errorf("%s: %w; use --force to replace it", options.ConfigOut, ErrExists)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		blocker = err
	} else if info, statErr := os.Stat(filepath.Dir(options.ConfigOut)); statErr != nil || !info.IsDir() {
		blocker = fmt.Errorf("the directory of %s does not exist", options.ConfigOut)
	}
	p.add("configuration", options.ConfigOut, blocker, func(context.Context) error {
		return writePrivateFile(options.ConfigOut, content, options.Force)
	})
	if p.report.Manifest.ConfigMode == ConfigRedacted {
		p.report.Warnings = append(p.report.Warnings,
			"The secrets in this elgo.yaml are only markers. Replace every "+Redacted+" (database and Redis passwords, "+
				"jwt.secret, storage.signing_secret, S3 secret key) before you start the server. With another jwt.secret, "+
				"the stored SMTP, OIDC and LDAP secrets have to be entered again in the administration.")
	}
}

func (p *plan) planStorage(a *archive, listing storageManifest, options RestoreOptions) {
	var blocker error
	if !a.manifest.Storage.FilesIncluded {
		blocker = errors.New("the archive lists the stored files but does not hold them; it was made without --include-local-storage")
	} else if !options.Force {
		blocker = checkStorageDir(options.StorageDir, listing.Objects)
	}
	target := fmt.Sprintf("%s (%d files, %d bytes)", options.StorageDir, a.manifest.Storage.ObjectCount, a.manifest.Storage.TotalBytes)
	p.add("stored files", target, blocker, func(ctx context.Context) error {
		return restoreStorage(ctx, a, options.StorageDir, listing.Objects)
	})
}

func (p *plan) planDatabase(ctx context.Context, a *archive, configYAML []byte, options RestoreOptions) {
	databaseURL := options.DatabaseURL
	if databaseURL == "" && configYAML != nil && a.manifest.ConfigMode != ConfigRedacted {
		if file, err := config.ParseFile(configYAML); err == nil {
			databaseURL = file.Database.URL
		}
	}
	var blocker error
	target := "(unknown)"
	switch {
	case !a.manifest.Database.DumpIncluded:
		blocker = errors.New("the archive describes the database but holds no dump; it was made without --include-db-dump")
	case databaseURL == "":
		blocker = errors.New("no target database: set DATABASE_URL to a new, empty one")
	default:
		target = describeDatabase(databaseURL)
		if _, blocker = findTool("psql"); blocker == nil {
			blocker = checkEmpty(ctx, databaseURL)
		}
	}
	p.add("database", target, blocker, func(ctx context.Context) (err error) {
		dump, err := a.open(ctx, dumpPath)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, dump.Close()) }()
		return loadDump(ctx, databaseURL, dump)
	})
}

// writePrivateFile puts a file into place at once, readable for its owner only.
func writePrivateFile(name string, content []byte, replace bool) (err error) {
	temp, err := os.CreateTemp(filepath.Dir(name), ".elgo.yaml.*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if removeErr := os.Remove(temp.Name()); removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
			err = errors.Join(err, removeErr)
		}
	}()
	_, err = temp.Write(content)
	if err == nil {
		err = temp.Chmod(0o600)
	}
	if err == nil {
		err = temp.Sync()
	}
	if err = errors.Join(err, temp.Close()); err != nil {
		return err
	}
	if !replace {
		// Someone may have created it since it was checked.
		if _, err = os.Lstat(name); err == nil {
			return fmt.Errorf("%s: %w", name, ErrExists)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return os.Rename(temp.Name(), name)
}
