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
	settings, err := h.service.UpdateAuthSettings(ctx, actorID, AuthSettingsChanges{
		RegistrationMode: string(body.RegistrationMode), AllowedEmailDomains: body.AllowedEmailDomains,
		GoogleOAuthEnabled: body.GoogleOauthEnabled, GoogleClientID: body.GoogleClientId,
		GoogleClientSecret:      deref(body.GoogleClientSecret),
		ClearGoogleClientSecret: isSet(body.ClearGoogleClientSecret),
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateAuthSettings200JSONResponse(authSettingsResponse(settings)), nil
}

// authSettingsResponse says that there is a client secret, never what it is.
func authSettingsResponse(settings AuthConfig) generated.AuthSettings {
	return generated.AuthSettings{
		RegistrationMode:    generated.RegistrationMode(settings.RegistrationMode),
		AllowedEmailDomains: append([]string{}, settings.AllowedEmailDomains...),
		SmtpConfigured:      settings.SMTPConfigured,
		GoogleOauthEnabled:  settings.GoogleOAuthEnabled, GoogleClientId: settings.GoogleClientID,
		HasGoogleClientSecret: len(settings.GoogleSecretSealed) > 0,
		GoogleConfigured:      settings.GoogleConfigured, GoogleRedirectUri: settings.GoogleRedirectURI,
		UpdatedAt: settings.UpdatedAt,
	}
}
