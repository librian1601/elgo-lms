package iam

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/mailer"
)

const (
	passwordResetTTL = time.Hour
	// maxResetTokenLen is well above the 43 characters of a base64url 32-byte token.
	maxResetTokenLen = 200
)

var errInvalidResetToken = apperr.InvalidCode("invalid_or_expired_token",
	"the password reset link is not valid or has expired", nil)

// canResetPassword reports whether user may use local password reset.
// Only active, verified, approved accounts with local password authentication
// (manual or email) are eligible.
func canResetPassword(user User) bool {
	return !user.Suspended &&
		user.ApprovalStatus == ApprovalApproved &&
		user.EmailVerified() &&
		(user.AuthMethod == AuthManual || user.AuthMethod == AuthEmail)
}

// RequestPasswordReset validates the email syntax, checks that SMTP is enabled,
// and dispatches the reset lookup asynchronously on the event bus so that
// neither response status/body nor response timing reveals whether an account
// exists for rawEmail.
func (s *Service) RequestPasswordReset(ctx context.Context, rawEmail string) error {
	email, err := normalizeEmail(rawEmail)
	if err != nil {
		return fmt.Errorf("iam.RequestPasswordReset: %w", err)
	}
	smtp, err := s.store.GetSMTPSettings(ctx)
	if err != nil {
		return fmt.Errorf("iam.RequestPasswordReset: %w", err)
	}
	if !smtp.Configured() {
		return fmt.Errorf("iam.RequestPasswordReset: %w", errSMTPNotConfigured)
	}
	s.publish(ctx, PasswordResetRequested{Email: email})
	return nil
}

// SendRequestedPasswordReset handles PasswordResetRequested. For eligible
// local-password accounts it cancels earlier unused reset tokens, stores a new
// SHA-256 hashed 32-byte token valid for 1 hour, and sends the reset link via
// SMTP. Ineligible or unknown addresses are silently ignored.
func (s *Service) SendRequestedPasswordReset(ctx context.Context, event eventbus.Event) error {
	requested, ok := event.(PasswordResetRequested)
	if !ok {
		return fmt.Errorf("iam.SendRequestedPasswordReset: unexpected event %T", event)
	}
	smtp, err := s.store.GetSMTPSettings(ctx)
	if err != nil {
		return fmt.Errorf("iam.SendRequestedPasswordReset: %w", err)
	}
	if !smtp.Configured() {
		return nil
	}
	user, err := s.store.GetUserByLogin(ctx, requested.Email)
	if errors.Is(err, apperr.ErrNotFound) || (err == nil && !canResetPassword(user)) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("iam.SendRequestedPasswordReset: %w", err)
	}

	var token string
	err = s.store.InTx(ctx, func(q Querier) error {
		var txErr error
		if user, txErr = q.LockUser(ctx, user.ID); txErr != nil {
			return txErr
		}
		if !canResetPassword(user) || !strings.EqualFold(user.Email, requested.Email) {
			return apperr.ErrNotFound
		}
		token, txErr = s.newPasswordResetToken(ctx, q, user.ID)
		return txErr
	})
	if errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("iam.SendRequestedPasswordReset: %w", err)
	}
	if err = s.sendPasswordReset(ctx, smtp, user, token); err != nil {
		return fmt.Errorf("iam.SendRequestedPasswordReset: user %s: %w", user.ID, err)
	}
	return nil
}

func (s *Service) newPasswordResetToken(ctx context.Context, q Querier, userID uuid.UUID) (string, error) {
	if err := q.CancelPasswordResetTokens(ctx, userID); err != nil {
		return "", err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return "", err
	}
	raw, hash, err := newRefreshToken()
	if err != nil {
		return "", err
	}
	return raw, q.CreatePasswordResetToken(ctx, PasswordResetToken{
		ID:        id,
		UserID:    userID,
		TokenHash: hash,
		ExpiresAt: s.now().UTC().Add(passwordResetTTL),
	})
}

func (s *Service) sendPasswordReset(ctx context.Context, smtp SMTPSettings, user User, token string) error {
	link := s.mail.FrontendOrigin + "/reset-password?token=" + url.QueryEscape(token)
	return s.send(ctx, smtp, func(site mailer.Site) (mailer.Message, error) {
		return mailer.PasswordResetEmail(site, user.Email, user.FullName, link, passwordResetTTL)
	})
}

// ResetPassword atomically consumes a single-use reset token, updates the
// user's password hash, clears force_password_change, and revokes every active
// refresh token belonging to that user.
func (s *Service) ResetPassword(ctx context.Context, token, newPassword string) error {
	f := fieldErrors{}
	f.password("new_password", newPassword)
	if err := f.err(); err != nil {
		return fmt.Errorf("iam.ResetPassword: %w", err)
	}

	token = strings.TrimSpace(token)
	if !validText(token) || len(token) > maxResetTokenLen {
		return fmt.Errorf("iam.ResetPassword: %w", errInvalidResetToken)
	}

	hash, err := s.hash(ctx, newPassword)
	if err != nil {
		return fmt.Errorf("iam.ResetPassword: %w", err)
	}

	now := s.now().UTC()
	var resetUserID uuid.UUID
	err = s.store.InTx(ctx, func(q Querier) error {
		userID, txErr := q.UsePasswordResetToken(ctx, hashRefreshToken(token), now)
		if txErr != nil {
			return txErr
		}
		user, txErr := q.LockUser(ctx, userID)
		if txErr != nil {
			return txErr
		}
		if !canResetPassword(user) {
			return apperr.ErrNotFound
		}
		user.PasswordHash = hash
		user.ForcePasswordChange = false
		if _, txErr = q.UpdateUser(ctx, user); txErr != nil {
			return txErr
		}
		if txErr = q.CancelPasswordResetTokens(ctx, userID); txErr != nil {
			return txErr
		}
		if txErr = q.RevokeUserTokens(ctx, userID); txErr != nil {
			return txErr
		}
		resetUserID = userID
		return nil
	})
	if errors.Is(err, apperr.ErrNotFound) {
		return fmt.Errorf("iam.ResetPassword: %w", errInvalidResetToken)
	}
	if err != nil {
		return fmt.Errorf("iam.ResetPassword: %w", err)
	}

	s.invalidate(ctx, resetUserID)
	s.publish(ctx, PasswordResetCompleted{UserID: resetUserID, OccurredAt: now})
	return nil
}

// ForgotPassword implements generated.StrictServerInterface.
func (h *Handler) ForgotPassword(ctx context.Context, request generated.ForgotPasswordRequestObject) (generated.ForgotPasswordResponseObject, error) {
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	if err := h.service.RequestPasswordReset(ctx, request.Body.Email); err != nil {
		return nil, err
	}
	return generated.ForgotPassword200JSONResponse{
		Message: "if an eligible account exists for this email address, a password reset link is on its way",
	}, nil
}

// ResetPassword implements generated.StrictServerInterface.
func (h *Handler) ResetPassword(ctx context.Context, request generated.ResetPasswordRequestObject) (generated.ResetPasswordResponseObject, error) {
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	if err := h.service.ResetPassword(ctx, request.Body.Token, request.Body.NewPassword); err != nil {
		return nil, err
	}
	return generated.ResetPassword200JSONResponse{Reset: true}, nil
}
