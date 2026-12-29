package iam

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/mailer"
)

// NotificationRecipient is the minimal active-account projection handed to
// modules/notification so it never reads the users table directly.
type NotificationRecipient struct {
	ID       uuid.UUID
	Email    string
	FullName string
	Active   bool
}

// IsUserActive reports whether userID refers to an active, non-deleted,
// non-suspended, approved account. Used by modules/calendar for .ics feeds.
func (s *Service) IsUserActive(ctx context.Context, userID uuid.UUID) (bool, error) {
	user, err := s.store.GetUser(ctx, userID)
	if errors.Is(err, apperr.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("iam.IsUserActive: %w", err)
	}
	return user.IsActive() && user.ApprovalStatus == ApprovalApproved, nil
}

// GetNotificationRecipient resolves a user's delivery address and active flag.
func (s *Service) GetNotificationRecipient(ctx context.Context, userID uuid.UUID) (NotificationRecipient, error) {
	user, err := s.store.GetUser(ctx, userID)
	if err != nil {
		return NotificationRecipient{}, fmt.Errorf("iam.GetNotificationRecipient: %w", err)
	}
	return NotificationRecipient{
		ID:       user.ID,
		Email:    user.Email,
		FullName: user.FullName,
		Active:   user.IsActive() && user.ApprovalStatus == ApprovalApproved,
	}, nil
}

// IsSMTPConfigured reports whether outbound SMTP delivery is currently enabled
// and addressed.
func (s *Service) IsSMTPConfigured(ctx context.Context) (bool, error) {
	settings, err := s.store.GetSMTPSettings(ctx)
	if err != nil {
		return false, fmt.Errorf("iam.IsSMTPConfigured: %w", err)
	}
	return settings.Configured(), nil
}

// SendNotificationEmail delivers a notification email when SMTP is enabled.
// Returns (false, nil) as a graceful no-op when SMTP is disabled.
func (s *Service) SendNotificationEmail(ctx context.Context, to, name, title, body, linkURL string) (bool, error) {
	settings, err := s.store.GetSMTPSettings(ctx)
	if err != nil {
		return false, fmt.Errorf("iam.SendNotificationEmail: %w", err)
	}
	if !settings.Configured() {
		return false, nil
	}
	fullURL := ""
	if linkURL != "" && s.mail.FrontendOrigin != "" {
		fullURL = s.mail.FrontendOrigin + linkURL
	}
	err = s.send(ctx, settings, func(site mailer.Site) (mailer.Message, error) {
		return mailer.NotificationEmail(site, to, name, title, body, fullURL)
	})
	if errors.Is(err, mailer.ErrSMTPDisabled) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("iam.SendNotificationEmail: %w", err)
	}
	return true, nil
}

// ListActiveUserIDsForNotifications returns a page of active user IDs for
// site-wide announcement fanout without cross-module SQL joins.
func (r *Repository) ListActiveUserIDsForNotifications(ctx context.Context, limit, offset int32) ([]uuid.UUID, error) {
	ids, err := r.q.ListActiveUserIDsForNotifications(ctx, sqlcdb.ListActiveUserIDsForNotificationsParams{
		PageLimit:  limit,
		PageOffset: offset,
	})
	if err != nil {
		return nil, fmt.Errorf("iam.ListActiveUserIDsForNotifications: %w", err)
	}
	return ids, nil
}
