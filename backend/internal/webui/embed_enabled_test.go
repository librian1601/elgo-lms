//go:build embed_ui

package webui

import (
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
)

// TestEmbeddedInterface checks the interface make build-release embeds:
// go test -tags embed_ui ./internal/webui/...
func TestEmbeddedInterface(t *testing.T) {
	t.Parallel()
	ui, err := Handler()
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	if ui == nil {
		t.Fatal("Handler is nil with embed_ui")
	}
	h := Wrap(httpserver.NewRouter(slog.New(slog.DiscardHandler), "http://localhost:5173"), ui)

	for _, target := range []string{"/", "/install", "/login", "/courses/1/activities/2"} {
		rec := serve(t, h, http.MethodGet, target, nil)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `id="root"`) {
			t.Errorf("%s = %d, want the embedded index.html", target, rec.Code)
		}
		if got := rec.Header().Get("Content-Security-Policy"); got != framePolicy {
			t.Errorf("%s: Content-Security-Policy = %q, want %q", target, got, framePolicy)
		}
	}

	assets, err := fs.Glob(dist, "dist/assets/*.js")
	if err != nil || len(assets) == 0 {
		t.Fatalf("no embedded JavaScript assets (err = %v)", err)
	}
	asset := serve(t, h, http.MethodGet, strings.TrimPrefix(assets[0], "dist"), nil)
	if asset.Code != http.StatusOK || asset.Header().Get("Cache-Control") != immutableCache {
		t.Errorf("%s = %d, Cache-Control %q", assets[0], asset.Code, asset.Header().Get("Cache-Control"))
	}

	status := serve(t, h, http.MethodGet, "/api/v1/install/status", nil)
	if status.Code != http.StatusNotFound || status.Header().Get("Content-Type") != "application/problem+json" {
		t.Errorf("/api/v1/install/status = %d %q, want a JSON 404", status.Code, status.Header().Get("Content-Type"))
	}
}
