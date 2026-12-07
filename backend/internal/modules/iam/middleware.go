package iam

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
)

type clientInfoKey struct{}

// Authenticator resolves an access token to its user. *Service implements it.
type Authenticator interface {
	Authenticate(ctx context.Context, accessToken string) (uuid.UUID, error)
}

// Authenticate requires a Bearer access token of a live session on every request
// that isPublic does not exempt, and records the caller in the request context.
func Authenticate(authenticator Authenticator, isPublic func(*http.Request) bool,
	onError func(http.ResponseWriter, *http.Request, error),
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Responses carry tokens and personal data.
			w.Header().Set("Cache-Control", "no-store")
			ctx := context.WithValue(r.Context(), clientInfoKey{}, clientInfoFrom(r))

			if !isPublic(r) {
				scheme, raw, found := strings.Cut(r.Header.Get("Authorization"), " ")
				if !found || !strings.EqualFold(scheme, "Bearer") {
					w.Header().Set("WWW-Authenticate", "Bearer")
					onError(w, r, apperr.ErrUnauthorized)
					return
				}
				userID, err := authenticator.Authenticate(ctx, strings.TrimSpace(raw))
				if err != nil {
					// Other errors, such as a database outage, are not the
					// token's fault and must not look like a logout.
					if errors.Is(err, apperr.ErrUnauthorized) {
						w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
					}
					onError(w, r, err)
					return
				}
				ctx = authctx.WithUserID(ctx, userID)
				httpserver.SetLogUserID(ctx, userID.String())
			}

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// clientInfoFrom uses the peer address. Forwarding headers can be forged, so
// they are ignored until a trusted proxy is configured.
func clientInfoFrom(r *http.Request) ClientInfo {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	return ClientInfo{UserAgent: r.UserAgent(), IPAddress: ip}
}

func clientInfo(ctx context.Context) ClientInfo {
	info, ok := ctx.Value(clientInfoKey{}).(ClientInfo)
	if !ok {
		return ClientInfo{}
	}
	return info
}
