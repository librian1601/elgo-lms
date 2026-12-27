// Package pkgzip opens the ZIP packages of interactive content (IMS Content
// Package, SCORM, H5P) without trusting anything in them. An Archive exists
// only if every entry passed every check, so callers never see an unsafe path,
// a link or a decompression bomb.
package pkgzip

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// Codes of the validation errors of a package. They are part of the API: the
// web client translates them.
const (
	CodeInvalidZip      = "package_invalid_zip"
	CodeTooLarge        = "package_too_large"
	CodeUnsafePath      = "package_unsafe_path"
	CodeUnsafeEntry     = "package_unsafe_entry"
	CodeForbiddenFile   = "package_forbidden_file"
	CodeTooManyFiles    = "package_too_many_files"
	CodeExpandsTooMuch  = "package_expands_too_much"
	CodeUnsafeXML       = "package_unsafe_xml"
	CodeManifestMissing = "package_manifest_missing"
	CodeManifestInvalid = "package_manifest_invalid"
	CodeBrokenReference = "package_broken_reference"
	CodeNoEntry         = "package_no_entry"
	CodeNotSCORM        = "package_not_scorm"
	CodeNoSCO           = "package_no_sco"
	CodeNotH5P          = "package_not_h5p"
	CodeH5PInvalid      = "package_h5p_invalid"
	CodeLibraryMissing  = "package_library_missing"
	CodeLibraryCycle    = "package_library_cycle"
)

// Field is the form field that package errors are reported on.
const Field = "file"

const (
	maxPathLen   = 400
	maxPathDepth = 32
	// ratioFloor exempts small entries from the ratio limit: a few kilobytes of
	// repeated markup compress extremely well and expand to nothing much.
	ratioFloor = 1 << 20

	flagEncrypted = 0x1
)

// Limits bound what a package may cost to extract.
type Limits struct {
	// MaxArchiveBytes bounds the ZIP file itself.
	MaxArchiveBytes int64
	// MaxEntries bounds the entries of the archive, folders included.
	MaxEntries int
	// MaxFileBytes and MaxTotalBytes bound the content after decompression.
	MaxFileBytes  int64
	MaxTotalBytes int64
	// MaxRatio bounds decompressed bytes per compressed byte.
	MaxRatio int64
}

// DefaultLimits returns the limits of content packages for an archive of at
// most maxArchive bytes.
func DefaultLimits(maxArchive int64) Limits {
	return Limits{
		MaxArchiveBytes: maxArchive,
		MaxEntries:      2000,
		MaxFileBytes:    100 << 20,
		MaxTotalBytes:   200 << 20,
		MaxRatio:        100,
	}
}

// File is one regular file of an Archive.
type File struct {
	// Path is relative, slash-separated and clean.
	Path string
	Size int64
	// ContentType is empty if the file is not web content. Such files can be
	// read by a parser but are never stored or served.
	ContentType string

	entry *zip.File
}

// Archive is a package whose entries all passed the checks of Open.
type Archive struct {
	files []File
	exact map[string]int
	// folded finds files whose case differs from the reference to them, which
	// authoring tools on Windows produce. Ambiguous names map to -1.
	folded map[string]int
}

// Err reports a problem of the package as a validation error of Field.
func Err(code, reason string) error {
	return apperr.InvalidCode(code, "the package was rejected", map[string]string{Field: reason})
}

// Open checks the archive of size bytes in r. The Archive reads from r, which
// must stay open while it is in use.
func Open(r io.ReaderAt, size int64, limits Limits) (*Archive, error) {
	if size <= 0 {
		return nil, Err(CodeInvalidZip, "is empty")
	}
	if size > limits.MaxArchiveBytes {
		return nil, Err(CodeTooLarge, fmt.Sprintf("must not be larger than %d bytes", limits.MaxArchiveBytes))
	}
	reader, err := zip.NewReader(r, size)
	if errors.Is(err, zip.ErrInsecurePath) {
		return nil, Err(CodeUnsafePath, "contains an unsafe path")
	}
	if err != nil {
		return nil, Err(CodeInvalidZip, "is not a valid ZIP file")
	}
	if len(reader.File) > limits.MaxEntries {
		return nil, Err(CodeTooManyFiles, fmt.Sprintf("must not contain more than %d files", limits.MaxEntries))
	}

	archive := &Archive{exact: make(map[string]int), folded: make(map[string]int)}
	var total int64
	for _, entry := range reader.File {
		if err = archive.add(entry, limits, &total); err != nil {
			return nil, err
		}
	}
	if len(archive.files) == 0 {
		return nil, Err(CodeInvalidZip, "contains no files")
	}
	return archive, nil
}

func (a *Archive) add(entry *zip.File, limits Limits, total *int64) error {
	// Every entry is checked, also those that are skipped afterwards.
	name, err := CleanPath(strings.TrimSuffix(entry.Name, "/"))
	if err != nil {
		return err
	}
	mode := entry.Mode()
	switch {
	case mode&fs.ModeSymlink != 0:
		return Err(CodeUnsafeEntry, "contains a symbolic link: "+name)
	case !mode.IsDir() && !mode.IsRegular():
		return Err(CodeUnsafeEntry, "contains a special file: "+name)
	case entry.Flags&flagEncrypted != 0:
		return Err(CodeUnsafeEntry, "contains an encrypted file: "+name)
	case entry.Method != zip.Store && entry.Method != zip.Deflate:
		return Err(CodeInvalidZip, "uses an unsupported compression method: "+name)
	}

	// The reader refuses to return more than the declared size, so checking
	// the declaration is enough to bound what is ever decompressed.
	declared, compressed := entry.UncompressedSize64, entry.CompressedSize64
	if declared > uint64(limits.MaxFileBytes) || int64(declared) > limits.MaxTotalBytes-*total { // #nosec G115 -- bounded by the first condition
		return Err(CodeExpandsTooMuch, "expands to more data than allowed")
	}
	if declared > ratioFloor && declared/uint64(limits.MaxRatio) >= max(compressed, 1) { // #nosec G115 -- a positive limit
		return Err(CodeExpandsTooMuch, "is compressed suspiciously well: "+name)
	}
	if mode.IsDir() {
		if declared != 0 {
			return Err(CodeInvalidZip, "contains a folder with content: "+name)
		}
		return nil
	}
	*total += int64(declared) // #nosec G115 -- bounded above

	if isClutter(name) {
		return nil
	}
	if isExecutable(name) {
		return Err(CodeForbiddenFile, "contains a file type that is not allowed: "+name)
	}
	if _, exists := a.exact[name]; exists {
		return Err(CodeInvalidZip, "contains the same file twice: "+name)
	}
	a.append(File{
		Path: name, Size: int64(declared), ContentType: ContentType(name), entry: entry, // #nosec G115 -- bounded above
	})
	return nil
}

func (a *Archive) append(file File) {
	index := len(a.files)
	a.files = append(a.files, file)
	a.exact[file.Path] = index
	fold := strings.ToLower(file.Path)
	if _, exists := a.folded[fold]; exists {
		index = -1
	}
	a.folded[fold] = index
}

// Only returns an archive with the files that keep accepts, for packages that
// bring more than is ever served. It reads from the same source.
func (a *Archive) Only(keep func(File) bool) *Archive {
	kept := &Archive{exact: make(map[string]int), folded: make(map[string]int)}
	for _, file := range a.files {
		if keep(file) {
			kept.append(file)
		}
	}
	return kept
}

// CleanPath returns the clean form of the relative path of a package file. It
// rejects paths that leave the package or that systems read differently, such
// as those with backslashes, rather than repairing them.
func CleanPath(raw string) (string, error) {
	switch {
	case raw == "" || len(raw) > maxPathLen:
		return "", Err(CodeUnsafePath, "contains an empty or overlong path")
	case !utf8.ValidString(raw):
		return "", Err(CodeUnsafePath, "contains a file name that is not UTF-8")
	case strings.ContainsFunc(raw, unicode.IsControl):
		return "", Err(CodeUnsafePath, "contains a path with control characters")
	case strings.Contains(raw, `\`):
		return "", Err(CodeUnsafePath, "contains a path with a backslash")
	case strings.HasPrefix(raw, "/"):
		return "", Err(CodeUnsafePath, "contains an absolute path")
	case len(raw) >= 2 && raw[1] == ':':
		return "", Err(CodeUnsafePath, "contains a path with a drive letter")
	}
	segments := strings.Split(raw, "/")
	if len(segments) > maxPathDepth {
		return "", Err(CodeUnsafePath, "contains a path that is nested too deeply")
	}
	for _, segment := range segments {
		if segment == ".." {
			return "", Err(CodeUnsafePath, "contains a path that leaves the package")
		}
	}
	return path.Clean(raw), nil
}

// isClutter reports files that operating systems add to archives.
func isClutter(name string) bool {
	if strings.HasPrefix(name, "__MACOSX/") {
		return true
	}
	switch base := strings.ToLower(path.Base(name)); base {
	case ".ds_store", "thumbs.db", "desktop.ini":
		return true
	default:
		return strings.HasPrefix(base, "._")
	}
}

// Files returns every file of the archive in archive order.
func (a *Archive) Files() []File { return a.files }

// Lookup finds a file by its clean path, ignoring case if that is unambiguous.
func (a *Archive) Lookup(name string) (File, bool) {
	if index, ok := a.exact[name]; ok {
		return a.files[index], true
	}
	if index, ok := a.folded[strings.ToLower(name)]; ok && index >= 0 {
		return a.files[index], true
	}
	return File{}, false
}

// Open returns the content of the file. Reading fails if it does not have
// exactly the declared size and checksum.
func (f File) Open() (io.ReadCloser, error) {
	content, err := f.entry.Open()
	if err != nil {
		return nil, Err(CodeInvalidZip, "contains a damaged file: "+f.Path)
	}
	return &verified{content: content, name: f.Path}, nil
}

// verified reports damaged content as a problem of the package.
type verified struct {
	content io.ReadCloser
	name    string
}

func (v *verified) Read(p []byte) (int, error) {
	n, err := v.content.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		return n, Err(CodeInvalidZip, "contains a damaged file: "+v.name)
	}
	return n, err
}

func (v *verified) Close() error { return v.content.Close() }

// ReadFile returns the content of a file of at most limit bytes.
func (f File) ReadFile(limit int64) (raw []byte, err error) {
	if f.Size > limit {
		return nil, Err(CodeTooLarge, fmt.Sprintf("%s must not be larger than %d bytes", f.Path, limit))
	}
	content, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, content.Close()) }()
	return io.ReadAll(content)
}
