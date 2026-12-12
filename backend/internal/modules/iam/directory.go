package iam

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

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

// SearchActiveUserSummaries searches active (non-suspended, non-deleted) users
// outside excludeIDs, applying non-participant email privacy: unless the caller
// holds system user:read or is the matched user themselves, only emails with
// email_visibility='everyone' are matched and returned.
func (s *Service) SearchActiveUserSummaries(ctx context.Context, query string, excludeIDs []uuid.UUID,
	limit, offset int,
) ([]UserSummary, int64, error) {
	query = strings.TrimSpace(query)
	if !validText(query) || query == "" {
		return nil, 0, apperr.Invalid("q", "must not be empty")
	}
	if limit < 1 || limit > maxPageSize {
		return nil, 0, apperr.Invalid("limit", "must be between 1 and 100")
	}
	if offset < 0 || offset > math.MaxInt32 {
		return nil, 0, apperr.Invalid("offset", "is out of range")
	}
	viewer, signedIn := authctx.UserID(ctx)
	seeAll, err := s.mayReadUsers(ctx, viewer, signedIn)
	if err != nil {
		return nil, 0, fmt.Errorf("iam.SearchActiveUserSummaries: %w", err)
	}
	pattern := "%" + likeEscaper.Replace(query) + "%"
	records, total, err := s.store.SearchActiveUserSummaryRecords(
		ctx, pattern, excludeIDs, viewer, seeAll, int32(limit), int32(offset), // #nosec G115 -- ranges checked above
	)
	if err != nil {
		return nil, 0, fmt.Errorf("iam.SearchActiveUserSummaries: %w", err)
	}
	return maskNonParticipantSummaries(records, viewer, signedIn, seeAll), total, nil
}

// SearchUserSummariesInSet returns a paginated, optionally searched slice of
// non-deleted users within ids, applying non-participant email privacy.
func (s *Service) SearchUserSummariesInSet(ctx context.Context, ids []uuid.UUID, query string,
	limit, offset int,
) ([]UserSummary, int64, error) {
	if limit < 1 || limit > maxPageSize {
		return nil, 0, apperr.Invalid("limit", "must be between 1 and 100")
	}
	if offset < 0 || offset > math.MaxInt32 {
		return nil, 0, apperr.Invalid("offset", "is out of range")
	}
	pattern := ""
	if query = strings.TrimSpace(query); query != "" {
		if !validText(query) {
			return nil, 0, apperr.Invalid("q", "contains invalid characters")
		}
		pattern = "%" + likeEscaper.Replace(query) + "%"
	}
	if len(ids) == 0 {
		return []UserSummary{}, 0, nil
	}
	viewer, signedIn := authctx.UserID(ctx)
	seeAll, err := s.mayReadUsers(ctx, viewer, signedIn)
	if err != nil {
		return nil, 0, fmt.Errorf("iam.SearchUserSummariesInSet: %w", err)
	}
	records, total, err := s.store.SearchUserSummaryRecordsInSet(
		ctx, ids, pattern, viewer, seeAll, int32(limit), int32(offset), // #nosec G115 -- ranges checked above
	)
	if err != nil {
		return nil, 0, fmt.Errorf("iam.SearchUserSummariesInSet: %w", err)
	}
	return maskNonParticipantSummaries(records, viewer, signedIn, seeAll), total, nil
}

func maskNonParticipantSummaries(records []SummaryRecord, viewer uuid.UUID, signedIn, seeAll bool) []UserSummary {
	summaries := make([]UserSummary, len(records))
	for i, record := range records {
		summary := record.UserSummary
		if !seeAll && record.EmailVisibility != EmailVisibleToEveryone && (!signedIn || summary.ID != viewer) {
			summary.Email = ""
		}
		summaries[i] = summary
	}
	return summaries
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
