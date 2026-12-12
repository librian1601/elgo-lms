package cohort

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// ListCourseCohortSyncs returns all cohort sync links attached to courseID.
func (s *Service) ListCourseCohortSyncs(ctx context.Context, actorID, courseID uuid.UUID) ([]CourseCohortSync, error) {
	if _, err := s.courses.CourseCategoryChain(ctx, courseID); err != nil {
		return nil, fmt.Errorf("cohort.ListCourseCohortSyncs: %w", err)
	}
	cid := courseID
	if err := s.require(ctx, actorID, rbac.ContextCourse, &cid, CapCourseEnrollManage); err != nil {
		return nil, fmt.Errorf("cohort.ListCourseCohortSyncs: %w", err)
	}
	syncs, err := s.store.ListCourseCohortSyncs(ctx, courseID)
	if err != nil {
		return nil, fmt.Errorf("cohort.ListCourseCohortSyncs: %w", err)
	}
	return syncs, nil
}

// CreateCourseCohortSync links cohortID to courseID with roleSlug (default
// student) and enrols all active cohort members post-commit.
func (s *Service) CreateCourseCohortSync(ctx context.Context, actorID, courseID, cohortID uuid.UUID, roleSlug string) (CourseCohortSync, error) {
	if roleSlug == "" {
		roleSlug = RoleStudent
	}
	if err := validateCourseRole(roleSlug); err != nil {
		return CourseCohortSync{}, err
	}

	chain, err := s.courses.CourseCategoryChain(ctx, courseID)
	if err != nil {
		return CourseCohortSync{}, fmt.Errorf("cohort.CreateCourseCohortSync: %w", err)
	}
	cid := courseID
	if err = s.require(ctx, actorID, rbac.ContextCourse, &cid, CapCourseEnrollManage); err != nil {
		return CourseCohortSync{}, fmt.Errorf("cohort.CreateCourseCohortSync: %w", err)
	}

	c, err := s.store.GetCohort(ctx, cohortID)
	if err != nil {
		return CourseCohortSync{}, fmt.Errorf("cohort.CreateCourseCohortSync: %w", err)
	}
	if err = s.requireCohortVisibleForCourse(ctx, actorID, courseID, c); err != nil {
		return CourseCohortSync{}, fmt.Errorf("cohort.CreateCourseCohortSync: %w", err)
	}
	if !cohortEligibleForCourse(c, chain) {
		return CourseCohortSync{}, apperr.Invalid("cohort_id", "cohort is not available in this course's category")
	}

	syncID, err := uuid.NewV7()
	if err != nil {
		return CourseCohortSync{}, fmt.Errorf("cohort.CreateCourseCohortSync: %w", err)
	}
	creator := actorID
	var created SyncLink
	var memberIDs []uuid.UUID
	err = s.store.InTx(ctx, func(q Querier) error {
		if _, lockErr := q.LockCohort(ctx, cohortID); lockErr != nil {
			return lockErr
		}
		var createErr error
		created, createErr = q.CreateCourseCohortSync(ctx, SyncLink{
			ID:        syncID,
			CourseID:  courseID,
			CohortID:  cohortID,
			RoleSlug:  roleSlug,
			CreatedBy: &creator,
		})
		if createErr != nil {
			return createErr
		}
		members, listErr := q.ListCohortMembers(ctx, cohortID)
		if listErr != nil {
			return listErr
		}
		memberIDs = memberRecordIDs(members)
		return nil
	})
	if err != nil {
		return CourseCohortSync{}, fmt.Errorf("cohort.CreateCourseCohortSync: %w", err)
	}

	if len(memberIDs) > 0 {
		if pubErr := s.publish(ctx, CohortSyncCreated{
			Sync:       created,
			ActorID:    actorID,
			MemberIDs:  memberIDs,
			OccurredAt: s.now().UTC(),
		}); pubErr != nil {
			return CourseCohortSync{}, fmt.Errorf("cohort.CreateCourseCohortSync: sync enrolment: %w", pubErr)
		}
	}

	return CourseCohortSync{
		SyncLink:         created,
		CohortName:       c.Name,
		CohortIDNumber:   c.IDNumber,
		CohortScope:      c.Scope,
		CohortCategoryID: c.CategoryID,
		CohortVisible:    c.Visible,
		MemberCount:      int64(len(memberIDs)),
	}, nil
}

// DeleteCourseCohortSync unlinks syncID from courseID and triggers post-commit
// cleanup of cohort_sync enrolments belonging to that sync.
func (s *Service) DeleteCourseCohortSync(ctx context.Context, actorID, courseID, syncID uuid.UUID) error {
	if _, err := s.courses.CourseCategoryChain(ctx, courseID); err != nil {
		return fmt.Errorf("cohort.DeleteCourseCohortSync: %w", err)
	}
	cid := courseID
	if err := s.require(ctx, actorID, rbac.ContextCourse, &cid, CapCourseEnrollManage); err != nil {
		return fmt.Errorf("cohort.DeleteCourseCohortSync: %w", err)
	}

	var existing CourseCohortSync
	var memberIDs []uuid.UUID
	err := s.store.InTx(ctx, func(q Querier) error {
		var getErr error
		existing, getErr = q.GetCourseCohortSync(ctx, courseID, syncID)
		if getErr != nil {
			return getErr
		}
		members, listErr := q.ListCohortMembers(ctx, existing.CohortID)
		if listErr != nil {
			return listErr
		}
		memberIDs = memberRecordIDs(members)
		return q.DeleteCourseCohortSync(ctx, courseID, syncID)
	})
	if err != nil {
		return fmt.Errorf("cohort.DeleteCourseCohortSync: %w", err)
	}

	if pubErr := s.publish(ctx, CohortSyncDeleted{
		Sync:       existing.SyncLink,
		ActorID:    actorID,
		MemberIDs:  memberIDs,
		OccurredAt: s.now().UTC(),
	}); pubErr != nil {
		return fmt.Errorf("cohort.DeleteCourseCohortSync: sync cleanup: %w", pubErr)
	}
	return nil
}

func (s *Service) requireCohortVisibleForCourse(ctx context.Context, actorID, courseID uuid.UUID, c Cohort) error {
	ctxType, ctxID := c.Context()
	if !c.Visible {
		return s.require(ctx, actorID, ctxType, ctxID, CapCohortManage)
	}
	allowed, err := s.can(ctx, actorID, ctxType, ctxID, CapCohortView, CapCohortManage)
	if err != nil {
		return err
	}
	if allowed {
		return nil
	}
	cid := courseID
	return s.require(ctx, actorID, rbac.ContextCourse, &cid, CapCohortView, CapCohortManage)
}

func cohortEligibleForCourse(c Cohort, courseCategoryChain []uuid.UUID) bool {
	if c.Scope == ScopeSystem {
		return true
	}
	if c.CategoryID == nil {
		return false
	}
	return slices.Contains(courseCategoryChain, *c.CategoryID)
}
