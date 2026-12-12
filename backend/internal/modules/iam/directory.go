package iam

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

// ListUserSummaries returns the accounts that exist and are not deleted, as
// the caller of ctx may see them. Other modules list course participants with
// it, so the caller shares a course with them: an email shown to course
// participants or to everyone is kept. One its user hides is left out, unless
// the caller is that user or holds user:read, and so sees it in the user
// administration anyway. Without a caller, hidden emails are left out.
func (s *Service) ListUserSummaries(ctx context.Context, ids []uuid.UUID) ([]UserSummary, error) {
	records, err := s.store.ListUserSummaryRecords(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("iam.ListUserSummaries: %w", err)
	}
	viewer, signedIn := authctx.UserID(ctx)
	// Asked at most once, and only when an email is hidden.
	var mayRead *bool

	summaries := make([]UserSummary, len(records))
	for i, record := range records {
		summary := record.UserSummary
		if record.EmailVisibility == EmailHidden && (!signedIn || summary.ID != viewer) {
			if mayRead == nil {
				allowed, checkErr := s.mayReadUsers(ctx, viewer, signedIn)
				if checkErr != nil {
					return nil, fmt.Errorf("iam.ListUserSummaries: %w", checkErr)
				}
				mayRead = &allowed
			}
			if !*mayRead {
				summary.Email = ""
			}
		}
		summaries[i] = summary
	}
	return summaries, nil
}

// mayReadUsers reports whether the caller may read the user directory.
func (s *Service) mayReadUsers(ctx context.Context, viewer uuid.UUID, signedIn bool) (bool, error) {
	if !signedIn {
		return false, nil
	}
	err := s.require(ctx, viewer, CapUserRead)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, apperr.ErrForbidden):
		return false, nil
	default:
		return false, err
	}
}
