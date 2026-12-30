package opsbackup

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"math"
	"os"
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Limits of what restore reads. They are far above any real archive and keep a
// crafted one from filling the memory or running forever.
const (
	maxEntries       = 1_000_000
	maxTotalBytes    = int64(1) << 40 // 1 TiB
	maxDocumentBytes = int64(256) << 20
	maxConfigBytes   = int64(1) << 20
	maxPathLen       = 1024
	// An archive may expand to maxExpansion times its size, after an allowance
	// for small ones.
	maxExpansion       = 200
	expansionAllowance = int64(1) << 30
)

func archiveErrorf(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrArchive}, args...)...)
}

// ---- writing ----

// writer adds files to a ZIP and remembers their sizes and checksums.
type writer struct {
	ctx   context.Context //nolint:containedctx // lives only for one backup
	zip   *zip.Writer
	now   time.Time
	files []File
}

func newWriter(ctx context.Context, out io.Writer, now time.Time) *writer {
	return &writer{ctx: ctx, zip: zip.NewWriter(out), now: now}
}

// create starts a file. The caller writes the content and then calls done.
// Uploaded files are mostly compressed already, so objects are only stored.
func (w *writer) create(name string) (content io.Writer, done func() File, err error) {
	method := zip.Deflate
	if strings.HasPrefix(name, objectsPrefix) {
		method = zip.Store
	}
	header := &zip.FileHeader{Name: name, Method: method, Modified: w.now}
	header.SetMode(0o600)
	entry, err := w.zip.CreateHeader(header)
	if err != nil {
		return nil, nil, fmt.Errorf("add %s: %w", name, err)
	}
	sum := &checksum{ctx: w.ctx, hash: sha256.New()}
	return io.MultiWriter(sum, entry), func() File {
		file := File{Path: name, SHA256: hex.EncodeToString(sum.hash.Sum(nil)), Size: sum.size}
		w.files = append(w.files, file)
		return file
	}, nil
}

func (w *writer) add(name string, content []byte) error {
	entry, done, err := w.create(name)
	if err != nil {
		return err
	}
	if _, err = entry.Write(content); err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}
	done()
	return nil
}

func (w *writer) addJSON(name string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", name, err)
	}
	return w.add(name, append(raw, '\n'))
}

// finish writes manifest.json, which cannot list itself, and ends the ZIP.
func (w *writer) finish(manifest Manifest) error {
	manifest.Files = w.files
	if err := w.addJSON(manifestPath, manifest); err != nil {
		return err
	}
	if err := w.zip.Close(); err != nil {
		return fmt.Errorf("end the archive: %w", err)
	}
	return nil
}

// checksum counts and hashes what is written to it, until its context ends.
type checksum struct {
	ctx  context.Context //nolint:containedctx // lives only for one file
	hash hash.Hash
	size int64
}

func (c *checksum) Write(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := c.hash.Write(p)
	c.size += int64(n)
	return n, err
}

// ---- reading ----

// archive is an opened backup whose structure was checked. The content of each
// file is checked while it is read.
type archive struct {
	file     *os.File
	manifest Manifest
	entries  map[string]*zip.File
	listed   map[string]File
}

// openArchive checks everything about the archive but the content of its files:
// names, types, sizes, and that it holds exactly what the manifest lists.
func openArchive(name string) (opened *archive, err error) {
	file, err := os.Open(name) // #nosec G304 -- the operator chooses the archive
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, file.Close())
		}
	}()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, archiveErrorf("%s is not a regular file", name)
	}
	reader, err := zip.NewReader(file, info.Size())
	if err != nil {
		return nil, archiveErrorf("%v", err)
	}
	a := &archive{file: file, entries: map[string]*zip.File{}, listed: map[string]File{}}
	if err = a.index(reader.File, info.Size()); err != nil {
		return nil, err
	}
	if err = a.readManifest(); err != nil {
		return nil, err
	}
	return a, nil
}

func (a *archive) Close() error { return a.file.Close() }

// index accepts regular files with harmless names only.
func (a *archive) index(files []*zip.File, archiveSize int64) error {
	if len(files) > maxEntries {
		return archiveErrorf("it holds more than %d files", maxEntries)
	}
	total := int64(0)
	for _, f := range files {
		if err := checkPath(f.Name); err != nil {
			return err
		}
		if !f.Mode().IsRegular() {
			return archiveErrorf("%q is not a regular file", f.Name)
		}
		if f.Method != zip.Store && f.Method != zip.Deflate {
			return archiveErrorf("%q is compressed in an unknown way", f.Name)
		}
		if f.Flags&0x1 != 0 {
			return archiveErrorf("%q is encrypted by ZIP itself", f.Name)
		}
		if _, exists := a.entries[f.Name]; exists {
			return archiveErrorf("%q occurs twice", f.Name)
		}
		if f.UncompressedSize64 > math.MaxInt64 || int64(f.UncompressedSize64) > maxTotalBytes-total {
			return archiveErrorf("its content is larger than %d bytes", maxTotalBytes)
		}
		total += int64(f.UncompressedSize64)
		a.entries[f.Name] = f
	}
	if total > expansionAllowance+maxExpansion*archiveSize {
		return archiveErrorf("%d bytes expand to %d", archiveSize, total)
	}
	return nil
}

func (a *archive) readManifest() error {
	entry, ok := a.entries[manifestPath]
	if !ok {
		return archiveErrorf("%s is missing", manifestPath)
	}
	raw, err := readLimited(entry, maxDocumentBytes)
	if err != nil {
		return err
	}
	// The version decides whether the rest can be understood.
	var head struct {
		Format        string `json:"format"`
		SchemaVersion int    `json:"schema_version"`
	}
	if err = json.Unmarshal(raw, &head); err != nil || head.Format != Format {
		return archiveErrorf("%s is not from elgo-lms", manifestPath)
	}
	if head.SchemaVersion != SchemaVersion {
		return archiveErrorf("schema version %d is not supported, only %d", head.SchemaVersion, SchemaVersion)
	}
	if err = decodeStrict(manifestPath, raw, &a.manifest); err != nil {
		return err
	}
	if !a.manifest.ConfigMode.Valid() {
		return archiveErrorf("unknown config mode %q", a.manifest.ConfigMode)
	}

	for _, listed := range a.manifest.Files {
		found, exists := a.entries[listed.Path]
		if _, twice := a.listed[listed.Path]; twice || !exists || listed.Path == manifestPath {
			return archiveErrorf("%s lists %q, which is missing or listed twice", manifestPath, listed.Path)
		}
		if listed.Size < 0 || uint64(listed.Size) != found.UncompressedSize64 {
			return archiveErrorf("the size of %q differs from the manifest", listed.Path)
		}
		a.listed[listed.Path] = listed
	}
	if len(a.listed) != len(a.entries)-1 {
		for name := range a.entries {
			if _, ok = a.listed[name]; !ok && name != manifestPath {
				return archiveErrorf("%q is not listed in %s", name, manifestPath)
			}
		}
	}
	return a.checkLayout()
}

// checkLayout makes sure that the files are those the manifest talks about.
func (a *archive) checkLayout() error {
	required := map[string]bool{a.manifest.ConfigMode.path(): true, databasePath: true, storagePath: true}
	if a.manifest.Database.DumpIncluded {
		required[dumpPath] = true
		if a.manifest.Database.DumpFile != dumpPath {
			return archiveErrorf("the dump is not in %s", dumpPath)
		}
	}
	for name := range required {
		if _, ok := a.listed[name]; !ok {
			return archiveErrorf("%s is missing", name)
		}
	}
	for name := range a.listed {
		if !required[name] && (!a.manifest.Storage.FilesIncluded || !strings.HasPrefix(name, objectsPrefix)) {
			return archiveErrorf("%q does not belong into a backup", name)
		}
	}
	return nil
}

// open returns the content of a listed file. Reading fails, at the latest at its
// end, unless size and checksum are those of the manifest.
func (a *archive) open(ctx context.Context, name string) (io.ReadCloser, error) {
	listed, ok := a.listed[name]
	if !ok {
		return nil, archiveErrorf("%s is missing", name)
	}
	content, err := a.entries[name].Open()
	if err != nil {
		return nil, archiveErrorf("%s: %v", name, err)
	}
	return &verifiedReader{
		closer: content, listed: listed,
		source: io.LimitReader(content, listed.Size+1), sum: &checksum{ctx: ctx, hash: sha256.New()},
	}, nil
}

type verifiedReader struct {
	source io.Reader
	closer io.Closer
	listed File
	sum    *checksum
}

func (r *verifiedReader) Close() error { return r.closer.Close() }

func (r *verifiedReader) Read(p []byte) (int, error) {
	n, err := r.source.Read(p)
	if _, sumErr := r.sum.Write(p[:n]); sumErr != nil {
		return 0, sumErr
	}
	if r.sum.size > r.listed.Size {
		return 0, archiveErrorf("%s is longer than the manifest says", r.listed.Path)
	}
	switch {
	case errors.Is(err, io.EOF):
		if r.sum.size != r.listed.Size || hex.EncodeToString(r.sum.hash.Sum(nil)) != r.listed.SHA256 {
			return n, archiveErrorf("the SHA-256 of %s differs from the manifest", r.listed.Path)
		}
	case err != nil:
		return n, archiveErrorf("%s: %v", r.listed.Path, err)
	}
	return n, err
}

// verify reads a file to its end.
func (a *archive) verify(ctx context.Context, name string) (err error) {
	content, err := a.open(ctx, name)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, content.Close()) }()
	_, err = io.Copy(io.Discard, content)
	return err
}

// read returns a small file as a whole.
func (a *archive) read(ctx context.Context, name string, limit int64) (raw []byte, err error) {
	if a.listed[name].Size > limit {
		return nil, archiveErrorf("%s is larger than %d bytes", name, limit)
	}
	content, err := a.open(ctx, name)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, content.Close()) }()
	return io.ReadAll(content)
}

func readLimited(entry *zip.File, limit int64) (raw []byte, err error) {
	content, err := entry.Open()
	if err != nil {
		return nil, archiveErrorf("%s: %v", entry.Name, err)
	}
	defer func() { err = errors.Join(err, content.Close()) }()
	raw, err = io.ReadAll(io.LimitReader(content, limit+1))
	if err != nil {
		var corrupt flate.CorruptInputError
		if errors.Is(err, zip.ErrChecksum) || errors.Is(err, io.ErrUnexpectedEOF) || errors.As(err, &corrupt) {
			err = archiveErrorf("%s: %v", entry.Name, err)
		}
		return nil, err
	}
	if int64(len(raw)) > limit {
		return nil, archiveErrorf("%s is larger than %d bytes", entry.Name, limit)
	}
	return raw, nil
}

func decodeStrict(name string, raw []byte, into any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return archiveErrorf("%s: %v", name, err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return archiveErrorf("%s goes on after its end", name)
	}
	return nil
}

// checkPath refuses names that could lead out of a directory on any system:
// absolute ones, "..", drive letters and alternate streams, backslashes, NUL.
func checkPath(name string) error {
	unsafe := name == "" || len(name) > maxPathLen || !utf8.ValidString(name) ||
		strings.ContainsAny(name, `\:`) || strings.ContainsFunc(name, unicode.IsControl) ||
		strings.HasPrefix(name, "/") || path.Clean(name) != name
	for segment := range strings.SplitSeq(name, "/") {
		unsafe = unsafe || segment == "" || segment == "." || segment == ".."
	}
	if unsafe {
		return archiveErrorf("unsafe path %q", name)
	}
	return nil
}
