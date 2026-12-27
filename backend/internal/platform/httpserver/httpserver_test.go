package httpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const origin = "http://localhost:5173"

func TestCORS(t *testing.T) {
	t.Parallel()

	router := NewRouter(slog.New(slog.DiscardHandler), origin)
	router.Get("/x", func(http.ResponseWriter, *http.Request) {})

	tests := []struct {
		name, method, origin, want string
	}{
		{name: "allowed origin", method: http.MethodGet, origin: origin, want: origin},
		{name: "allowed preflight", method: http.MethodOptions, origin: origin, want: origin},
		{name: "other origin", method: http.MethodGet, origin: "https://evil.example", want: ""},
		{name: "other preflight", method: http.MethodOptions, origin: "https://evil.example", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequestWithContext(t.Context(), tt.method, "/x", nil)
			req.Header.Set("Origin", tt.origin)
			if tt.method == http.MethodOptions {
				req.Header.Set("Access-Control-Request-Method", http.MethodGet)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != tt.want {
				t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, tt.want)
			}
			wantCredentials := ""
			if tt.want != "" {
				wantCredentials = "true"
			}
			if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != wantCredentials {
				t.Errorf("Access-Control-Allow-Credentials = %q, want %q", got, wantCredentials)
			}
		})
	}
}

// A cross-origin page must be able to read the export counts, or it cannot
// tell an empty Aiken file from a failed download.
func TestCORSExposesHeaders(t *testing.T) {
	t.Parallel()

	router := NewRouter(slog.New(slog.DiscardHandler), origin)
	router.Get("/x", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Export-Skipped-Count", "3")
	})
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", nil)
	req.Header.Set("Origin", origin)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	exposed := map[string]bool{}
	for _, name := range strings.Split(rec.Header().Get("Access-Control-Expose-Headers"), ",") {
		exposed[http.CanonicalHeaderKey(strings.TrimSpace(name))] = true
	}
	for _, want := range []string{"Etag", "X-Request-Id", "X-Export-Exported-Count", "X-Export-Skipped-Count"} {
		if !exposed[want] {
			t.Errorf("Access-Control-Expose-Headers = %q, missing %s", rec.Header().Get("Access-Control-Expose-Headers"), want)
		}
	}
}

func TestPanicBecomesLoggedProblem(t *testing.T) {
	t.Parallel()

	var logs strings.Builder
	router := NewRouter(slog.New(slog.NewJSONHandler(&logs, nil)), origin)
	router.Get("/panic", func(http.ResponseWriter, *http.Request) { panic("secret detail") })

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/panic?token=abc", nil)
	req.Header.Set("X-Request-Id", "req-42")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	var problem Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if problem.Code != "internal" || strings.Contains(rec.Body.String(), "secret") {
		t.Errorf("body = %s", rec.Body)
	}
	if got := rec.Header().Get("X-Request-Id"); got != "req-42" {
		t.Errorf("X-Request-Id = %q", got)
	}
	for _, want := range []string{`"request_id":"req-42"`, `"status":500`, "panic recovered"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("logs miss %s: %s", want, logs.String())
		}
	}
	if strings.Contains(logs.String(), "token=abc") {
		t.Error("query string was logged")
	}
}

func TestResponseErrorHandler(t *testing.T) {
	t.Parallel()

	tests := []struct {
		err    error
		status int
		code   string
	}{
		{apperr.ErrValidation, http.StatusBadRequest, "validation_failed"},
		{apperr.InvalidCode("too_many_rows", "too many rows", map[string]string{"file": "over limit"}), http.StatusBadRequest, "too_many_rows"},
		{apperr.ErrUnauthorized, http.StatusUnauthorized, "unauthorized"},
		{apperr.ErrForbidden, http.StatusForbidden, "forbidden"},
		{apperr.ErrNotFound, http.StatusNotFound, "not_found"},
		{apperr.ErrConflict, http.StatusConflict, "conflict"},
		{apperr.ErrRateLimited, http.StatusTooManyRequests, "rate_limited"},
		{apperr.Unauthorized("account_suspended", "suspended"), http.StatusUnauthorized, "account_suspended"},
		{apperr.Forbidden("password_change_required", "change it"), http.StatusForbidden, "password_change_required"},
		{apperr.ErrUnavailable, http.StatusServiceUnavailable, "unavailable"},
		{apperr.Unavailable("smtp_not_configured", "no mail server"), http.StatusServiceUnavailable, "smtp_not_configured"},
		{errors.New("pq: relation users does not exist"), http.StatusInternalServerError, "internal"},
	}

	handle := ResponseErrorHandler(slog.New(slog.DiscardHandler))
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			handle(rec, req, fmt.Errorf("module.Op: %w", tt.err))

			var problem Problem
			if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if rec.Code != tt.status || problem.Code != tt.code {
				t.Errorf("got %d %q, want %d %q", rec.Code, problem.Code, tt.status, tt.code)
			}
			if strings.Contains(rec.Body.String(), "module.Op") || strings.Contains(rec.Body.String(), "relation") {
				t.Errorf("internal error text leaked: %s", rec.Body)
			}
		})
	}
}

func TestRateLimitedProblem(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		err        error
		retryAfter string
	}{
		{"rounds up", apperr.RateLimited(41*time.Second + time.Millisecond), "42"},
		{"whole seconds", apperr.RateLimited(30 * time.Second), "30"},
		{"at least a second", apperr.RateLimited(0), "1"},
		{"without a wait", apperr.ErrRateLimited, "1"},
	}
	handle := ResponseErrorHandler(slog.New(slog.DiscardHandler))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
			handle(rec, req, fmt.Errorf("api.rateLimit: %w", tt.err))

			var problem Problem
			if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if rec.Code != http.StatusTooManyRequests || problem.Code != "rate_limited" {
				t.Errorf("got %d %q, want 429 rate_limited", rec.Code, problem.Code)
			}
			if got := rec.Header().Get("Retry-After"); got != tt.retryAfter {
				t.Errorf("Retry-After = %q, want %q", got, tt.retryAfter)
			}
		})
	}
}

func TestAccessLogLeavesOutLaunchTokens(t *testing.T) {
	t.Parallel()
	var logs strings.Builder
	router := NewRouter(slog.New(slog.NewJSONHandler(&logs, nil)), origin)
	router.Get("/pkg/{token}/*", func(http.ResponseWriter, *http.Request) {})
	for _, target := range []string{"/pkg/secret-token/unit/a.html", "/pkg/secret-token"} {
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
	}
	if strings.Contains(logs.String(), "secret-token") || !strings.Contains(logs.String(), `"path":"/pkg/[token]/unit/a.html"`) {
		t.Errorf("access log = %s", logs.String())
	}
}
