package iam

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
)

// stubAuthenticator accepts any token as its caller.
type stubAuthenticator struct{ caller Caller }

func (s stubAuthenticator) AuthenticateSession(context.Context, string) (Caller, error) {
	return s.caller, nil
}

// A session that must change its password reaches session routes and public
// ones, and nothing else.
func TestMiddlewareHoldsSessionsThatMustChangeThePassword(t *testing.T) {
	t.Parallel()

	userID := uuid.New()
	tests := []struct {
		access     Access
		mustChange bool
		want       int
	}{
		{AccessRequired, false, http.StatusOK},
		{AccessRequired, true, http.StatusForbidden},
		{AccessOptional, true, http.StatusForbidden},
		{AccessSession, true, http.StatusOK},
		{AccessSession, false, http.StatusOK},
		{AccessPublic, true, http.StatusOK},
	}
	for _, tt := range tests {
		reached := false
		handler := Authenticate(stubAuthenticator{Caller{UserID: userID, MustChangePassword: tt.mustChange}},
			func(*http.Request) Access { return tt.access },
			httpserver.ResponseErrorHandler(slog.New(slog.DiscardHandler)),
		)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reached = true
			if got, ok := authctx.UserID(r.Context()); tt.access != AccessPublic && (!ok || got != userID) {
				t.Errorf("caller = %v, %v", got, ok)
			}
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer token")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tt.want || reached != (tt.want == http.StatusOK) {
			t.Errorf("access %d, must change %v: status %d, reached %v", tt.access, tt.mustChange, rec.Code, reached)
		}
		if tt.want == http.StatusForbidden {
			var problem httpserver.Problem
			if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil || problem.Code != "password_change_required" {
				t.Errorf("problem = %s, %v", rec.Body, err)
			}
		}
	}
}
