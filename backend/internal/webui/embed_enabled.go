//go:build embed_ui

package webui

import (
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
)

// dist is frontend/dist, copied here by make build-release.
//
//go:embed all:dist
var dist embed.FS

// Handler serves the embedded single-page application. It fails if the
// binary was built without one: make build-release copies it first.
func Handler() (http.Handler, error) {
	files, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil, fmt.Errorf("webui: %w", err)
	}
	spa, err := New(files, slog.Default())
	if err != nil {
		return nil, fmt.Errorf("built with embed_ui but without the web interface (run make build-release): %w", err)
	}
	return spa, nil
}
