package h5p

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgserve"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
)

const (
	pageName   = "index.html"
	bridgeName = "__elgo_h5p_bridge.js"
	// coreFolder is the address of the core, next to the files of the package.
	coreFolder = "__elgo_h5p/"
	stateID    = "__elgo_h5p_init"
	// contentKey is the number by which the page calls its only content.
	contentKey = "1"
)

//go:embed player/bridge.js
var bridgeScript []byte

//go:embed player/texts.json
var textsJSON []byte

//go:embed player/core
var coreFiles embed.FS

// The scripts and styles of the core in the order of H5PCore::$scripts and
// H5PCore::$styles.
var (
	coreScripts = []string{
		"js/jquery.js", "js/h5p.js", "js/h5p-event-dispatcher.js", "js/h5p-x-api-event.js", "js/h5p-x-api.js",
		"js/h5p-content-type.js", "js/h5p-confirmation-dialog.js", "js/h5p-action-bar.js", "js/request-queue.js",
		"js/h5p-tooltip.js",
	}
	coreStyles = []string{
		"styles/h5p-fonts.css", "styles/h5p.css", "styles/h5p-confirmation-dialog.css", "styles/h5p-core-button.css",
		"styles/h5p-theme.css", "styles/h5p-theme-variables.css", "styles/h5p-tooltip.css", "styles/h5p-table.css",
	}
)

var _ pkgserve.GeneratingSource = (*Service)(nil)

// coreFile returns a file of the core.
func coreFile(name string) (pkgserve.Generated, bool, error) {
	contentType := pkgzip.ContentType(name)
	if contentType == "" || !fs.ValidPath(name) {
		return pkgserve.Generated{}, false, nil
	}
	content, err := coreFiles.ReadFile("player/core/" + name)
	if errors.Is(err, fs.ErrNotExist) {
		return pkgserve.Generated{}, false, nil
	}
	if err != nil {
		return pkgserve.Generated{}, false, fmt.Errorf("h5p.coreFile: %w", err)
	}
	return pkgserve.Generated{Content: content, ContentType: contentType}, true, nil
}

// GeneratedFile implements pkgserve.GeneratingSource: the page that plays the
// content, the bridge, and the core. Only the page says anything about the
// activity.
func (s *Service) GeneratedFile(ctx context.Context, claims pkgserve.Claims, basePath, name string) (pkgserve.Generated, bool, error) {
	switch {
	case name == pageName:
		page, err := s.page(ctx, claims, basePath)
		if err != nil {
			return pkgserve.Generated{}, false, fmt.Errorf("h5p.GeneratedFile: %w", err)
		}
		// Some libraries read their own files with a script: sounds, or their
		// library.json.
		return pkgserve.Generated{
			Content: page, ContentType: pkgzip.ContentType(pageName), Launched: true, LoadsPackage: true,
		}, true, nil
	case name == bridgeName:
		return pkgserve.Generated{Content: bridgeScript, ContentType: pkgzip.ContentType(bridgeName)}, true, nil
	case strings.HasPrefix(name, coreFolder):
		return coreFile(strings.TrimPrefix(name, coreFolder))
	default:
		return pkgserve.Generated{}, false, nil
	}
}

// PackageFile implements pkgserve.Source. A package in the recycle bin is not
// served, nor is a revision that has been replaced.
func (s *Service) PackageFile(ctx context.Context, claims pkgserve.Claims, name string) (pkgzip.StoredFile, error) {
	activity, err := s.activities.Find(ctx, claims.ActivityID)
	if err != nil {
		return pkgzip.StoredFile{}, fmt.Errorf("h5p.PackageFile: %w", err)
	}
	if activity.Kind != KindH5p {
		return pkgzip.StoredFile{}, fmt.Errorf("h5p.PackageFile: %w", apperr.ErrNotFound)
	}
	file, err := s.store.GetFile(ctx, claims.ActivityID, claims.RevisionID, name)
	if err != nil {
		return pkgzip.StoredFile{}, fmt.Errorf("h5p.PackageFile: %w", err)
	}
	return file, nil
}

func (s *Service) page(ctx context.Context, claims pkgserve.Claims, basePath string) ([]byte, error) {
	// Also checks that the activity is there and the revision is the current one.
	file, err := s.PackageFile(ctx, claims, contentName)
	if err != nil {
		return nil, err
	}
	current, err := s.store.GetPackage(ctx, claims.ActivityID)
	if err != nil {
		return nil, err
	}
	if current.RevisionID != claims.RevisionID {
		return nil, fmt.Errorf("replaced revision: %w", apperr.ErrNotFound)
	}
	content, err := s.readStored(ctx, file)
	if err != nil {
		return nil, err
	}
	return renderPage(current, content, claims.Context, basePath, s.firstSequence(claims))
}

// firstSequence is the number after which a page counts its statements. A page
// that is loaded again in the same session must go on above the numbers it has
// used, or its statements would count as sent twice: this one rises by ten each
// second since the launch, faster than content reports.
func (s *Service) firstSequence(claims pkgserve.Claims) int {
	sinceLaunch := s.now().Sub(claims.ExpiresAt.Add(-pkgserve.TokenTTL))
	return max(int(sinceLaunch/(100*time.Millisecond)), 0)
}

func (s *Service) readStored(ctx context.Context, file pkgzip.StoredFile) (raw []byte, err error) {
	reader, _, err := s.files.Open(ctx, file.Key)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, reader.Close()) }()
	return io.ReadAll(io.LimitReader(reader, maxContentBytes))
}

// pageState is what bridge.js starts from.
type pageState struct {
	Nonce       string      `json:"nonce"`
	Sequence    int         `json:"sequence"`
	Integration integration `json:"integration"`
}

// integration is the H5PIntegration object, from which the core learns where
// everything is. It has no user: content does not get to know who works on it.
type integration struct {
	BaseURL            string                  `json:"baseUrl"`
	URL                string                  `json:"url"`
	URLLibraries       string                  `json:"urlLibraries"`
	LibraryDirectories map[string]string       `json:"libraryDirectories"`
	PostUserStatistics bool                    `json:"postUserStatistics"`
	SaveFreq           bool                    `json:"saveFreq"`
	Ajax               map[string]string       `json:"ajax"`
	L10n               map[string]any          `json:"l10n"`
	HubIsEnabled       bool                    `json:"hubIsEnabled"`
	Core               assetLists              `json:"core"`
	LoadedJS           []string                `json:"loadedJs"`
	LoadedCSS          []string                `json:"loadedCss"`
	Contents           map[string]pageContents `json:"contents"`
}

type assetLists struct {
	Styles  []string `json:"styles"`
	Scripts []string `json:"scripts"`
}

type pageContents struct {
	assetLists
	Library string `json:"library"`
	// JSONContent is content.json as text.
	JSONContent    string          `json:"jsonContent"`
	FullScreen     string          `json:"fullScreen"`
	ContentURL     string          `json:"contentUrl"`
	URL            string          `json:"url"`
	Title          string          `json:"title"`
	Metadata       map[string]any  `json:"metadata"`
	DisplayOptions map[string]bool `json:"displayOptions"`
}

// metadataFields are the parts of h5p.json that content may ask for.
var metadataFields = []string{
	"title", "a11yTitle", "authors", "changes", "source", "license", "licenseVersion", "licenseExtras",
	"authorComments", "yearFrom", "yearTo", "defaultLanguage", "language",
}

// renderPage makes the page that loads the core, the libraries and the content.
// Everything it refers to is below basePath.
func renderPage(p Package, content []byte, nonce, basePath string, sequence int) ([]byte, error) {
	var meta map[string]any
	if err := json.Unmarshal(p.Meta, &meta); err != nil {
		return nil, fmt.Errorf("h5p.renderPage: %w", err)
	}
	var texts map[string]map[string]string
	if err := json.Unmarshal(textsJSON, &texts); err != nil {
		return nil, fmt.Errorf("h5p.renderPage: %w", err)
	}
	language := contentLanguage(meta)
	// The core speaks the language of the content if it can.
	coreTexts, found := texts[strings.ToLower(strings.SplitN(language, "-", 2)[0])]
	if !found {
		coreTexts = texts["en"]
	}

	core, libraries := assetLists{}, assetLists{Styles: []string{}, Scripts: []string{}}
	for _, name := range coreStyles {
		core.Styles = append(core.Styles, basePath+coreFolder+name)
	}
	for _, name := range coreScripts {
		core.Scripts = append(core.Scripts, basePath+coreFolder+name)
	}
	directories := make(map[string]string, len(p.Libraries))
	main := Library{}
	for _, library := range p.Libraries {
		for _, name := range library.CSS {
			libraries.Styles = append(libraries.Styles, basePath+escapePath(name))
		}
		for _, name := range library.JS {
			libraries.Scripts = append(libraries.Scripts, basePath+escapePath(name))
		}
		directories[fmt.Sprintf("%s-%d.%d", library.MachineName, library.Major, library.Minor)] = escapePath(library.Folder)
		if library.MachineName == p.MainLibrary && fmt.Sprintf("%d.%d.%d", library.Major, library.Minor, library.Patch) == p.MainLibraryVersion {
			main = library
		}
	}
	metadata := make(map[string]any)
	for _, name := range metadataFields {
		if value, exists := meta[name]; exists {
			metadata[name] = value
		}
	}

	root := strings.TrimSuffix(basePath, "/")
	state, err := json.Marshal(pageState{Nonce: nonce, Sequence: sequence, Integration: integration{
		BaseURL: root, URL: root, URLLibraries: root, LibraryDirectories: directories,
		Ajax: map[string]string{}, L10n: map[string]any{"H5P": coreTexts}, Core: core,
		LoadedJS: libraries.Scripts, LoadedCSS: libraries.Styles,
		Contents: map[string]pageContents{"cid-" + contentKey: {
			assetLists: libraries, Library: fmt.Sprintf("%s %d.%d", main.MachineName, main.Major, main.Minor),
			JSONContent: string(trimJSON(content)), FullScreen: "0", ContentURL: basePath + contentDir,
			URL: "urn:uuid:" + p.ActivityID.String(), Title: p.Title, Metadata: metadata,
			// Licences that the content names stay a click away. The core shows its bar
			// only if there are any.
			DisplayOptions: map[string]bool{"frame": true, "copyright": true, "export": false, "embed": false, "icon": false, "copy": false},
		}},
	}})
	if err != nil {
		return nil, fmt.Errorf("h5p.renderPage: %w", err)
	}

	var out bytes.Buffer
	out.WriteString(`<!doctype html><html class="h5p-iframe" lang="` + html.EscapeString(language) + `"><head><meta charset="utf-8">` +
		`<meta name="viewport" content="width=device-width, initial-scale=1"><title>` + html.EscapeString(p.Title) + `</title>` + "\n")
	// json.Marshal writes <, > and & as escapes, so that no value can end the
	// element.
	out.WriteString(`<script type="application/json" id="` + stateID + `">`)
	out.Write(state)
	out.WriteString("</script>\n" + scriptElement(basePath+bridgeName))
	for _, address := range slices.Concat(core.Styles, libraries.Styles) {
		out.WriteString(`<link rel="stylesheet" href="` + html.EscapeString(address) + "\">\n")
	}
	for _, address := range slices.Concat(core.Scripts, libraries.Scripts) {
		out.WriteString(scriptElement(address))
	}
	out.WriteString(`</head><body><div class="h5p-content" data-content-id="` + contentKey + `"></div></body></html>` + "\n")
	return out.Bytes(), nil
}

func scriptElement(address string) string {
	return `<script src="` + html.EscapeString(address) + "\"></script>\n"
}

// contentLanguage returns the language tag of the content, or "" as an unknown
// language is written in HTML.
func contentLanguage(meta map[string]any) string {
	for _, name := range []string{"defaultLanguage", "language"} {
		if tag, isText := meta[name].(string); isText && tag != "" && tag != "und" {
			return tag
		}
	}
	return ""
}

// escapePath writes a path of the package as a relative address.
func escapePath(name string) string {
	segments := strings.Split(name, "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	return strings.Join(segments, "/")
}
