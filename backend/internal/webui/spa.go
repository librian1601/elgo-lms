// Package webui serves the single-page application next to the API, for the
// single-binary release (make build-release, build tag embed_ui). Without
// that tag Handler returns nil and the server serves the API only.
package webui

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"
)

const (
	indexFile    = "index.html"
	assetsPrefix = "assets/"

	// Vite fingerprints every file below assets/, so a name never changes
	// its content.
	immutableCache = "public, max-age=31536000, immutable"
	// index.html names the current assets: revalidate it on every visit.
	revalidateCache = "no-cache"

	// framePolicy keeps every frame of the interface on this origin, wherever
	// its content tries to go. Uploaded packages run their own scripts, and no
	// policy of a package page can stop it from leaving for another site
	// (pkgserve); only the page around the frame can. The one directive leaves
	// API calls, WebSockets, fonts and assets as they are.
	//
	// The two exceptions are the video players the home page may embed, by the
	// path of the player: the site module builds no other address
	// (modules/site/homepage_urls.go). A package that sends its frame there
	// reaches a video player, never a site of its author.
	framePolicy = "frame-src 'self' https://www.youtube-nocookie.com/embed/ https://player.vimeo.com/video/"
)

// SPA serves the files of a built single-page application and answers every
// other page address with index.html, so that the client-side router takes
// over. Wrap keeps it away from the API.
type SPA struct {
	files     fs.FS
	logger    *slog.Logger
	index     []byte
	indexETag string
}

// New serves files, whose root holds index.html.
func New(files fs.FS, logger *slog.Logger) (*SPA, error) {
	index, err := fs.ReadFile(files, indexFile)
	if err != nil {
		return nil, fmt.Errorf("webui: read %s: %w", indexFile, err)
	}
	sum := sha256.Sum256(index)
	return &SPA{files: files, logger: logger, index: index, indexETag: `"` + hex.EncodeToString(sum[:16]) + `"`}, nil
}

// Wrap serves the API paths (/api, /ws and the content packages of /pkg, with
// everything below them) with api, and every other path with ui. A nil ui means no web interface: api
// serves everything, as in development.
func Wrap(api, ui http.Handler) http.Handler {
	if ui == nil {
		return api
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The cleaned path too: /x/../api/... must not reach the interface.
		if isAPIPath(r.URL.Path) || isAPIPath(path.Clean("/"+r.URL.Path)) {
			api.ServeHTTP(w, r)
			return
		}
		ui.ServeHTTP(w, r)
	})
}

// isAPIPath reports whether p belongs to the API or operational probes, whose
// routes must reach the Go backend and never become index.html.
func isAPIPath(p string) bool {
	if p == "/healthz" || p == "/readyz" || p == "/metrics" {
		return true
	}
	for _, prefix := range []string{"/api", "/ws", "/pkg"} {
		if p == prefix || strings.HasPrefix(p, prefix+"/") {
			return true
		}
	}
	return false
}

func (s *SPA) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")

	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" || name == indexFile {
		s.serveIndex(w, r)
		return
	}
	served, err := s.serveFile(w, r, name)
	if served {
		return
	}
	if err != nil {
		s.logger.ErrorContext(r.Context(), "serve web interface file", slog.Any("error", err))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	// A missing file (a stale asset, say) is a 404: index.html in its place
	// would break the page that asked for it.
	if strings.HasPrefix(name, assetsPrefix) || strings.Contains(path.Base(name), ".") {
		http.NotFound(w, r)
		return
	}
	// Any other address is a page of the client-side router.
	s.serveIndex(w, r)
}

func (s *SPA) serveIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", revalidateCache)
	w.Header().Set("ETag", s.indexETag)
	w.Header().Set("Content-Security-Policy", framePolicy)
	http.ServeContent(w, r, indexFile, time.Time{}, bytes.NewReader(s.index))
}

// serveFile serves name if it is a regular file that is not hidden. It
// reports false, with a nil error, if there is no such file.
func (s *SPA) serveFile(w http.ResponseWriter, r *http.Request, name string) (bool, error) {
	for segment := range strings.SplitSeq(name, "/") {
		if strings.HasPrefix(segment, ".") {
			return false, nil
		}
	}
	file, err := s.files.Open(name)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrInvalid) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("webui: open %s: %w", name, err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			s.logger.WarnContext(r.Context(), "close web interface file", slog.Any("error", closeErr))
		}
	}()
	info, err := file.Stat()
	if err != nil {
		return false, fmt.Errorf("webui: stat %s: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		return false, nil
	}
	content, ok := file.(io.ReadSeeker)
	if !ok {
		return false, fmt.Errorf("webui: %s cannot seek", name)
	}
	if strings.HasPrefix(name, assetsPrefix) {
		w.Header().Set("Cache-Control", immutableCache)
	} else {
		w.Header().Set("Cache-Control", revalidateCache)
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), content)
	return true, nil
}
