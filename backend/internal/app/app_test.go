package app

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
	"github.com/librian1601/elgo-lms/backend/internal/webui"
)

const testIndex = `<!doctype html><div id="root"></div>`

func testUI(t *testing.T) http.Handler {
	t.Helper()
	ui, err := webui.New(fstest.MapFS{
		"index.html":      {Data: []byte(testIndex)},
		"assets/app-1.js": {Data: []byte("export {}")},
	}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("webui.New: %v", err)
	}
	return ui
}

// TestSetupModeServesInterface boots Setup Mode with a web interface, as the
// single binary does: pages get index.html, the API keeps its answers.
func TestSetupModeServesInterface(t *testing.T) {
	t.Parallel()
	vars := map[string]string{"APP_ENV": config.EnvTest, config.SetupTokenEnv: "ELGO-TEST-0000-0001"}
	env, err := config.ReadEnvironment(config.Source{
		ConfigPath: filepath.Join(t.TempDir(), "elgo.yaml"),
		LookupEnv: func(key string) (string, bool) {
			value, ok := vars[key]
			return value, ok
		},
	})
	if err != nil {
		t.Fatalf("read environment: %v", err)
	}
	srv, err := env.Server()
	if err != nil {
		t.Fatalf("server settings: %v", err)
	}
	var banner bytes.Buffer
	application, err := Boot(t.Context(), Options{
		Env: env, Server: srv, Logger: slog.New(slog.DiscardHandler), Banner: &banner, UI: testUI(t),
	})
	if err != nil {
		t.Fatalf("boot: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := application.Close(t.Context()); closeErr != nil {
			t.Errorf("close: %v", closeErr)
		}
	})
	if application.Mode() != config.ModeSetup {
		t.Fatalf("mode = %v, want Setup Mode", application.Mode())
	}
	// Without FRONTEND_ORIGIN, the installer is on this server.
	if !strings.Contains(banner.String(), "http://localhost:8080/install") {
		t.Errorf("banner does not point at this server:\n%s", banner.String())
	}

	get := func(target string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
		rec := httptest.NewRecorder()
		application.Handler().ServeHTTP(rec, req)
		return rec
	}
	for _, target := range []string{"/", "/install", "/login"} {
		if rec := get(target); rec.Code != http.StatusOK || rec.Body.String() != testIndex {
			t.Errorf("%s = %d %q, want index.html", target, rec.Code, rec.Body.String())
		}
	}
	if rec := get("/assets/app-1.js"); rec.Code != http.StatusOK || rec.Body.String() != "export {}" {
		t.Errorf("asset = %d %q", rec.Code, rec.Body.String())
	}

	problem := func(target string, status int, code string) {
		t.Helper()
		rec := get(target)
		var body struct {
			Code string `json:"code"`
		}
		if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Code != code {
			t.Errorf("%s = %d %q, want %d %s", target, rec.Code, rec.Body.String(), status, code)
		}
	}
	problem("/api/v1/site", http.StatusServiceUnavailable, "setup_required")
	problem("/api/v1/theme", http.StatusServiceUnavailable, "setup_required")
	problem("/api/v1/install/unknown", http.StatusNotFound, "not_found")

	status := get("/api/v1/install/status")
	if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), `"installed":false`) {
		t.Errorf("/api/v1/install/status = %d %q", status.Code, status.Body.String())
	}
}
