package api

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/modules/system"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// rejectAll accepts no token, so no request can reach a protected handler.
type rejectAll struct{}

func (rejectAll) Authenticate(context.Context, string) (uuid.UUID, error) {
	return uuid.Nil, apperr.ErrUnauthorized
}

var pathParam = regexp.MustCompile(`\{[^}]+\}`)

// Every route outside publicRoutes must reject requests without a valid token.
// The handlers have no dependencies, so reaching one would fail the test.
func TestRoutesRequireAuthentication(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.DiscardHandler)
	router := chi.NewRouter()
	Mount(router, NewServer(system.NewHandler(nil, nil, logger), iam.NewHandler(nil, false)), rejectAll{}, logger)

	registered := map[string]bool{}
	protected := 0
	err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		registered[method+" "+route] = true
		if publicRoutes[method+" "+route] {
			return nil
		}
		protected++
		path := pathParam.ReplaceAllString(route, uuid.NewString())
		for _, authorization := range []string{"", "Bearer ", "Bearer not-a-token", "Basic dXNlcjpwYXNz"} {
			req := httptest.NewRequestWithContext(t.Context(), method, path, nil)
			req.Header.Set("Authorization", authorization)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized || rec.Header().Get("WWW-Authenticate") == "" {
				t.Errorf("%s %s with %q = %d", method, route, authorization, rec.Code)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	if protected != 9 {
		t.Errorf("protected routes = %d, want 9", protected)
	}
	for route := range publicRoutes {
		if !registered[route] {
			t.Errorf("public route %q is not registered", route)
		}
	}
}
