package coursetransfer

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

const (
	// maxBackupAssetBytes bounds individual non-JSON binary assets (resource files,
	// folder files, interactive packages) extracted from a .elgo archive (25 MiB).
	maxBackupAssetBytes int64 = 25 << 20
	zipFlagEncrypted          = 0x1
)

// backupErr returns a structured 400 validation error on the "file" field.
func backupErr(code, reason string) error {
	return apperr.InvalidCode(code, "the course backup archive was rejected", map[string]string{"file": reason})
}

// parsedBackup holds a validated .elgo archive opened on r, tracking actual
// decompressed bytes read across all entries.
type parsedBackup struct {
	entries    map[string]*zip.File
	actualRead int64

	Manifest     Manifest
	Course       CourseArchiveFile
	QuestionBank QuestionBankFile
	Activities   ActivitiesFile
}

// openBackupArchive enforces every §4.0 ZIP security invariant and strictly
// parses manifest.json, course.json, question_bank.json, and activities.json
// before any storage object or database row is written.
func openBackupArchive(r io.ReaderAt, size int64) (*parsedBackup, error) {
	if size <= 0 {
		return nil, backupErr(CodeBackupInvalidArchive, "backup file is empty")
	}
	if size > MaxBackupBytes {
		return nil, backupErr(CodeBackupTooLarge, fmt.Sprintf("backup file exceeds %d MiB limit", MaxBackupBytes>>20))
	}

	zr, err := zip.NewReader(r, size)
	if errors.Is(err, zip.ErrInsecurePath) {
		return nil, backupErr(CodeBackupUnsafePath, "archive contains an unsafe path")
	}
	if err != nil {
		return nil, backupErr(CodeBackupInvalidArchive, "file is not a valid .elgo ZIP archive")
	}
	if len(zr.File) == 0 {
		return nil, backupErr(CodeBackupInvalidArchive, "archive contains no files")
	}
	if len(zr.File) > MaxBackupEntries {
		return nil, backupErr(CodeBackupTooManyFiles, fmt.Sprintf("archive contains more than %d entries", MaxBackupEntries))
	}

	parsed := &parsedBackup{
		entries: make(map[string]*zip.File, len(zr.File)),
	}
	var declaredTotal int64

	for _, entry := range zr.File {
		if err = parsed.registerEntry(entry, &declaredTotal); err != nil {
			return nil, err
		}
	}

	if err = parsed.decodeRequiredJSON("manifest.json", &parsed.Manifest, CodeBackupInvalidManifest); err != nil {
		return nil, err
	}
	if parsed.Manifest.Format != BackupFormat {
		return nil, backupErr(CodeBackupInvalidManifest, "manifest format must be "+BackupFormat)
	}
	if parsed.Manifest.SchemaVersion != BackupSchemaVersion {
		return nil, backupErr(CodeBackupUnsupportedSchema, fmt.Sprintf("unsupported backup schema version %d", parsed.Manifest.SchemaVersion))
	}

	if err = parsed.decodeRequiredJSON("course.json", &parsed.Course, CodeBackupInvalidSchema); err != nil {
		return nil, err
	}
	if err = parsed.decodeRequiredJSON("question_bank.json", &parsed.QuestionBank, CodeBackupInvalidSchema); err != nil {
		return nil, err
	}
	if err = parsed.decodeRequiredJSON("activities.json", &parsed.Activities, CodeBackupInvalidSchema); err != nil {
		return nil, err
	}

	if err = parsed.validateManifestAndRefs(); err != nil {
		return nil, err
	}
	return parsed, nil
}

func (b *parsedBackup) registerEntry(entry *zip.File, declaredTotal *int64) error {
	raw := entry.Name
	if raw == "" || strings.ContainsRune(raw, 0) || strings.Contains(raw, `\`) ||
		strings.HasPrefix(raw, "/") || (len(raw) >= 2 && raw[1] == ':') {
		return backupErr(CodeBackupUnsafePath, "archive contains an unsafe path")
	}
	trimmed := strings.TrimSuffix(raw, "/")
	clean, err := pkgzip.CleanPath(trimmed)
	if err != nil {
		return backupErr(CodeBackupUnsafePath, "archive contains an unsafe path")
	}

	mode := entry.Mode()
	switch {
	case mode&fs.ModeSymlink != 0:
		return backupErr(CodeBackupUnsafeEntry, "archive contains a symbolic link: "+clean)
	case !mode.IsDir() && !mode.IsRegular():
		return backupErr(CodeBackupUnsafeEntry, "archive contains a non-regular file: "+clean)
	case entry.Flags&zipFlagEncrypted != 0:
		return backupErr(CodeBackupUnsafeEntry, "archive contains an encrypted file: "+clean)
	case entry.Method != zip.Store && entry.Method != zip.Deflate:
		return backupErr(CodeBackupInvalidArchive, "archive uses an unsupported compression method: "+clean)
	}

	declared := entry.UncompressedSize64
	compressed := entry.CompressedSize64
	if declared > uint64(MaxBackupEntryBytes) || int64(declared) > MaxBackupTotalBytes-*declaredTotal { // #nosec G115 -- bounded by MaxBackupEntryBytes
		return backupErr(CodeBackupExpandsTooMuch, "archive expands beyond the allowed uncompressed size limit")
	}
	if int64(declared) > ratioFloor && declared/uint64(MaxBackupCompressionRatio) >= max(compressed, 1) { // #nosec G115 -- bounded above
		return backupErr(CodeBackupExpandsTooMuch, "archive entry has an unsafe compression ratio: "+clean)
	}

	if mode.IsDir() || strings.HasSuffix(raw, "/") {
		if declared != 0 {
			return backupErr(CodeBackupInvalidArchive, "archive directory entry has non-zero content: "+clean)
		}
		return nil
	}
	*declaredTotal += int64(declared) // #nosec G115 -- bounded above

	if !isAllowedBackupPath(clean) {
		return backupErr(CodeBackupUnsafePath, "archive contains an unexpected path: "+clean)
	}
	if _, dup := b.entries[clean]; dup {
		return backupErr(CodeBackupInvalidArchive, "archive contains duplicate entry: "+clean)
	}
	b.entries[clean] = entry
	return nil
}

func isAllowedBackupPath(clean string) bool {
	switch clean {
	case "manifest.json", "course.json", "question_bank.json", "activities.json":
		return true
	default:
		return strings.HasPrefix(clean, "assets/")
	}
}

func (b *parsedBackup) decodeRequiredJSON(name string, target any, errCode string) error {
	raw, err := b.readEntryBytes(name, MaxBackupJSONBytes)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err = dec.Decode(target); err != nil {
		return backupErr(errCode, fmt.Sprintf("invalid JSON in %s", name))
	}
	// Reject trailing garbage after the root JSON value.
	var trailing any
	if err = dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return backupErr(errCode, fmt.Sprintf("unexpected trailing data in %s", name))
	}
	return nil
}

// readEntryBytes decompresses entry name with hard actual-byte limits (defeating
// forged ZIP headers) and actual compression ratio checks.
func (b *parsedBackup) readEntryBytes(name string, maxBytes int64) ([]byte, error) {
	entry, ok := b.entries[name]
	if !ok {
		return nil, backupErr(CodeBackupMissingAsset, "missing required archive file: "+name)
	}
	limit := min(maxBytes, MaxBackupEntryBytes)
	rc, err := entry.Open()
	if err != nil {
		return nil, backupErr(CodeBackupInvalidArchive, "damaged archive entry: "+name)
	}
	defer func() {
		if closeErr := rc.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()

	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, backupErr(CodeBackupInvalidArchive, "failed to read archive entry: "+name)
	}
	actual := int64(len(data))
	if actual > limit {
		return nil, backupErr(CodeBackupExpandsTooMuch, "archive entry exceeds allowed uncompressed size: "+name)
	}
	if err = b.accountActualBytes(entry, name, actual); err != nil {
		return nil, err
	}
	return data, nil
}

// readEntryToTempFile streams an archive entry (such as a resource file or
// interactive package ZIP) to a temporary file with strict actual-byte and
// compression-ratio enforcement. Callers must close and remove the returned file.
func (b *parsedBackup) readEntryToTempFile(name string) (_ *os.File, _ int64, err error) {
	entry, ok := b.entries[name]
	if !ok {
		return nil, 0, backupErr(CodeBackupMissingAsset, "missing required archive asset: "+name)
	}
	limit := min(maxBackupAssetBytes, MaxBackupEntryBytes)
	rc, err := entry.Open()
	if err != nil {
		return nil, 0, backupErr(CodeBackupInvalidArchive, "damaged archive asset: "+name)
	}
	defer func() { err = errors.Join(err, rc.Close()) }()

	tmp, err := os.CreateTemp("", "elgo-restore-asset-*")
	if err != nil {
		return nil, 0, fmt.Errorf("coursetransfer.readEntryToTempFile: %w", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			err = errors.Join(err, tmp.Close(), os.Remove(tmp.Name()))
		}
	}()

	written, err := io.Copy(tmp, io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, 0, backupErr(CodeBackupInvalidArchive, "failed to extract archive asset: "+name)
	}
	if written > limit {
		return nil, 0, backupErr(CodeBackupExpandsTooMuch, "archive asset exceeds allowed uncompressed size: "+name)
	}
	if err = b.accountActualBytes(entry, name, written); err != nil {
		return nil, 0, err
	}
	if _, err = tmp.Seek(0, io.SeekStart); err != nil {
		return nil, 0, fmt.Errorf("coursetransfer.readEntryToTempFile: seek: %w", err)
	}
	cleanup = false
	return tmp, written, nil
}

func (b *parsedBackup) accountActualBytes(entry *zip.File, name string, actual int64) error {
	if actual > MaxBackupTotalBytes-b.actualRead {
		return backupErr(CodeBackupExpandsTooMuch, "archive expands beyond total uncompressed size limit")
	}
	compressed := max(entry.CompressedSize64, 1)
	if actual > ratioFloor && uint64(actual)/uint64(MaxBackupCompressionRatio) >= compressed { // #nosec G115 -- actual > ratioFloor > 0
		return backupErr(CodeBackupExpandsTooMuch, "archive entry has an unsafe compression ratio: "+name)
	}
	b.actualRead += actual
	return nil
}

func (b *parsedBackup) requireAsset(assetPath string) error {
	if assetPath == "" || !strings.HasPrefix(assetPath, "assets/") {
		return backupErr(CodeBackupUnsafePath, "invalid asset reference: "+assetPath)
	}
	if _, ok := b.entries[assetPath]; !ok {
		return backupErr(CodeBackupMissingAsset, "referenced asset is missing from archive: "+assetPath)
	}
	return nil
}

func (b *parsedBackup) validateManifestAndRefs() error {
	c := b.Manifest.Counts
	if c.Sections != len(b.Course.Sections) ||
		c.Activities != len(b.Activities.Activities) ||
		c.QuestionCategories != len(b.QuestionBank.Categories) ||
		c.Questions != len(b.QuestionBank.Questions) ||
		c.MediaFiles != len(b.Course.Media) {
		return backupErr(CodeBackupInvalidManifest, "manifest counts do not match archive contents")
	}
	if b.Course.CoverImageAsset != "" {
		if err := b.requireAsset(b.Course.CoverImageAsset); err != nil {
			return err
		}
	}
	seenMediaKeys := make(map[string]bool, len(b.Course.Media))
	for _, m := range b.Course.Media {
		if m.Key == "" || seenMediaKeys[m.Key] {
			return backupErr(CodeBackupInvalidSchema, "invalid or duplicate media key in course.json")
		}
		seenMediaKeys[m.Key] = true
		if err := b.requireAsset(m.AssetPath); err != nil {
			return err
		}
	}
	for _, act := range b.Activities.Activities {
		if act.Resource != nil && act.Resource.Type == "file" {
			if err := b.requireAsset(act.Resource.AssetPath); err != nil {
				return err
			}
		}
		if act.Folder != nil {
			for _, f := range act.Folder.Files {
				if err := b.requireAsset(f.AssetPath); err != nil {
					return err
				}
			}
		}
		if act.Imscp != nil {
			if err := b.requireAsset(act.Imscp.AssetPath); err != nil {
				return err
			}
		}
		if act.Scorm != nil {
			if err := b.requireAsset(act.Scorm.AssetPath); err != nil {
				return err
			}
		}
		if act.H5p != nil {
			if err := b.requireAsset(act.H5p.AssetPath); err != nil {
				return err
			}
		}
	}
	return nil
}

// ---- .elgo ZIP Writer ----

type backupAssetWrite struct {
	archivePath string
	storageKey  string
}

type backupPackageWrite struct {
	archivePath string
	files       pkgzip.StoredFiles
	// extraJSON, when set (H5P), writes an additional file (e.g. "h5p.json")
	// into the packed inner archive before the stored files.
	extraPath string
	extraData []byte
}

func writeBackupArchive(
	ctx context.Context,
	files storage.Store,
	manifest Manifest,
	courseFile CourseArchiveFile,
	bankFile QuestionBankFile,
	activitiesFile ActivitiesFile,
	assets []backupAssetWrite,
	packages []backupPackageWrite,
	filename string,
) (_ BackupStream, err error) {
	tmp, err := os.CreateTemp("", "elgo-backup-*.elgo")
	if err != nil {
		return BackupStream{}, fmt.Errorf("coursetransfer.writeBackupArchive: create temp: %w", err)
	}
	tmpPath := tmp.Name()
	keep := false
	defer func() {
		if !keep {
			err = errors.Join(err, tmp.Close(), os.Remove(tmpPath))
		}
	}()

	zw := zip.NewWriter(tmp)
	if err = writeJSONZipEntry(zw, "manifest.json", manifest); err != nil {
		return BackupStream{}, err
	}
	if err = writeJSONZipEntry(zw, "course.json", courseFile); err != nil {
		return BackupStream{}, err
	}
	if err = writeJSONZipEntry(zw, "question_bank.json", bankFile); err != nil {
		return BackupStream{}, err
	}
	if err = writeJSONZipEntry(zw, "activities.json", activitiesFile); err != nil {
		return BackupStream{}, err
	}

	for _, asset := range assets {
		if err = writeStorageZipEntry(ctx, zw, files, asset.archivePath, asset.storageKey); err != nil {
			return BackupStream{}, err
		}
	}
	for _, pkg := range packages {
		if err = writePackedPackageEntry(ctx, zw, files, pkg); err != nil {
			return BackupStream{}, err
		}
	}
	if err = zw.Close(); err != nil {
		return BackupStream{}, fmt.Errorf("coursetransfer.writeBackupArchive: close zip: %w", err)
	}
	info, err := tmp.Stat()
	if err != nil {
		return BackupStream{}, fmt.Errorf("coursetransfer.writeBackupArchive: stat: %w", err)
	}
	if _, err = tmp.Seek(0, io.SeekStart); err != nil {
		return BackupStream{}, fmt.Errorf("coursetransfer.writeBackupArchive: seek: %w", err)
	}

	keep = true
	return BackupStream{
		Body:     &tempFileReadCloser{file: tmp, path: tmpPath},
		Size:     info.Size(),
		Filename: filename,
	}, nil
}

func writeJSONZipEntry(zw *zip.Writer, name string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("coursetransfer.writeJSONZipEntry(%s): %w", name, err)
	}
	w, err := zw.Create(name)
	if err != nil {
		return fmt.Errorf("coursetransfer.writeJSONZipEntry(%s): %w", name, err)
	}
	if _, err = w.Write(raw); err != nil {
		return fmt.Errorf("coursetransfer.writeJSONZipEntry(%s): %w", name, err)
	}
	return nil
}

func writeStorageZipEntry(ctx context.Context, zw *zip.Writer, files storage.Store, archivePath, storageKey string) (err error) {
	rc, _, err := files.Open(ctx, storageKey)
	if err != nil {
		return fmt.Errorf("coursetransfer.writeStorageZipEntry(%s): %w", archivePath, err)
	}
	defer func() { err = errors.Join(err, rc.Close()) }()

	w, err := zw.Create(archivePath)
	if err != nil {
		return fmt.Errorf("coursetransfer.writeStorageZipEntry(%s): %w", archivePath, err)
	}
	if _, err = io.Copy(w, rc); err != nil {
		return fmt.Errorf("coursetransfer.writeStorageZipEntry(%s): %w", archivePath, err)
	}
	return nil
}

// writePackedPackageEntry rebuilds a valid standalone .zip or .h5p archive from
// the extracted StoredFiles of an interactive package so Restore can revalidate
// it through the full M7-03 security pipeline.
func writePackedPackageEntry(ctx context.Context, outer *zip.Writer, files storage.Store, pkg backupPackageWrite) error {
	// Store inner compressed zip without double-compressing.
	hdr := &zip.FileHeader{Name: pkg.archivePath, Method: zip.Store}
	w, err := outer.CreateHeader(hdr)
	if err != nil {
		return fmt.Errorf("coursetransfer.writePackedPackageEntry(%s): %w", pkg.archivePath, err)
	}
	inner := zip.NewWriter(w)
	if pkg.extraPath != "" && len(pkg.extraData) > 0 {
		ew, extraErr := inner.Create(pkg.extraPath)
		if extraErr != nil {
			return fmt.Errorf("coursetransfer.writePackedPackageEntry(%s/%s): %w", pkg.archivePath, pkg.extraPath, extraErr)
		}
		if _, extraErr = ew.Write(pkg.extraData); extraErr != nil {
			return fmt.Errorf("coursetransfer.writePackedPackageEntry(%s/%s): %w", pkg.archivePath, pkg.extraPath, extraErr)
		}
	}
	paths := make([]string, 0, len(pkg.files))
	for p := range pkg.files {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, relPath := range paths {
		if err = writeStorageZipEntry(ctx, inner, files, relPath, pkg.files[relPath].Key); err != nil {
			return err
		}
	}
	if err = inner.Close(); err != nil {
		return fmt.Errorf("coursetransfer.writePackedPackageEntry(%s): close inner: %w", pkg.archivePath, err)
	}
	return nil
}

// tempFileReadCloser closes and removes its temporary backing file on Close.
type tempFileReadCloser struct {
	file *os.File
	path string
}

func (t *tempFileReadCloser) Read(p []byte) (int, error) {
	return t.file.Read(p)
}

func (t *tempFileReadCloser) Close() error {
	return errors.Join(t.file.Close(), os.Remove(t.path))
}

func safeBackupSlug(shortName, code string) string {
	raw := strings.TrimSpace(shortName)
	if raw == "" {
		raw = strings.TrimSpace(code)
	}
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(raw) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			lastDash = false
		case !lastDash && b.Len() > 0:
			b.WriteByte('-')
			lastDash = true
		}
		if b.Len() >= 60 {
			break
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		return "course"
	}
	return slug
}

func assetExt(filename, fallback string) string {
	ext := strings.ToLower(path.Ext(filename))
	if ext == "" || len(ext) > 16 {
		return fallback
	}
	for _, r := range ext[1:] {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return fallback
		}
	}
	return ext
}
