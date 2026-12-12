//go:build !embed_ui

package webui

import "net/http"

// Handler returns no handler: this build serves the API only. The frontend
// runs on its own (make dev-frontend), and tests need no frontend build.
func Handler() (http.Handler, error) { return nil, nil }
