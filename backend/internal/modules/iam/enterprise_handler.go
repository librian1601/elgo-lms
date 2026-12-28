package iam

import (
	"context"
	"net/http"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	oidcStateCookieName = "elgo_oidc_state"
	oidcStateCookiePath = "/api/v1/auth/oidc"
	casStateCookieName  = "elgo_cas_state"
	casStateCookiePath  = "/api/v1/auth/cas"
)

// VisitStartOidcAuthResponse implements generated.StartOidcAuthResponseObject.
func (r oauthRedirect) VisitStartOidcAuthResponse(w http.ResponseWriter) error { return r.visit(w) }

// VisitCompleteOidcAuthResponse implements generated.CompleteOidcAuthResponseObject.
func (r oauthRedirect) VisitCompleteOidcAuthResponse(w http.ResponseWriter) error { return r.visit(w) }

// VisitStartCasAuthResponse implements generated.StartCasAuthResponseObject.
func (r oauthRedirect) VisitStartCasAuthResponse(w http.ResponseWriter) error { return r.visit(w) }

// VisitCompleteCasAuthResponse implements generated.CompleteCasAuthResponseObject.
func (r oauthRedirect) VisitCompleteCasAuthResponse(w http.ResponseWriter) error { return r.visit(w) }

// StartOidcAuth implements generated.StrictServerInterface.
func (h *Handler) StartOidcAuth(ctx context.Context, _ generated.StartOidcAuthRequestObject) (generated.StartOidcAuthResponseObject, error) {
	start, err := h.service.StartOIDCAuth(ctx)
	if err != nil {
		return oauthRedirect{location: h.providerAuthResult(ctx, ProviderOIDC, err)}, nil
	}
	return oauthRedirect{
		location: start.URL,
		cookies:  []string{h.stateCookie(oidcStateCookieName, oidcStateCookiePath, start.State, int(oauthStateTTL.Seconds()))},
	}, nil
}

// CompleteOidcAuth implements generated.StrictServerInterface.
func (h *Handler) CompleteOidcAuth(ctx context.Context, request generated.CompleteOidcAuthRequestObject) (generated.CompleteOidcAuthResponseObject, error) {
	params := request.Params
	session, err := h.service.CompleteOIDCAuth(ctx, OAuthCallback{
		State:        deref(params.State),
		Code:         deref(params.Code),
		Error:        deref(params.Error),
		BrowserState: deref(params.ElgoOidcState),
	}, clientInfo(ctx))
	response := oauthRedirect{
		location: h.providerAuthResult(ctx, ProviderOIDC, err),
		cookies:  []string{h.stateCookie(oidcStateCookieName, oidcStateCookiePath, "", -1)},
	}
	if err == nil {
		response.cookies = append(response.cookies, h.sessionCookie(session))
	}
	return response, nil
}

// LoginWithLdap implements generated.StrictServerInterface.
func (h *Handler) LoginWithLdap(ctx context.Context, request generated.LoginWithLdapRequestObject) (generated.LoginWithLdapResponseObject, error) {
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	session, err := h.service.LoginWithLDAP(ctx, request.Body.Username, request.Body.Password, clientInfo(ctx))
	if err != nil {
		return nil, err
	}
	cookie := h.sessionCookie(session)
	return generated.LoginWithLdap200JSONResponse{
		Body:    sessionResponse(session),
		Headers: generated.LoginWithLdap200ResponseHeaders{SetCookie: &cookie},
	}, nil
}

// StartCasAuth implements generated.StrictServerInterface.
func (h *Handler) StartCasAuth(ctx context.Context, _ generated.StartCasAuthRequestObject) (generated.StartCasAuthResponseObject, error) {
	start, err := h.service.StartCASAuth(ctx)
	if err != nil {
		return oauthRedirect{location: h.providerAuthResult(ctx, ProviderCAS, err)}, nil
	}
	return oauthRedirect{
		location: start.URL,
		cookies:  []string{h.stateCookie(casStateCookieName, casStateCookiePath, start.State, int(oauthStateTTL.Seconds()))},
	}, nil
}

// CompleteCasAuth implements generated.StrictServerInterface.
func (h *Handler) CompleteCasAuth(ctx context.Context, request generated.CompleteCasAuthRequestObject) (generated.CompleteCasAuthResponseObject, error) {
	params := request.Params
	session, err := h.service.CompleteCASAuth(ctx, CASCallback{
		State:        deref(params.State),
		Ticket:       deref(params.Ticket),
		BrowserState: deref(params.ElgoCasState),
	}, clientInfo(ctx))
	response := oauthRedirect{
		location: h.providerAuthResult(ctx, ProviderCAS, err),
		cookies:  []string{h.stateCookie(casStateCookieName, casStateCookiePath, "", -1)},
	}
	if err == nil {
		response.cookies = append(response.cookies, h.sessionCookie(session))
	}
	return response, nil
}

// TestOidcSettings implements generated.StrictServerInterface.
func (h *Handler) TestOidcSettings(ctx context.Context, _ generated.TestOidcSettingsRequestObject) (generated.TestOidcSettingsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	result, err := h.service.TestOIDCSettings(ctx, actorID)
	if err != nil {
		return nil, err
	}
	return generated.TestOidcSettings200JSONResponse(providerTestResponse(result)), nil
}

// TestLdapSettings implements generated.StrictServerInterface.
func (h *Handler) TestLdapSettings(ctx context.Context, _ generated.TestLdapSettingsRequestObject) (generated.TestLdapSettingsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	result, err := h.service.TestLDAPSettings(ctx, actorID)
	if err != nil {
		return nil, err
	}
	return generated.TestLdapSettings200JSONResponse(providerTestResponse(result)), nil
}

func providerTestResponse(result AuthProviderTestResult) generated.AuthProviderTestResponse {
	return generated.AuthProviderTestResponse{
		Success: result.Success,
		Issuer:  optional(result.Issuer),
		Message: optional(result.Message),
		Detail:  optional(result.Detail),
	}
}
