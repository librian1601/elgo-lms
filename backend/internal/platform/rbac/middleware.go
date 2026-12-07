package rbac

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

// Authorizer is satisfied by *Checker.
type Authorizer interface {
	Require(ctx context.Context, userID uuid.UUID, capability string, contextType ContextType, contextID *uuid.UUID) error
}

// RequireCapability guards routes that need a system-level capability. It must
// run after authentication. Checks that depend on a resource belong in the
// service, which knows the context.
func RequireCapability(authorizer Authorizer, capability string, onError func(http.ResponseWriter, *http.Request, error)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, ok := authctx.UserID(r.Context())
			if !ok {
				onError(w, r, apperr.ErrUnauthorized)
				return
			}
			if err := authorizer.Require(r.Context(), userID, capability, ContextSystem, nil); err != nil {
				onError(w, r, err)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
