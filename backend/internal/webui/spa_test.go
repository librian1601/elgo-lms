package webui

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
)

const (
	testIndex = `<!doctype html><html><body><div id="root"></div></body></html>`
	testAsset = `console.log("elgo")`
)

func testSPA(t *testing.T) *SPA {
	t.Helper()
	spa, err := New(fstest.MapFS{
		"index.html":           {Data: []byte(testIndex)},
		"favicon.svg":          {Data: []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)},
		"assets/index-AbC1.js": {Data: []byte(testAsset)},
		".gitkeep":             {Data: nil},
		"assets/.hidden.js":    {Data: []byte("hidden")},
	}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return spa
}

func serve(t *testing.T, h http.Handler, method, target string, header http.Header) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, target, nil)
	for key, values := range header {
		req.Header[key] = values
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestNewNeedsIndex(t *testing.T) {
	t.Parallel()
	if _, err := New(fstest.MapFS{"assets/a.js": {Data: []byte("x")}}, slog.New(slog.DiscardHandler)); err == nil {
		t.Fatal("New accepted a build without index.html")
	}
}

func TestSPAServesFiles(t *testing.T) {
	t.Parallel()
	spa := testSPA(t)

	asset := serve(t, spa, http.MethodGet, "/assets/index-AbC1.js", nil)
	if asset.Code != http.StatusOK || asset.Body.String() != testAsset {
		t.Fatalf("asset = %d %q", asset.Code, asset.Body.String())
	}
	if got := asset.Header().Get("Cache-Control"); got != immutableCache {
		t.Errorf("asset Cache-Control = %q, want %q", got, immutableCache)
	}
	if got := asset.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/javascript") {
		t.Errorf("asset Content-Type = %q", got)
	}
	if got := asset.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}

	icon := serve(t, spa, http.MethodGet, "/favicon.svg", nil)
	if icon.Code != http.StatusOK || icon.Header().Get("Cache-Control") != revalidateCache {
		t.Errorf("favicon = %d, Cache-Control %q", icon.Code, icon.Header().Get("Cache-Control"))
	}

	for _, target := range []string{"/", "/index.html"} {
		index := serve(t, spa, http.MethodGet, target, nil)
		if index.Code != http.StatusOK || index.Body.String() != testIndex {
			t.Errorf("%s = %d %q", target, index.Code, index.Body.String())
		}
		if got := index.Header().Get("Cache-Control"); got != revalidateCache {
			t.Errorf("%s Cache-Control = %q, want %q", target, got, revalidateCache)
		}
	}
}

func TestSPAFallsBackToIndex(t *testing.T) {
	t.Parallel()
	spa := testSPA(t)
	for _, target := range []string{
		"/install", "/login", "/dashboard", "/courses/0193-abcd/activities/0193-ef01",
		"/admin/users/new", "/assets", "/install?step=2",
	} {
		rec := serve(t, spa, http.MethodGet, target, nil)
		if rec.Code != http.StatusOK || rec.Body.String() != testIndex {
			t.Errorf("%s = %d %q, want index.html", target, rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); got != revalidateCache {
			t.Errorf("%s Cache-Control = %q", target, got)
		}
		if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
			t.Errorf("%s Content-Type = %q", target, got)
		}
	}
}

func TestSPAMissingFiles(t *testing.T) {
	t.Parallel()
	spa := testSPA(t)
	// A stale asset or another missing file is a 404, never index.html; so
	// are hidden files.
	for _, target := range []string{
		"/assets/index-Old9.js", "/assets/chunk/missing.css", "/robots.txt", "/.gitkeep", "/assets/.hidden.js",
	} {
		rec := serve(t, spa, http.MethodGet, target, nil)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", target, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "root") {
			t.Errorf("%s served index.html", target)
		}
	}
}

func TestSPAMethods(t *testing.T) {
	t.Parallel()
	spa := testSPA(t)

	head := serve(t, spa, http.MethodHead, "/install", nil)
	if head.Code != http.StatusOK || head.Body.Len() != 0 {
		t.Errorf("HEAD = %d with %d bytes", head.Code, head.Body.Len())
	}
	post := serve(t, spa, http.MethodPost, "/install", nil)
	if post.Code != http.StatusMethodNotAllowed || post.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("POST = %d, Allow %q", post.Code, post.Header().Get("Allow"))
	}
}

func TestSPARevalidatesIndex(t *testing.T) {
	t.Parallel()
	spa := testSPA(t)
	first := serve(t, spa, http.MethodGet, "/login", nil)
	etag := first.Header().Get("ETag")
	if etag == "" {
		t.Fatal("index.html has no ETag")
	}
	again := serve(t, spa, http.MethodGet, "/dashboard", http.Header{"If-None-Match": {etag}})
	if again.Code != http.StatusNotModified {
		t.Errorf("revalidation = %d, want 304", again.Code)
	}
}

// TestIndexKeepsFramesOnThisOrigin: without the header, a script in an
// uploaded package could send its frame to another site. Only the two video
// players of the home page are let through.
func TestIndexKeepsFramesOnThisOrigin(t *testing.T) {
	t.Parallel()
	const want = "frame-src 'self' https://www.youtube-nocookie.com/embed/ https://player.vimeo.com/video/"
	api := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'none'")
	})
	h := Wrap(api, testSPA(t))

	index := serve(t, h, http.MethodGet, "/", nil)
	// A browser applies the headers of a 304 to the page it has stored.
	revalidate := http.Header{"If-None-Match": {index.Header().Get("ETag")}}
	for _, tt := range []struct {
		name, method, target string
		header               http.Header
		code                 int
	}{
		{"start page", http.MethodGet, "/", nil, http.StatusOK},
		{"index.html", http.MethodGet, "/index.html", nil, http.StatusOK},
		{"page of the router", http.MethodGet, "/courses/1/activities/2", nil, http.StatusOK},
		{"installer", http.MethodGet, "/install", nil, http.StatusOK},
		{"HEAD", http.MethodHead, "/login", nil, http.StatusOK},
		{"stored page", http.MethodGet, "/dashboard", revalidate, http.StatusNotModified},
	} {
		rec := serve(t, h, tt.method, tt.target, tt.header)
		// The exact value: another directive could break the API, WebSockets
		// or assets.
		if got := rec.Header().Values("Content-Security-Policy"); rec.Code != tt.code || len(got) != 1 || got[0] != want {
			t.Errorf("%s = %d, Content-Security-Policy %q, want %d and only %q", tt.name, rec.Code, got, tt.code, want)
		}
	}

	// Packages and the API keep the policy they set themselves.
	for _, target := range []string{"/pkg/token/index.html", "/api/v1/site"} {
		rec := serve(t, h, http.MethodGet, target, nil)
		if got := rec.Header().Values("Content-Security-Policy"); len(got) != 1 || got[0] != "default-src 'none'" {
			t.Errorf("%s: Content-Security-Policy = %q, want the one of the API", target, got)
		}
	}
}

// TestWrapKeepsAPIPaths proves that the API keeps its paths, so that a route
// it does not serve, such as /api/v1/install/status in Live Mode, stays a
// JSON 404 and never becomes index.html.
func TestWrapKeepsAPIPaths(t *testing.T) {
	t.Parallel()
	logger := slog.New(slog.DiscardHandler)
	api := httpserver.NewRouter(logger, "http://localhost:5173")
	api.Get("/api/v1/site", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(`{"default_locale":"en"}`)); err != nil {
			t.Errorf("write: %v", err)
		}
	})
	h := Wrap(api, testSPA(t))

	site := serve(t, h, http.MethodGet, "/api/v1/site", nil)
	if site.Code != http.StatusOK || !strings.Contains(site.Body.String(), "default_locale") {
		t.Errorf("/api/v1/site = %d %q", site.Code, site.Body.String())
	}

	for _, target := range []string{
		"/api/v1/install/status", "/api/v1/install/complete", "/api", "/api/", "/api/v2/anything",
		"/ws", "/ws/quiz-attempts/1", "/pkg/token/index.html", "/install/../api/v1/install/status",
		"/healthz", "/readyz", "/metrics",
	} {
		rec := serve(t, h, http.MethodGet, target, nil)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", target, rec.Code)
			continue
		}
		if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
			t.Errorf("%s Content-Type = %q, want application/problem+json", target, got)
		}
		var problem struct {
			Code string `json:"code"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil || problem.Code != "not_found" {
			t.Errorf("%s body = %q, want a not_found problem", target, rec.Body.String())
		}
	}

	// Names that merely start like the API are pages.
	for _, target := range []string{"/install", "/apiary", "/wsdl", "/pkgs", "/"} {
		rec := serve(t, h, http.MethodGet, target, nil)
		if rec.Code != http.StatusOK || rec.Body.String() != testIndex {
			t.Errorf("%s = %d %q, want index.html", target, rec.Code, rec.Body.String())
		}
	}
}

func TestWrapWithoutUI(t *testing.T) {
	t.Parallel()
	api := http.NotFoundHandler()
	rec := serve(t, Wrap(api, nil), http.MethodGet, "/install", nil)
	if rec.Code != http.StatusNotFound {
		t.Errorf("without a web interface /install = %d, want the API's 404", rec.Code)
	}
}
