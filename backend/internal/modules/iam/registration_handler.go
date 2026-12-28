package iam

import (
	"context"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// GetAuthConfig implements generated.StrictServerInterface.
func (h *Handler) GetAuthConfig(ctx context.Context, _ generated.GetAuthConfigRequestObject) (generated.GetAuthConfigResponseObject, error) {
	config, err := h.service.AuthConfig(ctx)
	if err != nil {
		return nil, err
	}
	return generated.GetAuthConfig200JSONResponse{
		RegistrationMode:    generated.RegistrationMode(config.RegistrationMode),
		SmtpConfigured:      config.SMTPConfigured,
		AllowedEmailDomains: append([]string{}, config.AllowedEmailDomains...),
		GoogleOauthEnabled:  config.GoogleConfigured,
		OidcEnabled:         config.OIDCConfigured,
		OidcDisplayName:     config.OIDCDisplayName,
		LdapEnabled:         config.LDAPConfigured,
		LdapDisplayName:     config.LDAPDisplayName,
		CasEnabled:          config.CASConfigured,
		CasDisplayName:      config.CASDisplayName,
	}, nil
}

// Register implements generated.StrictServerInterface.
func (h *Handler) Register(ctx context.Context, request generated.RegisterRequestObject) (generated.RegisterResponseObject, error) {
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	body := request.Body
	requiresApproval, err := h.service.Register(ctx, Registration{
		FirstName: body.FirstName, LastName: body.LastName, Username: body.Username,
		Email: body.Email, Password: body.Password,
	})
	if err != nil {
		return nil, err
	}
	return generated.Register201JSONResponse{
		Status: generated.VerificationRequired, RequiresApproval: requiresApproval,
	}, nil
}

// VerifyEmail implements generated.StrictServerInterface.
func (h *Handler) VerifyEmail(ctx context.Context, request generated.VerifyEmailRequestObject) (generated.VerifyEmailResponseObject, error) {
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	status, err := h.service.VerifyEmail(ctx, request.Body.Token)
	if err != nil {
		return nil, err
	}
	return generated.VerifyEmail200JSONResponse{Verified: true, ApprovalStatus: generated.ApprovalStatus(status)}, nil
}

// ResendVerification implements generated.StrictServerInterface.
func (h *Handler) ResendVerification(ctx context.Context, request generated.ResendVerificationRequestObject) (generated.ResendVerificationResponseObject, error) {
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	h.service.RequestVerification(ctx, request.Body.Email)
	return generated.ResendVerification200JSONResponse{
		Message: "if this address belongs to a registration that still has to be verified, a new link is on its way",
	}, nil
}

// ApproveUser implements generated.StrictServerInterface.
func (h *Handler) ApproveUser(ctx context.Context, request generated.ApproveUserRequestObject) (generated.ApproveUserResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	verifyEmail := request.Body != nil && isSet(request.Body.VerifyEmail)
	result, err := h.service.ApproveUser(ctx, actorID, request.Id, verifyEmail)
	if err != nil {
		return nil, err
	}
	return generated.ApproveUser200JSONResponse(approvalResponse(result)), nil
}

// RejectUser implements generated.StrictServerInterface.
func (h *Handler) RejectUser(ctx context.Context, request generated.RejectUserRequestObject) (generated.RejectUserResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	reason := ""
	if request.Body != nil {
		reason = deref(request.Body.Reason)
	}
	result, err := h.service.RejectUser(ctx, actorID, request.Id, reason)
	if err != nil {
		return nil, err
	}
	return generated.RejectUser200JSONResponse(approvalResponse(result)), nil
}

func approvalResponse(result ApprovalResult) generated.UserApprovalResponse {
	return generated.UserApprovalResponse{User: userResponse(result.User), EmailNotified: result.EmailNotified}
}

// GetSmtpSettings implements generated.StrictServerInterface.
func (h *Handler) GetSmtpSettings(ctx context.Context, _ generated.GetSmtpSettingsRequestObject) (generated.GetSmtpSettingsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	settings, err := h.service.GetSMTPSettings(ctx, actorID)
	if err != nil {
		return nil, err
	}
	return generated.GetSmtpSettings200JSONResponse(smtpSettingsResponse(settings)), nil
}

// UpdateSmtpSettings implements generated.StrictServerInterface.
func (h *Handler) UpdateSmtpSettings(ctx context.Context, request generated.UpdateSmtpSettingsRequestObject) (generated.UpdateSmtpSettingsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	body := request.Body
	settings, err := h.service.UpdateSMTPSettings(ctx, actorID, SMTPChanges{
		Enabled: body.Enabled, Host: body.Host, Port: body.Port, Encryption: string(body.Encryption),
		Username: body.Username, Password: deref(body.Password), ClearPassword: isSet(body.ClearPassword),
		FromName: body.FromName, FromAddress: body.FromAddress,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateSmtpSettings200JSONResponse(smtpSettingsResponse(settings)), nil
}

// smtpSettingsResponse says that there is a password, never what it is.
func smtpSettingsResponse(settings SMTPSettings) generated.SmtpSettings {
	return generated.SmtpSettings{
		Enabled: settings.Enabled, Host: settings.Host, Port: settings.Port,
		Encryption: generated.SmtpEncryption(settings.Encryption), Username: settings.Username,
		HasPassword: len(settings.PasswordSealed) > 0,
		FromName:    settings.FromName, FromAddress: settings.FromAddress,
		Configured: settings.Configured(), UpdatedAt: settings.UpdatedAt,
	}
}

// TestSmtpSettings implements generated.StrictServerInterface.
func (h *Handler) TestSmtpSettings(ctx context.Context, request generated.TestSmtpSettingsRequestObject) (generated.TestSmtpSettingsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	result, err := h.service.SendTestEmail(ctx, actorID, request.Body.ToEmail)
	if err != nil {
		return nil, err
	}
	response := generated.TestSmtpSettings200JSONResponse{
		Success: result.Success, ServerReply: optional(result.ServerReply),
	}
	if result.Reason != "" {
		reason := generated.SmtpFailure(result.Reason)
		response.Reason = &reason
	}
	return response, nil
}

// GetAuthSettings implements generated.StrictServerInterface.
func (h *Handler) GetAuthSettings(ctx context.Context, _ generated.GetAuthSettingsRequestObject) (generated.GetAuthSettingsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	settings, err := h.service.GetAuthSettings(ctx, actorID)
	if err != nil {
		return nil, err
	}
	return generated.GetAuthSettings200JSONResponse(authSettingsResponse(settings)), nil
}

// UpdateAuthSettings implements generated.StrictServerInterface.
func (h *Handler) UpdateAuthSettings(ctx context.Context, request generated.UpdateAuthSettingsRequestObject) (generated.UpdateAuthSettingsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	body := request.Body
	var ldapEncryption *string
	if body.LdapEncryption != nil {
		v := string(*body.LdapEncryption)
		ldapEncryption = &v
	}
	var casVersion *string
	if body.CasVersion != nil {
		v := string(*body.CasVersion)
		casVersion = &v
	}
	settings, err := h.service.UpdateAuthSettings(ctx, actorID, AuthSettingsChanges{
		RegistrationMode:        string(body.RegistrationMode),
		AllowedEmailDomains:     body.AllowedEmailDomains,
		GoogleOAuthEnabled:      body.GoogleOauthEnabled,
		GoogleClientID:          body.GoogleClientId,
		GoogleClientSecret:      deref(body.GoogleClientSecret),
		ClearGoogleClientSecret: isSet(body.ClearGoogleClientSecret),
		OIDCEnabled:             body.OidcEnabled,
		OIDCDisplayName:         body.OidcDisplayName,
		OIDCIssuerURL:           body.OidcIssuerUrl,
		OIDCClientID:            body.OidcClientId,
		OIDCClientSecret:        deref(body.OidcClientSecret),
		ClearOIDCClientSecret:   isSet(body.ClearOidcClientSecret),
		OIDCScopes:              body.OidcScopes,
		LDAPEnabled:             body.LdapEnabled,
		LDAPDisplayName:         body.LdapDisplayName,
		LDAPHost:                body.LdapHost,
		LDAPPort:                body.LdapPort,
		LDAPEncryption:          ldapEncryption,
		LDAPBindDN:              body.LdapBindDn,
		LDAPBindPassword:        deref(body.LdapBindPassword),
		ClearLDAPBindPassword:   isSet(body.ClearLdapBindPassword),
		LDAPBaseDN:              body.LdapBaseDn,
		LDAPUserFilter:          body.LdapUserFilter,
		LDAPAttrID:              body.LdapAttrId,
		LDAPAttrUsername:        body.LdapAttrUsername,
		LDAPAttrEmail:           body.LdapAttrEmail,
		LDAPAttrFirstName:       body.LdapAttrFirstName,
		LDAPAttrLastName:        body.LdapAttrLastName,
		LDAPTLSSkipVerify:       body.LdapTlsSkipVerify,
		CASEnabled:              body.CasEnabled,
		CASDisplayName:          body.CasDisplayName,
		CASBaseURL:              body.CasBaseUrl,
		CASVersion:              casVersion,
		CASAttrEmail:            body.CasAttrEmail,
		CASAttrFirstName:        body.CasAttrFirstName,
		CASAttrLastName:         body.CasAttrLastName,
		CASEmailDomainFallback:  body.CasEmailDomainFallback,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateAuthSettings200JSONResponse(authSettingsResponse(settings)), nil
}

// authSettingsResponse reports only presence booleans for stored secrets, never
// plaintext credentials.
func authSettingsResponse(settings AuthConfig) generated.AuthSettings {
	return generated.AuthSettings{
		RegistrationMode:       generated.RegistrationMode(settings.RegistrationMode),
		AllowedEmailDomains:    append([]string{}, settings.AllowedEmailDomains...),
		SmtpConfigured:         settings.SMTPConfigured,
		GoogleOauthEnabled:     settings.GoogleOAuthEnabled,
		GoogleClientId:         settings.GoogleClientID,
		HasGoogleClientSecret:  len(settings.GoogleSecretSealed) > 0,
		GoogleConfigured:       settings.GoogleConfigured,
		GoogleRedirectUri:      settings.GoogleRedirectURI,
		OidcEnabled:            settings.OIDCEnabled,
		OidcDisplayName:        settings.OIDCDisplayName,
		OidcIssuerUrl:          settings.OIDCIssuerURL,
		OidcClientId:           settings.OIDCClientID,
		HasOidcClientSecret:    len(settings.OIDCSecretSealed) > 0,
		OidcConfigured:         settings.OIDCConfigured,
		OidcScopes:             settings.OIDCScopes,
		OidcRedirectUri:        settings.OIDCRedirectURI,
		LdapEnabled:            settings.LDAPEnabled,
		LdapDisplayName:        settings.LDAPDisplayName,
		LdapHost:               settings.LDAPHost,
		LdapPort:               settings.LDAPPort,
		LdapEncryption:         generated.LdapEncryption(settings.LDAPEncryption),
		LdapBindDn:             settings.LDAPBindDN,
		HasLdapBindPassword:    len(settings.LDAPBindPasswordSealed) > 0,
		LdapConfigured:         settings.LDAPConfigured,
		LdapBaseDn:             settings.LDAPBaseDN,
		LdapUserFilter:         settings.LDAPUserFilter,
		LdapAttrId:             settings.LDAPAttrID,
		LdapAttrUsername:       settings.LDAPAttrUsername,
		LdapAttrEmail:          settings.LDAPAttrEmail,
		LdapAttrFirstName:      settings.LDAPAttrFirstName,
		LdapAttrLastName:       settings.LDAPAttrLastName,
		LdapTlsSkipVerify:      settings.LDAPTLSSkipVerify,
		CasEnabled:             settings.CASEnabled,
		CasDisplayName:         settings.CASDisplayName,
		CasBaseUrl:             settings.CASBaseURL,
		CasVersion:             generated.CasVersion(settings.CASVersion),
		CasAttrEmail:           settings.CASAttrEmail,
		CasAttrFirstName:       settings.CASAttrFirstName,
		CasAttrLastName:        settings.CASAttrLastName,
		CasEmailDomainFallback: settings.CASEmailDomainFallback,
		CasConfigured:          settings.CASConfigured,
		CasCallbackUri:         settings.CASCallbackURI,
		UpdatedAt:              settings.UpdatedAt,
	}
}
