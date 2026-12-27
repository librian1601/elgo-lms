package h5p

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
)

const (
	manifestName = "h5p.json"
	libraryName  = "library.json"
	contentDir   = "content"
	contentName  = contentDir + "/content.json"

	// maxDescriptionBytes bounds h5p.json and each library.json.
	maxDescriptionBytes = 1 << 20
	// maxContentBytes bounds content.json, which goes into the page.
	maxContentBytes = 5 << 20
	// maxEntries allows for the editing tools that every package brings along,
	// with a translation into dozens of languages each. They are not kept.
	maxEntries = 8000

	maxManifestTitleLen = 255
)

var machineNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,255}$`)

// number is a version number, which H5P files write as a number or as a string.
type number int

func (n *number) UnmarshalJSON(raw []byte) error {
	value, err := strconv.ParseUint(string(bytes.Trim(raw, `"`)), 10, 32)
	if err != nil || value > 99999 {
		return errors.New("is not a version number")
	}
	*n = number(value) // #nosec G115 -- bounded above
	return nil
}

// reference names a library that something depends on.
type reference struct {
	MachineName  string `json:"machineName"`
	MajorVersion number `json:"majorVersion"`
	MinorVersion number `json:"minorVersion"`
}

func (r reference) String() string {
	return fmt.Sprintf("%s %d.%d", r.MachineName, r.MajorVersion, r.MinorVersion)
}

// manifestFile is the part of h5p.json that is needed here.
type manifestFile struct {
	Title                 string      `json:"title"`
	MainLibrary           string      `json:"mainLibrary"`
	PreloadedDependencies []reference `json:"preloadedDependencies"`
	DynamicDependencies   []reference `json:"dynamicDependencies"`
}

type asset struct {
	Path string `json:"path"`
}

// libraryFile is the part of a library.json that is needed here.
type libraryFile struct {
	reference
	PatchVersion          number      `json:"patchVersion"`
	PreloadedDependencies []reference `json:"preloadedDependencies"`
	PreloadedCSS          []asset     `json:"preloadedCss"`
	PreloadedJS           []asset     `json:"preloadedJs"`
}

// manifest is what a package says of itself.
type manifest struct {
	title       string
	mainLibrary string
	mainVersion string
	meta        json.RawMessage
	// libraries has every library after those it depends on.
	libraries []Library
}

func invalid(format string, args ...any) error {
	return pkgzip.Err(pkgzip.CodeH5PInvalid, fmt.Sprintf(format, args...))
}

// limits returns the limits of an H5P package of at most maxArchive bytes.
func limits(maxArchive int64) pkgzip.Limits {
	limits := pkgzip.DefaultLimits(maxArchive)
	limits.MaxEntries = maxEntries
	return limits
}

// readManifest reads h5p.json, checks content.json, and finds the libraries that
// the content needs.
func readManifest(archive *pkgzip.Archive) (manifest, error) {
	raw, err := readJSON(archive, manifestName, maxDescriptionBytes)
	if err != nil {
		return manifest{}, err
	}
	var file manifestFile
	if err = json.Unmarshal(raw, &file); err != nil {
		return manifest{}, invalid("h5p.json is not a valid description")
	}
	// Titles are written as HTML text.
	title := strings.TrimSpace(html.UnescapeString(file.Title))
	switch {
	case title == "":
		return manifest{}, invalid("h5p.json has no title")
	case utf8.RuneCountInString(title) > maxManifestTitleLen || strings.ContainsFunc(title, unicode.IsControl):
		return manifest{}, invalid("h5p.json has a title that is too long or has control characters")
	case file.MainLibrary == "":
		return manifest{}, invalid("h5p.json has no mainLibrary")
	case !machineNamePattern.MatchString(file.MainLibrary):
		return manifest{}, invalid("h5p.json has a mainLibrary that is not the name of a library")
	case len(file.PreloadedDependencies) == 0:
		return manifest{}, invalid("h5p.json has no preloadedDependencies")
	}
	at := slices.IndexFunc(file.PreloadedDependencies, func(r reference) bool { return r.MachineName == file.MainLibrary })
	if at < 0 {
		return manifest{}, invalid("h5p.json does not list %s in preloadedDependencies", file.MainLibrary)
	}
	if _, err = readJSON(archive, contentName, maxContentBytes); err != nil {
		return manifest{}, err
	}
	meta, err := storable(raw)
	if err != nil {
		return manifest{}, err
	}

	index, err := indexLibraries(archive)
	if err != nil {
		return manifest{}, err
	}
	order := loadOrder{index: index, state: make(map[reference]int)}
	// Exports list libraries that only some parts of the content use as dynamic.
	for _, needed := range slices.Concat(file.PreloadedDependencies, file.DynamicDependencies) {
		if err = order.visit(needed, manifestName, nil); err != nil {
			return manifest{}, err
		}
	}
	version := file.PreloadedDependencies[at]
	return manifest{
		title: title, mainLibrary: file.MainLibrary, meta: meta, libraries: order.sorted,
		mainVersion: fmt.Sprintf("%d.%d.%d", version.MajorVersion, version.MinorVersion, index[version].Patch),
	}, nil
}

// readJSON returns a JSON object of the package, without a byte order mark.
func readJSON(archive *pkgzip.Archive, name string, limit int64) ([]byte, error) {
	file, found := archive.Lookup(name)
	if !found {
		return nil, pkgzip.Err(pkgzip.CodeNotH5P, "contains no "+name)
	}
	raw, err := file.ReadFile(limit)
	if err != nil {
		return nil, err
	}
	raw = trimJSON(raw)
	if !json.Valid(raw) || raw[0] != '{' {
		return nil, invalid("%s is not a valid JSON object", file.Path)
	}
	return raw, nil
}

func trimJSON(raw []byte) []byte {
	return bytes.TrimSpace(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")))
}

// storable rewrites h5p.json so that a jsonb column takes it, which refuses
// numbers and characters that other readers of JSON let through.
func storable(raw []byte) (json.RawMessage, error) {
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, invalid("h5p.json is not a valid description")
	}
	clean, err := json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("h5p.storable: %w", err)
	}
	if bytes.Contains(clean, []byte(`\u0000`)) {
		return nil, invalid("h5p.json contains a null character")
	}
	return clean, nil
}

// indexedLibrary is a library of the package with what it depends on.
type indexedLibrary struct {
	Library
	dependencies []reference
}

// indexLibraries reads every library.json. Libraries go by what that file says:
// their folders are named in more than one way.
func indexLibraries(archive *pkgzip.Archive) (map[reference]indexedLibrary, error) {
	index := make(map[reference]indexedLibrary)
	for _, file := range archive.Files() {
		folder, name := path.Split(file.Path)
		folder = strings.TrimSuffix(folder, "/")
		if name != libraryName || folder == "" || folder == contentDir || strings.Contains(folder, "/") {
			continue
		}
		raw, err := readJSON(archive, file.Path, maxDescriptionBytes)
		if err != nil {
			return nil, err
		}
		var described libraryFile
		if err = json.Unmarshal(raw, &described); err != nil || !machineNamePattern.MatchString(described.MachineName) {
			return nil, invalid("%s does not describe a library", file.Path)
		}
		if known, exists := index[described.reference]; exists {
			return nil, invalid("%s and %s hold the same library", known.Folder, folder)
		}
		found := indexedLibrary{
			Library: Library{
				MachineName: described.MachineName, Major: int(described.MajorVersion), Minor: int(described.MinorVersion),
				Patch: int(described.PatchVersion), Folder: folder,
			},
			dependencies: described.PreloadedDependencies,
		}
		if found.CSS, err = assetPaths(folder, described.PreloadedCSS); err != nil {
			return nil, err
		}
		if found.JS, err = assetPaths(folder, described.PreloadedJS); err != nil {
			return nil, err
		}
		index[described.reference] = found
	}
	return index, nil
}

// assetPaths turns the paths of a library into paths of the package.
func assetPaths(folder string, assets []asset) ([]string, error) {
	paths := make([]string, 0, len(assets))
	for _, listed := range assets {
		name, err := pkgzip.CleanPath(folder + "/" + listed.Path)
		if err != nil {
			return nil, err
		}
		paths = append(paths, name)
	}
	return paths, nil
}

// States of a library while the load order is found.
const (
	unvisited = iota
	visiting
	visited
)

// loadOrder sorts libraries so that each comes after those it depends on.
type loadOrder struct {
	index  map[reference]indexedLibrary
	state  map[reference]int
	sorted []Library
}

// visit adds a library after everything it needs. trail has the libraries that
// led here, from the first one on.
func (o *loadOrder) visit(needed reference, by string, trail []string) error {
	name := needed.String()
	switch o.state[needed] {
	case visited:
		return nil
	case visiting:
		circle := append(slices.Clone(trail[slices.Index(trail, name):]), name)
		return pkgzip.Err(pkgzip.CodeLibraryCycle, "has libraries that depend on one another: "+strings.Join(circle, " → "))
	}
	library, found := o.index[needed]
	if !found {
		return pkgzip.Err(pkgzip.CodeLibraryMissing, fmt.Sprintf("does not contain the library %s, which %s needs", printable(name), by))
	}
	o.state[needed] = visiting
	trail = append(trail, name)
	for _, dependency := range library.dependencies {
		if err := o.visit(dependency, name, trail); err != nil {
			return err
		}
	}
	o.state[needed] = visited
	o.sorted = append(o.sorted, library.Library)
	return nil
}

// printable shortens a name out of the package for an error message.
func printable(name string) string {
	if runes := []rune(name); len(runes) > 100 {
		return string(runes[:100]) + "…"
	}
	return name
}

// playerFiles leaves out what only the authoring tools of H5P use, and pages,
// which no content needs: the one that is shown is made by this module. Every
// stylesheet and script to load has to be there.
func (m manifest) playerFiles(archive *pkgzip.Archive) (*pkgzip.Archive, error) {
	folders := make(map[string]struct{}, len(m.libraries))
	for _, library := range m.libraries {
		folders[library.Folder] = struct{}{}
		if err := checkAssets(archive, library.CSS, ".css"); err != nil {
			return nil, err
		}
		if err := checkAssets(archive, library.JS, ".js"); err != nil {
			return nil, err
		}
	}
	return archive.Only(func(file pkgzip.File) bool {
		if pkgzip.IsDocument(file.ContentType) {
			return false
		}
		folder, rest, nested := strings.Cut(file.Path, "/")
		if !nested {
			return false
		}
		if folder == contentDir {
			return true
		}
		_, loaded := folders[folder]
		return loaded && !isAuthoringFile(rest)
	}), nil
}

func checkAssets(archive *pkgzip.Archive, paths []string, extension string) error {
	for _, name := range paths {
		// Served by their exact names.
		if file, found := archive.Lookup(name); !found || file.Path != name {
			return pkgzip.Err(pkgzip.CodeBrokenReference, "does not contain "+printable(name)+", which its library needs")
		}
		if pkgzip.ContentType(name) != pkgzip.ContentType(extension) {
			return invalid("%s is not a %s file", printable(name), extension)
		}
	}
	return nil
}

// isAuthoringFile judges by the path inside a library folder.
func isAuthoringFile(name string) bool {
	if strings.HasPrefix(name, "language/") {
		return true
	}
	switch name {
	case "semantics.json", "upgrades.js", "presave.js", "package.json", "package-lock.json":
		return true
	default:
		return false
	}
}
