package iam

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
)

type clientInfoKey struct{}

// Authenticator resolves an access token to its caller. *Service implements it.
type Authenticator interface {
	AuthenticateSession(ctx context.Context, accessToken string) (Caller, error)
}

// Access says how a route treats the Authorization header.
type Access int

const (
	// AccessRequired demands a valid token. It is the zero value, so a route
	// nobody classified is protected.
	AccessRequired Access = iota
	// AccessOptional serves anonymous requests, and identifies callers that send
	// a token. A bad token is still rejected, so clients learn to refresh it.
	AccessOptional
	// AccessPublic ignores the header.
	AccessPublic
	// AccessSession demands a valid token, and also serves a session that must
	// change its password before anything else: every other route refuses one
	// with 403 password_change_required.
	AccessSession
)

// Authenticate verifies the Bearer access token of a live session as accessOf
// demands, and records the caller in the request context.
func Authenticate(authenticator Authenticator, accessOf func(*http.Request) Access,
	onError func(http.ResponseWriter, *http.Request, error),
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Responses carry tokens and personal data.
			w.Header().Set("Cache-Control", "no-store")
			ctx := context.WithValue(r.Context(), clientInfoKey{}, clientInfoFrom(r))

			access := accessOf(r)
			anonymous := access == AccessOptional && len(r.Header.Values("Authorization")) == 0
			if access != AccessPublic && !anonymous {
				scheme, raw, found := strings.Cut(r.Header.Get("Authorization"), " ")
				if !found || !strings.EqualFold(scheme, "Bearer") {
					w.Header().Set("WWW-Authenticate", "Bearer")
					onError(w, r, apperr.ErrUnauthorized)
					return
				}
				caller, err := authenticator.AuthenticateSession(ctx, strings.TrimSpace(raw))
				if err != nil {
					// Other errors, such as a database outage, are not the
					// token's fault and must not look like a logout.
					if errors.Is(err, apperr.ErrUnauthorized) {
						w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
					}
					onError(w, r, err)
					return
				}
				httpserver.SetLogUserID(ctx, caller.UserID.String())
				if caller.MustChangePassword && access != AccessSession {
					onError(w, r, errPasswordChangeRequired)
					return
				}
				ctx = authctx.WithUserID(ctx, caller.UserID)
			}

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// clientInfoFrom uses the trusted-proxy-aware client IP attached by NewRouter
// (falling back to the direct peer address when called outside NewRouter).
func clientInfoFrom(r *http.Request) ClientInfo {
	return ClientInfo{UserAgent: r.UserAgent(), IPAddress: httpserver.RequestClientIP(r)}
}

func clientInfo(ctx context.Context) ClientInfo {
	info, ok := ctx.Value(clientInfoKey{}).(ClientInfo)
	if !ok {
		return ClientInfo{}
	}
	return info
}
