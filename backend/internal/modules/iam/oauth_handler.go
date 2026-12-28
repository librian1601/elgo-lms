package iam

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	oauthStateCookieName = "elgo_oauth_state"
	oauthStateCookiePath = "/api/v1/auth/oauth"
	// oauthResultPath is the page of the frontend that shows the outcome.
	oauthResultPath = "/auth/oauth/callback"
)

// oauthRedirect sends the browser on. The generated responses hold one cookie at
// most, and signing in both clears one and sets another.
type oauthRedirect struct {
	location string
	cookies  []string
}

func (r oauthRedirect) visit(w http.ResponseWriter) error {
	for _, cookie := range r.cookies {
		w.Header().Add("Set-Cookie", cookie)
	}
	w.Header().Set("Location", r.location)
	w.WriteHeader(http.StatusFound)
	return nil
}

// VisitStartGoogleOAuthResponse implements generated.StartGoogleOAuthResponseObject.
func (r oauthRedirect) VisitStartGoogleOAuthResponse(w http.ResponseWriter) error { return r.visit(w) }

// VisitCompleteGoogleOAuthResponse implements generated.CompleteGoogleOAuthResponseObject.
func (r oauthRedirect) VisitCompleteGoogleOAuthResponse(w http.ResponseWriter) error {
	return r.visit(w)
}

// StartGoogleOAuth implements generated.StrictServerInterface.
func (h *Handler) StartGoogleOAuth(ctx context.Context, _ generated.StartGoogleOAuthRequestObject) (generated.StartGoogleOAuthResponseObject, error) {
	start, err := h.service.StartGoogleOAuth(ctx)
	if err != nil {
		return oauthRedirect{location: h.oauthResult(ctx, err)}, nil
	}
	return oauthRedirect{
		location: start.URL,
		cookies:  []string{h.oauthStateCookie(start.State, int(oauthStateTTL.Seconds()))},
	}, nil
}

// CompleteGoogleOAuth implements generated.StrictServerInterface. It answers with
// a redirect whatever happened, for it is a page to the user, and never puts a
// token in the address.
func (h *Handler) CompleteGoogleOAuth(ctx context.Context, request generated.CompleteGoogleOAuthRequestObject) (generated.CompleteGoogleOAuthResponseObject, error) {
	params := request.Params
	session, err := h.service.CompleteGoogleOAuth(ctx, OAuthCallback{
		State: deref(params.State), Code: deref(params.Code), Error: deref(params.Error),
		BrowserState: deref(params.ElgoOauthState),
	}, clientInfo(ctx))
	response := oauthRedirect{
		location: h.oauthResult(ctx, err),
		cookies:  []string{h.oauthStateCookie("", -1)},
	}
	if err == nil {
		response.cookies = append(response.cookies, h.sessionCookie(session))
	}
	return response, nil
}

// oauthResult returns the address of the page that tells the user what became of
// signing in, and logs what an administrator may have to look into.
func (h *Handler) oauthResult(ctx context.Context, err error) string {
	return h.providerAuthResult(ctx, ProviderGoogle, err)
}

func (h *Handler) providerAuthResult(ctx context.Context, provider string, err error) string {
	query := url.Values{}
	switch {
	case err == nil:
		query.Set("status", "success")
	case errors.Is(err, errOAuthCancelled), errors.Is(err, errOIDCCancelled):
		query.Set("status", "cancelled")
	case errors.Is(err, errAccountPendingApproval):
		query.Set("status", "pending_approval")
	default:
		code, level := oauthErrorCode(err)
		h.service.logger.Log(ctx, level, "external sign-in failed",
			slog.String("provider", provider), slog.String("code", code), slog.Any("error", err))
		query.Set("status", "error")
		query.Set("code", code)
	}
	return h.service.frontendOrigin() + oauthResultPath + "?" + query.Encode()
}

// oauthErrorCode is the code the frontend explains to the user, and how much the
// failure matters to an administrator.
func oauthErrorCode(err error) (string, slog.Level) {
	var denied *apperr.DeniedError
	var invalid *apperr.ValidationError
	var unavailable *apperr.UnavailableError
	switch {
	case errors.As(err, &denied) && denied.Code != "":
		if errors.Is(err, errOAuthFailed) || errors.Is(err, errOIDCFailed) || errors.Is(err, errCASFailed) || errors.Is(err, errCASInvalid) {
			return denied.Code, slog.LevelWarn
		}
		return denied.Code, slog.LevelInfo
	case errors.As(err, &invalid) && invalid.Code != "":
		return invalid.Code, slog.LevelInfo
	case errors.As(err, &unavailable) && unavailable.Code != "":
		return unavailable.Code, slog.LevelWarn
	default:
		return "oauth_unavailable", slog.LevelError
	}
}

// oauthStateCookie ties an attempt to the browser that started it. Lax cookies
// come along when the identity provider sends the browser back.
func (h *Handler) oauthStateCookie(state string, maxAge int) string {
	return h.stateCookie(oauthStateCookieName, oauthStateCookiePath, state, maxAge)
}

func (h *Handler) stateCookie(name, path, state string, maxAge int) string {
	cookie := http.Cookie{ //nolint:gosec // G124: Secure is off only outside production, which is plain HTTP
		Name: name, Value: state, Path: path, MaxAge: maxAge,
		HttpOnly: true, Secure: h.secureCookie, SameSite: http.SameSiteLaxMode,
	}
	return cookie.String()
}
