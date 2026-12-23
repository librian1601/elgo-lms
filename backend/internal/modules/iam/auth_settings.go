package iam

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"unicode"

	"github.com/google/uuid"
)

// googleSecretPurpose binds the sealed client secret to the column it is kept in.
const googleSecretPurpose = "auth_settings.google_client_secret" // #nosec G101 -- a label, not a secret

// GetAuthSettings returns who may register and how users sign in with Google.
// Requires system:manage.
func (s *Service) GetAuthSettings(ctx context.Context, actorID uuid.UUID) (AuthConfig, error) {
	if err := s.require(ctx, actorID, CapSystemManage); err != nil {
		return AuthConfig{}, fmt.Errorf("iam.GetAuthSettings: %w", err)
	}
	return s.AuthConfig(ctx)
}

// UpdateAuthSettings changes who may register and how users sign in with
// Google. The stored client secret is kept unless changes brings another or
// clears it. Requires system:manage.
func (s *Service) UpdateAuthSettings(ctx context.Context, actorID uuid.UUID, changes AuthSettingsChanges) (AuthConfig, error) {
	if err := s.require(ctx, actorID, CapSystemManage); err != nil {
		return AuthConfig{}, fmt.Errorf("iam.UpdateAuthSettings: %w", err)
	}
	changes, f := changes.normalize()
	if err := f.err(); err != nil {
		return AuthConfig{}, fmt.Errorf("iam.UpdateAuthSettings: %w", err)
	}
	var sealed []byte
	if changes.GoogleClientSecret != "" {
		if s.mail.Box == nil {
			return AuthConfig{}, errors.New("iam.UpdateAuthSettings: no key to encrypt the client secret")
		}
		var err error
		if sealed, err = s.mail.Box.Seal([]byte(changes.GoogleClientSecret), googleSecretPurpose); err != nil {
			return AuthConfig{}, fmt.Errorf("iam.UpdateAuthSettings: %w", err)
		}
	}

	var saved AuthSettings
	err := s.store.InTx(ctx, func(q Querier) error {
		next, txErr := q.LockAuthSettings(ctx)
		if txErr != nil {
			return txErr
		}
		next.RegistrationMode, next.AllowedEmailDomains = changes.RegistrationMode, changes.AllowedEmailDomains
		if changes.GoogleOAuthEnabled != nil {
			next.GoogleOAuthEnabled = *changes.GoogleOAuthEnabled
		}
		if changes.GoogleClientID != nil {
			next.GoogleClientID = *changes.GoogleClientID
		}
		if sealed != nil || changes.ClearGoogleClientSecret {
			next.GoogleSecretSealed = sealed
		}
		if txErr = next.validateGoogle(); txErr != nil {
			return txErr
		}
		saved, txErr = q.UpdateAuthSettings(ctx, next)
		return txErr
	})
	if err != nil {
		return AuthConfig{}, fmt.Errorf("iam.UpdateAuthSettings: %w", err)
	}
	s.logger.InfoContext(ctx, "registration and sign-in settings changed", slog.String("actor_id", actorID.String()),
		slog.String("registration_mode", saved.RegistrationMode),
		slog.Bool("google_oauth_enabled", saved.GoogleOAuthEnabled))
	return s.authConfigOf(ctx, saved)
}

// normalize checks what can be checked without the stored settings.
func (c AuthSettingsChanges) normalize() (AuthSettingsChanges, fieldErrors) {
	f := fieldErrors{}
	switch c.RegistrationMode {
	case RegistrationClosed, RegistrationOpen, RegistrationApproval:
	default:
		f.add("registration_mode", "must be closed, open or approval")
	}
	c.AllowedEmailDomains = f.emailDomains("allowed_email_domains", c.AllowedEmailDomains)
	if c.GoogleClientID != nil {
		id := f.credential("google_client_id", *c.GoogleClientID)
		c.GoogleClientID = &id
	}
	c.GoogleClientSecret = f.credential("google_client_secret", c.GoogleClientSecret)
	if c.GoogleClientSecret != "" && c.ClearGoogleClientSecret {
		f.add("google_client_secret", "cannot be set and cleared at once")
	}
	return c, f
}

// credential trims a value copied from the console of a provider, which never
// has spaces inside.
func (f fieldErrors) credential(field, value string) string {
	value = f.line(field, value, maxShortTextLen)
	if strings.ContainsFunc(value, unicode.IsSpace) {
		f.add(field, "contains invalid characters")
	}
	return value
}

// validateGoogle refuses to turn on what cannot work.
func (a AuthSettings) validateGoogle() error {
	f := fieldErrors{}
	if a.GoogleOAuthEnabled && a.GoogleClientID == "" {
		f.add("google_client_id", "is required")
	}
	if a.GoogleOAuthEnabled && len(a.GoogleSecretSealed) == 0 {
		f.add("google_client_secret", "is required")
	}
	return f.err()
}
