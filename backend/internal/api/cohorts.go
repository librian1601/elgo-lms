package api

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/cohort"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
)

// CohortDirectory adapts *iam.Service to cohort.Directory without coupling
// cohort to iam types.
type CohortDirectory struct {
	users *iam.Service
}

var _ cohort.Directory = CohortDirectory{}

// NewCohortDirectory creates a CohortDirectory.
func NewCohortDirectory(users *iam.Service) CohortDirectory {
	return CohortDirectory{users: users}
}

// UsersByID implements cohort.Directory.
func (d CohortDirectory) UsersByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]cohort.UserInfo, error) {
	summaries, err := d.users.ListUserSummaries(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("api.CohortUsersByID: %w", err)
	}
	out := make(map[uuid.UUID]cohort.UserInfo, len(summaries))
	for _, u := range summaries {
		out[u.ID] = cohort.UserInfo{
			ID:        u.ID,
			Username:  u.Username,
			FullName:  u.FullName,
			Email:     u.Email,
			AvatarURL: u.AvatarURL,
			IsActive:  u.IsActive,
		}
	}
	return out, nil
}

// SearchInSet implements cohort.Directory.
func (d CohortDirectory) SearchInSet(ctx context.Context, ids []uuid.UUID, query string, limit, offset int) ([]cohort.UserInfo, int64, error) {
	summaries, total, err := d.users.SearchUserSummariesInSet(ctx, ids, query, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("api.CohortSearchInSet: %w", err)
	}
	out := make([]cohort.UserInfo, len(summaries))
	for i, u := range summaries {
		out[i] = cohort.UserInfo{
			ID:        u.ID,
			Username:  u.Username,
			FullName:  u.FullName,
			Email:     u.Email,
			AvatarURL: u.AvatarURL,
			IsActive:  u.IsActive,
		}
	}
	return out, total, nil
}

// SearchActiveCandidates implements cohort.Directory.
func (d CohortDirectory) SearchActiveCandidates(ctx context.Context, query string, excludeIDs []uuid.UUID, limit, offset int) ([]cohort.Candidate, int64, error) {
	summaries, total, err := d.users.SearchActiveUserSummaries(ctx, query, excludeIDs, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("api.CohortSearchActiveCandidates: %w", err)
	}
	out := make([]cohort.Candidate, len(summaries))
	for i, u := range summaries {
		out[i] = cohort.Candidate{
			ID:        u.ID,
			Username:  u.Username,
			FullName:  u.FullName,
			Email:     u.Email,
			AvatarURL: u.AvatarURL,
		}
	}
	return out, total, nil
}

// CohortCategories adapts *course.Service to cohort.Categories.
type CohortCategories struct {
	courses *course.Service
}

var _ cohort.Categories = CohortCategories{}

// NewCohortCategories creates a CohortCategories adapter.
func NewCohortCategories(courses *course.Service) CohortCategories {
	return CohortCategories{courses: courses}
}

// CategoryExists implements cohort.Categories.
func (c CohortCategories) CategoryExists(ctx context.Context, categoryID uuid.UUID) (bool, error) {
	return c.courses.CategoryExists(ctx, categoryID)
}

// ListCategorySubtrees implements cohort.Categories.
func (c CohortCategories) ListCategorySubtrees(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	return c.courses.ListCategorySubtrees(ctx, ids)
}

// CohortCourses adapts *course.Service to cohort.Courses.
type CohortCourses struct {
	courses *course.Service
}

var _ cohort.Courses = CohortCourses{}

// NewCohortCourses creates a CohortCourses adapter.
func NewCohortCourses(courses *course.Service) CohortCourses {
	return CohortCourses{courses: courses}
}

// CourseCategoryChain implements cohort.Courses.
func (c CohortCourses) CourseCategoryChain(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error) {
	return c.courses.CourseCategoryChain(ctx, courseID)
}

// SyncEnrolUsers implements cohort.Courses.
func (c CohortCourses) SyncEnrolUsers(ctx context.Context, courseID, syncID uuid.UUID, roleSlug string, actorID uuid.UUID, userIDs []uuid.UUID) error {
	return c.courses.SyncEnrolUsers(ctx, courseID, syncID, roleSlug, actorID, userIDs)
}

// SyncUnenrolUsers implements cohort.Courses.
func (c CohortCourses) SyncUnenrolUsers(ctx context.Context, courseID, syncID, actorID uuid.UUID, userIDs []uuid.UUID, reassignments map[uuid.UUID]cohort.Reassignment) error {
	var mapped map[uuid.UUID]course.CohortSyncReassignment
	if len(reassignments) > 0 {
		mapped = make(map[uuid.UUID]course.CohortSyncReassignment, len(reassignments))
		for uid, alt := range reassignments {
			mapped[uid] = course.CohortSyncReassignment{NewSyncID: alt.NewSyncID, RoleSlug: alt.RoleSlug}
		}
	}
	return c.courses.SyncUnenrolUsers(ctx, courseID, syncID, actorID, userIDs, mapped)
}

// IAMCohorts adapts *cohort.Service to iam.CohortResolver for CSV bulk import.
type IAMCohorts struct {
	cohorts *cohort.Service
}

var _ iam.CohortResolver = IAMCohorts{}

// NewIAMCohorts creates an IAMCohorts adapter.
func NewIAMCohorts(cohorts *cohort.Service) IAMCohorts {
	return IAMCohorts{cohorts: cohorts}
}

// ResolveByIDNumbers implements iam.CohortResolver.
func (c IAMCohorts) ResolveByIDNumbers(ctx context.Context, idNumbers []string) (map[string]iam.ResolvedCohort, error) {
	resolved, err := c.cohorts.ResolveByIDNumbers(ctx, idNumbers)
	if err != nil {
		return nil, fmt.Errorf("api.ResolveByIDNumbers: %w", err)
	}
	out := make(map[string]iam.ResolvedCohort, len(resolved))
	for k, v := range resolved {
		out[k] = iam.ResolvedCohort{
			ID:         v.ID,
			IDNumber:   v.IDNumber,
			Scope:      v.Scope,
			CategoryID: v.CategoryID,
		}
	}
	return out, nil
}

// CanManage implements iam.CohortResolver.
func (c IAMCohorts) CanManage(ctx context.Context, actorID uuid.UUID, target iam.ResolvedCohort) (bool, error) {
	return c.cohorts.CanManageScope(ctx, actorID, target.Scope, target.CategoryID)
}

// AddImportedMembers implements iam.CohortResolver.
func (c IAMCohorts) AddImportedMembers(ctx context.Context, actorID, cohortID uuid.UUID, userIDs []uuid.UUID) error {
	return c.cohorts.AddImportedMembers(ctx, actorID, cohortID, userIDs)
}
