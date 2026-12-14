package cohort

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// Querier is the persistence the cohort service needs.
type Querier interface {
	GetCohort(ctx context.Context, id uuid.UUID) (Cohort, error)
	LockCohort(ctx context.Context, id uuid.UUID) (Cohort, error)
	ListCohortsByIDNumbers(ctx context.Context, idNumbersLower []string) ([]ResolvedCohort, error)
	ListCohorts(ctx context.Context, query ListQuery) ([]Cohort, int64, error)
	CreateCohort(ctx context.Context, cohort Cohort) (Cohort, error)
	UpdateCohort(ctx context.Context, cohort Cohort) (Cohort, error)
	SoftDeleteCohort(ctx context.Context, id uuid.UUID) error

	ListCohortMembers(ctx context.Context, cohortID uuid.UUID) ([]MemberRecord, error)
	AddCohortMembers(ctx context.Context, cohortID uuid.UUID, userIDs []uuid.UUID, addedBy *uuid.UUID) ([]uuid.UUID, error)
	RemoveCohortMembers(ctx context.Context, cohortID uuid.UUID, userIDs []uuid.UUID) ([]uuid.UUID, error)

	ListCourseCohortSyncs(ctx context.Context, courseID uuid.UUID) ([]CourseCohortSync, error)
	GetCourseCohortSync(ctx context.Context, courseID, syncID uuid.UUID) (CourseCohortSync, error)
	ListSyncsByCohort(ctx context.Context, cohortID uuid.UUID) ([]SyncLink, error)
	CreateCourseCohortSync(ctx context.Context, link SyncLink) (SyncLink, error)
	DeleteCourseCohortSync(ctx context.Context, courseID, syncID uuid.UUID) error
	DeleteSyncsByCohort(ctx context.Context, cohortID uuid.UUID) ([]SyncLink, error)
	ListAlternativeCourseSyncs(ctx context.Context, courseID, excludeSyncID uuid.UUID, userIDs []uuid.UUID) ([]AlternativeSync, error)
}

// Store is a Querier that can also run transactions.
type Store interface {
	Querier
	InTx(ctx context.Context, fn func(Querier) error) error
}

// Authorizer is satisfied by *rbac.Checker.
type Authorizer interface {
	Can(ctx context.Context, userID uuid.UUID, capability string, contextType rbac.ContextType, contextID *uuid.UUID) (bool, error)
	Scopes(ctx context.Context, userID uuid.UUID, capability string) ([]rbac.ContextRef, error)
}

// Directory looks up users through modules/iam without touching users tables.
type Directory interface {
	UsersByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]UserInfo, error)
	SearchInSet(ctx context.Context, ids []uuid.UUID, query string, limit, offset int) ([]UserInfo, int64, error)
	SearchActiveCandidates(ctx context.Context, query string, excludeIDs []uuid.UUID, limit, offset int) ([]Candidate, int64, error)
}

// Categories inspects course categories through modules/course.
type Categories interface {
	CategoryExists(ctx context.Context, categoryID uuid.UUID) (bool, error)
	ListCategorySubtrees(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error)
}

// Courses inspects courses and reconciles cohort_sync enrolments through modules/course.
type Courses interface {
	CourseCategoryChain(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error)
	SyncEnrolUsers(ctx context.Context, courseID, syncID uuid.UUID, roleSlug string, actorID uuid.UUID, userIDs []uuid.UUID) error
	SyncUnenrolUsers(ctx context.Context, courseID, syncID, actorID uuid.UUID, userIDs []uuid.UUID, reassignments map[uuid.UUID]Reassignment) error
}

// Publisher dispatches post-commit domain events; *eventbus.Bus implements it.
type Publisher interface {
	Publish(ctx context.Context, event eventbus.Event) error
}

// Service implements cohort CRUD, membership management, and course cohort sync.
type Service struct {
	store          Store
	authorizer     Authorizer
	directory      Directory
	categories     Categories
	courses        Courses
	publisher      Publisher
	syncEnqueuer   SyncEnqueuer
	asyncThreshold int
	logger         *slog.Logger
	now            func() time.Time
}

// NewService creates a Service.
func NewService(
	store Store,
	authorizer Authorizer,
	directory Directory,
	categories Categories,
	courses Courses,
	publisher Publisher,
	logger *slog.Logger,
) *Service {
	return &Service{
		store:      store,
		authorizer: authorizer,
		directory:  directory,
		categories: categories,
		courses:    courses,
		publisher:  publisher,
		logger:     logger,
		now:        time.Now,
	}
}

func (s *Service) can(ctx context.Context, userID uuid.UUID, contextType rbac.ContextType, contextID *uuid.UUID, capabilities ...string) (bool, error) {
	for _, capability := range capabilities {
		allowed, err := s.authorizer.Can(ctx, userID, capability, contextType, contextID)
		if err != nil {
			return false, err
		}
		if allowed {
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) require(ctx context.Context, userID uuid.UUID, contextType rbac.ContextType, contextID *uuid.UUID, capabilities ...string) error {
	allowed, err := s.can(ctx, userID, contextType, contextID, capabilities...)
	if err != nil {
		return err
	}
	if !allowed {
		return fmt.Errorf("cohort: missing %v: %w", capabilities, apperr.ErrForbidden)
	}
	return nil
}

func (s *Service) requireViewCohort(ctx context.Context, actorID uuid.UUID, c Cohort) error {
	ctxType, ctxID := c.Context()
	if !c.Visible {
		return s.require(ctx, actorID, ctxType, ctxID, CapCohortManage)
	}
	return s.require(ctx, actorID, ctxType, ctxID, CapCohortView, CapCohortManage)
}

func (s *Service) requireManageCohort(ctx context.Context, actorID uuid.UUID, c Cohort) error {
	ctxType, ctxID := c.Context()
	return s.require(ctx, actorID, ctxType, ctxID, CapCohortManage)
}

func (s *Service) publish(ctx context.Context, event eventbus.Event) error {
	if s.publisher == nil {
		return nil
	}
	if err := s.publisher.Publish(ctx, event); err != nil {
		s.logger.ErrorContext(ctx, "publish cohort event",
			slog.String("event", event.EventName()), slog.Any("error", err))
		return err
	}
	return nil
}

// ListCohorts returns cohorts visible to actorID matching filter.
func (s *Service) ListCohorts(ctx context.Context, actorID uuid.UUID, filter ListFilter) ([]Cohort, int64, error) {
	if filter.Scope != "" && filter.Scope != ScopeSystem && filter.Scope != ScopeCategory {
		return nil, 0, apperr.Invalid("scope", "must be system or category")
	}
	search, err := normalizeSearch("q", filter.Search, 0, maxSearchLen)
	if err != nil {
		return nil, 0, err
	}
	page, err := newPage(filter.Limit, filter.Offset)
	if err != nil {
		return nil, 0, err
	}

	query := ListQuery{
		Scope:         filter.Scope,
		CategoryID:    filter.CategoryID,
		SearchPattern: likePattern(search),
		Page:          page,
	}

	if filter.CourseID != nil {
		chain, chainErr := s.courses.CourseCategoryChain(ctx, *filter.CourseID)
		if chainErr != nil {
			return nil, 0, fmt.Errorf("cohort.ListCohorts: %w", chainErr)
		}
		cid := *filter.CourseID
		if err = s.require(ctx, actorID, rbac.ContextCourse, &cid, CapCourseEnrollManage); err != nil {
			return nil, 0, fmt.Errorf("cohort.ListCohorts: %w", err)
		}
		if err = s.require(ctx, actorID, rbac.ContextCourse, &cid, CapCohortView, CapCohortManage); err != nil {
			return nil, 0, fmt.Errorf("cohort.ListCohorts: %w", err)
		}
		query.SeeSystemVisible = true
		query.VisibleCategoryIDs = chain
		if filter.IncludeHidden {
			sysManage, catManage, scopeErr := s.capabilityCategories(ctx, actorID, CapCohortManage)
			if scopeErr != nil {
				return nil, 0, fmt.Errorf("cohort.ListCohorts: %w", scopeErr)
			}
			query.SeeSystemHidden = sysManage
			if sysManage {
				query.HiddenCategoryIDs = chain
			} else if len(catManage) > 0 {
				query.HiddenCategoryIDs = intersectUUIDs(chain, catManage)
			}
		}
	} else {
		sysView, catView, scopeErr := s.capabilityCategories(ctx, actorID, CapCohortView)
		if scopeErr != nil {
			return nil, 0, fmt.Errorf("cohort.ListCohorts: %w", scopeErr)
		}
		sysManage, catManage, scopeErr := s.capabilityCategories(ctx, actorID, CapCohortManage)
		if scopeErr != nil {
			return nil, 0, fmt.Errorf("cohort.ListCohorts: %w", scopeErr)
		}
		if !sysView && !sysManage && len(catView) == 0 && len(catManage) == 0 {
			return nil, 0, fmt.Errorf("cohort.ListCohorts: %w", apperr.ErrForbidden)
		}
		if sysView || sysManage {
			query.SeeAllVisible = true
		} else {
			query.VisibleCategoryIDs = unionUUIDs(catView, catManage)
		}
		if filter.IncludeHidden {
			if sysManage {
				query.SeeAllHidden = true
			} else {
				query.HiddenCategoryIDs = catManage
			}
		}
	}

	cohorts, total, err := s.store.ListCohorts(ctx, query)
	if err != nil {
		return nil, 0, fmt.Errorf("cohort.ListCohorts: %w", err)
	}
	return cohorts, total, nil
}

func (s *Service) capabilityCategories(ctx context.Context, actorID uuid.UUID, capability string) (bool, []uuid.UUID, error) {
	scopes, err := s.authorizer.Scopes(ctx, actorID, capability)
	if err != nil {
		return false, nil, err
	}
	var catRoots []uuid.UUID
	for _, ref := range scopes {
		switch ref.Type {
		case rbac.ContextSystem:
			return true, nil, nil
		case rbac.ContextCategory:
			catRoots = append(catRoots, ref.ID)
		}
	}
	if len(catRoots) == 0 {
		return false, nil, nil
	}
	expanded, err := s.categories.ListCategorySubtrees(ctx, catRoots)
	if err != nil {
		return false, nil, err
	}
	return false, expanded, nil
}

// GetCohort loads one cohort if actorID may view it.
func (s *Service) GetCohort(ctx context.Context, actorID, cohortID uuid.UUID) (Cohort, error) {
	c, err := s.store.GetCohort(ctx, cohortID)
	if err != nil {
		return Cohort{}, fmt.Errorf("cohort.GetCohort: %w", err)
	}
	if err := s.requireViewCohort(ctx, actorID, c); err != nil {
		return Cohort{}, fmt.Errorf("cohort.GetCohort: %w", err)
	}
	return c, nil
}

// CreateCohort validates and creates a new system or category cohort.
func (s *Service) CreateCohort(ctx context.Context, actorID uuid.UUID, input NewCohort) (Cohort, error) {
	name, err := normalizeLine("name", input.Name, 1, maxNameLen)
	if err != nil {
		return Cohort{}, err
	}
	idNumber, err := normalizeIDNumber(input.IDNumber)
	if err != nil {
		return Cohort{}, err
	}
	description, err := normalizeDescription(input.Description)
	if err != nil {
		return Cohort{}, err
	}
	if err = validateScopeAndCategory(input.Scope, input.CategoryID); err != nil {
		return Cohort{}, err
	}

	var categoryID *uuid.UUID
	ctxType := rbac.ContextSystem
	if input.Scope == ScopeCategory {
		cid := *input.CategoryID
		exists, catErr := s.categories.CategoryExists(ctx, cid)
		if catErr != nil {
			return Cohort{}, fmt.Errorf("cohort.CreateCohort: %w", catErr)
		}
		if !exists {
			return Cohort{}, apperr.Invalid("category_id", "category does not exist")
		}
		categoryID = &cid
		ctxType = rbac.ContextCategory
	}
	if err = s.require(ctx, actorID, ctxType, categoryID, CapCohortManage); err != nil {
		return Cohort{}, fmt.Errorf("cohort.CreateCohort: %w", err)
	}

	id, err := uuid.NewV7()
	if err != nil {
		return Cohort{}, fmt.Errorf("cohort.CreateCohort: %w", err)
	}
	creator := actorID
	created, err := s.store.CreateCohort(ctx, Cohort{
		ID:          id,
		Name:        name,
		IDNumber:    idNumber,
		Description: description,
		Scope:       input.Scope,
		CategoryID:  categoryID,
		Visible:     input.Visible,
		CreatedBy:   &creator,
	})
	if err != nil {
		return Cohort{}, fmt.Errorf("cohort.CreateCohort: %w", err)
	}
	return created, nil
}

// UpdateCohort updates an existing cohort's fields.
func (s *Service) UpdateCohort(ctx context.Context, actorID, cohortID uuid.UUID, changes CohortChanges) (Cohort, error) {
	current, err := s.store.GetCohort(ctx, cohortID)
	if err != nil {
		return Cohort{}, fmt.Errorf("cohort.UpdateCohort: %w", err)
	}
	if err = s.requireManageCohort(ctx, actorID, current); err != nil {
		return Cohort{}, fmt.Errorf("cohort.UpdateCohort: %w", err)
	}

	next := current
	if changes.Name != nil {
		next.Name, err = normalizeLine("name", *changes.Name, 1, maxNameLen)
		if err != nil {
			return Cohort{}, err
		}
	}
	if changes.SetIDNumber {
		next.IDNumber, err = normalizeIDNumber(changes.IDNumber)
		if err != nil {
			return Cohort{}, err
		}
	}
	if changes.Description != nil {
		next.Description, err = normalizeDescription(*changes.Description)
		if err != nil {
			return Cohort{}, err
		}
	}
	if changes.Visible != nil {
		next.Visible = *changes.Visible
	}
	if changes.Scope != nil {
		next.Scope = *changes.Scope
		if next.Scope == ScopeSystem && !changes.SetCategoryID {
			next.CategoryID = nil
		}
	}
	if changes.SetCategoryID {
		next.CategoryID = changes.CategoryID
	}
	if err = validateScopeAndCategory(next.Scope, next.CategoryID); err != nil {
		return Cohort{}, err
	}

	scopeChanged := next.Scope != current.Scope || !sameUUIDPtr(next.CategoryID, current.CategoryID)
	if scopeChanged {
		if next.Scope == ScopeCategory {
			exists, catErr := s.categories.CategoryExists(ctx, *next.CategoryID)
			if catErr != nil {
				return Cohort{}, fmt.Errorf("cohort.UpdateCohort: %w", catErr)
			}
			if !exists {
				return Cohort{}, apperr.Invalid("category_id", "category does not exist")
			}
		}
		if err = s.requireManageCohort(ctx, actorID, next); err != nil {
			return Cohort{}, fmt.Errorf("cohort.UpdateCohort: %w", err)
		}
		if next.Scope == ScopeCategory {
			syncs, syncErr := s.store.ListSyncsByCohort(ctx, cohortID)
			if syncErr != nil {
				return Cohort{}, fmt.Errorf("cohort.UpdateCohort: %w", syncErr)
			}
			for _, link := range syncs {
				chain, chainErr := s.courses.CourseCategoryChain(ctx, link.CourseID)
				if errors.Is(chainErr, apperr.ErrNotFound) {
					continue
				}
				if chainErr != nil {
					return Cohort{}, fmt.Errorf("cohort.UpdateCohort: %w", chainErr)
				}
				if !cohortEligibleForCourse(next, chain) {
					return Cohort{}, fmt.Errorf("cohort.UpdateCohort: %w",
						apperr.Conflict(CodeCohortInUseBySync, "cannot move cohort because it is synced to a course outside the new category"))
				}
			}
		}
	}

	var updated Cohort
	err = s.store.InTx(ctx, func(q Querier) error {
		if _, lockErr := q.LockCohort(ctx, cohortID); lockErr != nil {
			return lockErr
		}
		var updateErr error
		updated, updateErr = q.UpdateCohort(ctx, next)
		return updateErr
	})
	if err != nil {
		return Cohort{}, fmt.Errorf("cohort.UpdateCohort: %w", err)
	}
	updated.MemberCount = current.MemberCount
	return updated, nil
}

// DeleteCohort soft-deletes a cohort, removes its course cohort syncs, and
// triggers post-commit cleanup of cohort_sync enrolments.
func (s *Service) DeleteCohort(ctx context.Context, actorID, cohortID uuid.UUID) error {
	current, err := s.store.GetCohort(ctx, cohortID)
	if err != nil {
		return fmt.Errorf("cohort.DeleteCohort: %w", err)
	}
	if err = s.requireManageCohort(ctx, actorID, current); err != nil {
		return fmt.Errorf("cohort.DeleteCohort: %w", err)
	}

	var removedSyncs []SyncLink
	var memberIDs []uuid.UUID
	err = s.store.InTx(ctx, func(q Querier) error {
		if _, lockErr := q.LockCohort(ctx, cohortID); lockErr != nil {
			return lockErr
		}
		members, listErr := q.ListCohortMembers(ctx, cohortID)
		if listErr != nil {
			return listErr
		}
		memberIDs = memberRecordIDs(members)
		var delErr error
		if removedSyncs, delErr = q.DeleteSyncsByCohort(ctx, cohortID); delErr != nil {
			return delErr
		}
		return q.SoftDeleteCohort(ctx, cohortID)
	})
	if err != nil {
		return fmt.Errorf("cohort.DeleteCohort: %w", err)
	}

	if len(removedSyncs) > 0 {
		if pubErr := s.publish(ctx, CohortDeleted{
			CohortID:     cohortID,
			ActorID:      actorID,
			RemovedSyncs: removedSyncs,
			MemberIDs:    memberIDs,
			OccurredAt:   s.now().UTC(),
		}); pubErr != nil {
			return fmt.Errorf("cohort.DeleteCohort: sync cleanup: %w", pubErr)
		}
	}
	return nil
}

// ListMembers returns paginated, searchable cohort members respecting email_visibility.
func (s *Service) ListMembers(ctx context.Context, actorID, cohortID uuid.UUID, query string, limit, offset int) ([]Member, int64, error) {
	c, err := s.store.GetCohort(ctx, cohortID)
	if err != nil {
		return nil, 0, fmt.Errorf("cohort.ListMembers: %w", err)
	}
	if err = s.requireViewCohort(ctx, actorID, c); err != nil {
		return nil, 0, fmt.Errorf("cohort.ListMembers: %w", err)
	}
	search, err := normalizeSearch("q", query, 0, maxSearchLen)
	if err != nil {
		return nil, 0, err
	}
	if _, err = newPage(limit, offset); err != nil {
		return nil, 0, err
	}

	records, err := s.store.ListCohortMembers(ctx, cohortID)
	if err != nil {
		return nil, 0, fmt.Errorf("cohort.ListMembers: %w", err)
	}
	if len(records) == 0 {
		return []Member{}, 0, nil
	}
	ids := make([]uuid.UUID, len(records))
	addedAt := make(map[uuid.UUID]time.Time, len(records))
	for i, rec := range records {
		ids[i] = rec.UserID
		addedAt[rec.UserID] = rec.AddedAt
	}
	users, total, err := s.directory.SearchInSet(ctx, ids, search, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("cohort.ListMembers: %w", err)
	}
	members := make([]Member, len(users))
	for i, u := range users {
		members[i] = Member{
			UserID:    u.ID,
			Username:  u.Username,
			FullName:  u.FullName,
			Email:     u.Email,
			AvatarURL: u.AvatarURL,
			IsActive:  u.IsActive,
			AddedAt:   addedAt[u.ID],
		}
	}
	return members, total, nil
}

// AddMembers adds users to a cohort in bulk and triggers post-commit course syncs.
func (s *Service) AddMembers(ctx context.Context, actorID, cohortID uuid.UUID, rawUserIDs []uuid.UUID) (AddMembersResult, error) {
	if len(rawUserIDs) == 0 || len(rawUserIDs) > maxBulkMembers {
		return AddMembersResult{}, apperr.Invalid("user_ids", fmt.Sprintf("must contain between 1 and %d user IDs", maxBulkMembers))
	}
	userIDs := dedupeUUIDs(rawUserIDs)
	if len(userIDs) == 0 {
		return AddMembersResult{}, apperr.Invalid("user_ids", "must contain at least one valid user ID")
	}

	c, err := s.store.GetCohort(ctx, cohortID)
	if err != nil {
		return AddMembersResult{}, fmt.Errorf("cohort.AddMembers: %w", err)
	}
	if err = s.requireManageCohort(ctx, actorID, c); err != nil {
		return AddMembersResult{}, fmt.Errorf("cohort.AddMembers: %w", err)
	}

	existingUsers, err := s.directory.UsersByID(ctx, userIDs)
	if err != nil {
		return AddMembersResult{}, fmt.Errorf("cohort.AddMembers: %w", err)
	}
	for _, uid := range userIDs {
		if _, ok := existingUsers[uid]; !ok {
			return AddMembersResult{}, apperr.Invalid("user_ids", fmt.Sprintf("unknown or deleted user %s", uid))
		}
	}

	addedIDs, syncs, err := s.commitAddMembers(ctx, actorID, cohortID, userIDs)
	if err != nil {
		return AddMembersResult{}, fmt.Errorf("cohort.AddMembers: %w", err)
	}
	if len(addedIDs) > 0 && len(syncs) > 0 {
		if pubErr := s.publish(ctx, CohortMembersAdded{
			CohortID:   cohortID,
			ActorID:    actorID,
			UserIDs:    addedIDs,
			Syncs:      syncs,
			OccurredAt: s.now().UTC(),
		}); pubErr != nil {
			return AddMembersResult{}, fmt.Errorf("cohort.AddMembers: sync enrolment: %w", pubErr)
		}
	}
	if addedIDs == nil {
		addedIDs = []uuid.UUID{}
	}
	return AddMembersResult{
		AddedCount:         len(addedIDs),
		AlreadyMemberCount: len(userIDs) - len(addedIDs),
		AddedUserIDs:       addedIDs,
	}, nil
}

// AddImportedMembers adds newly imported users to cohortID after the IAM user
// batch has committed, triggering linked course cohort syncs.
func (s *Service) AddImportedMembers(ctx context.Context, actorID, cohortID uuid.UUID, rawUserIDs []uuid.UUID) error {
	userIDs := dedupeUUIDs(rawUserIDs)
	if len(userIDs) == 0 {
		return nil
	}
	c, err := s.store.GetCohort(ctx, cohortID)
	if err != nil {
		return fmt.Errorf("cohort.AddImportedMembers: %w", err)
	}
	if err = s.requireManageCohort(ctx, actorID, c); err != nil {
		return fmt.Errorf("cohort.AddImportedMembers: %w", err)
	}
	addedIDs, syncs, err := s.commitAddMembers(ctx, actorID, cohortID, userIDs)
	if err != nil {
		return fmt.Errorf("cohort.AddImportedMembers: %w", err)
	}
	if len(addedIDs) > 0 && len(syncs) > 0 {
		if pubErr := s.publish(ctx, CohortMembersAdded{
			CohortID:   cohortID,
			ActorID:    actorID,
			UserIDs:    addedIDs,
			Syncs:      syncs,
			OccurredAt: s.now().UTC(),
		}); pubErr != nil {
			return fmt.Errorf("cohort.AddImportedMembers: sync enrolment: %w", pubErr)
		}
	}
	return nil
}

func (s *Service) commitAddMembers(ctx context.Context, actorID, cohortID uuid.UUID, userIDs []uuid.UUID) ([]uuid.UUID, []SyncLink, error) {
	var addedIDs []uuid.UUID
	var syncs []SyncLink
	var addedBy *uuid.UUID
	if actorID != uuid.Nil {
		id := actorID
		addedBy = &id
	}
	err := s.store.InTx(ctx, func(q Querier) error {
		if _, lockErr := q.LockCohort(ctx, cohortID); lockErr != nil {
			return lockErr
		}
		var addErr error
		if addedIDs, addErr = q.AddCohortMembers(ctx, cohortID, userIDs, addedBy); addErr != nil {
			return addErr
		}
		if len(addedIDs) == 0 {
			return nil
		}
		var syncErr error
		syncs, syncErr = q.ListSyncsByCohort(ctx, cohortID)
		return syncErr
	})
	return addedIDs, syncs, err
}

// RemoveMembers removes users from a cohort in bulk and triggers post-commit
// removal of cohort_sync enrolments (never touching manual enrolments).
func (s *Service) RemoveMembers(ctx context.Context, actorID, cohortID uuid.UUID, rawUserIDs []uuid.UUID) (RemoveMembersResult, error) {
	if len(rawUserIDs) == 0 || len(rawUserIDs) > maxBulkMembers {
		return RemoveMembersResult{}, apperr.Invalid("user_ids", fmt.Sprintf("must contain between 1 and %d user IDs", maxBulkMembers))
	}
	userIDs := dedupeUUIDs(rawUserIDs)
	if len(userIDs) == 0 {
		return RemoveMembersResult{}, apperr.Invalid("user_ids", "must contain at least one valid user ID")
	}

	c, err := s.store.GetCohort(ctx, cohortID)
	if err != nil {
		return RemoveMembersResult{}, fmt.Errorf("cohort.RemoveMembers: %w", err)
	}
	if err = s.requireManageCohort(ctx, actorID, c); err != nil {
		return RemoveMembersResult{}, fmt.Errorf("cohort.RemoveMembers: %w", err)
	}

	var removedIDs []uuid.UUID
	var syncs []SyncLink
	err = s.store.InTx(ctx, func(q Querier) error {
		if _, lockErr := q.LockCohort(ctx, cohortID); lockErr != nil {
			return lockErr
		}
		var remErr error
		if removedIDs, remErr = q.RemoveCohortMembers(ctx, cohortID, userIDs); remErr != nil {
			return remErr
		}
		if len(removedIDs) == 0 {
			return nil
		}
		var syncErr error
		syncs, syncErr = q.ListSyncsByCohort(ctx, cohortID)
		return syncErr
	})
	if err != nil {
		return RemoveMembersResult{}, fmt.Errorf("cohort.RemoveMembers: %w", err)
	}

	if len(removedIDs) > 0 && len(syncs) > 0 {
		if pubErr := s.publish(ctx, CohortMembersRemoved{
			CohortID:   cohortID,
			ActorID:    actorID,
			UserIDs:    removedIDs,
			Syncs:      syncs,
			OccurredAt: s.now().UTC(),
		}); pubErr != nil {
			return RemoveMembersResult{}, fmt.Errorf("cohort.RemoveMembers: sync cleanup: %w", pubErr)
		}
	}
	if removedIDs == nil {
		removedIDs = []uuid.UUID{}
	}
	return RemoveMembersResult{
		RemovedCount:   len(removedIDs),
		RemovedUserIDs: removedIDs,
	}, nil
}

// RemoveMember removes a single member from cohortID, returning ErrNotFound if
// the user was not a member.
func (s *Service) RemoveMember(ctx context.Context, actorID, cohortID, userID uuid.UUID) error {
	res, err := s.RemoveMembers(ctx, actorID, cohortID, []uuid.UUID{userID})
	if err != nil {
		return fmt.Errorf("cohort.RemoveMember: %w", err)
	}
	if res.RemovedCount == 0 {
		return fmt.Errorf("cohort.RemoveMember: %w", apperr.ErrNotFound)
	}
	return nil
}

// SearchCandidates searches active, non-suspended users who are not yet members
// of cohortID. Requires cohort:manage on the cohort.
func (s *Service) SearchCandidates(ctx context.Context, actorID, cohortID uuid.UUID, query string, limit, offset int) ([]Candidate, int64, error) {
	c, err := s.store.GetCohort(ctx, cohortID)
	if err != nil {
		return nil, 0, fmt.Errorf("cohort.SearchCandidates: %w", err)
	}
	if err = s.requireManageCohort(ctx, actorID, c); err != nil {
		return nil, 0, fmt.Errorf("cohort.SearchCandidates: %w", err)
	}
	search, err := normalizeSearch("q", query, minCandidateQueryLen, maxCandidateQueryLen)
	if err != nil {
		return nil, 0, err
	}
	if limit < 1 || limit > maxCandidatePageSize {
		return nil, 0, apperr.Invalid("limit", fmt.Sprintf("must be between 1 and %d", maxCandidatePageSize))
	}
	if offset < 0 || offset > math.MaxInt32 {
		return nil, 0, apperr.Invalid("offset", "is out of range")
	}

	records, err := s.store.ListCohortMembers(ctx, cohortID)
	if err != nil {
		return nil, 0, fmt.Errorf("cohort.SearchCandidates: %w", err)
	}
	excludeIDs := memberRecordIDs(records)
	candidates, total, err := s.directory.SearchActiveCandidates(ctx, search, excludeIDs, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("cohort.SearchCandidates: %w", err)
	}
	return candidates, total, nil
}

// ResolveByIDNumbers resolves active cohorts matching idNumbers (case-insensitive)
// and returns a map keyed by lowercase id_number. Used by CSV bulk user import.
func (s *Service) ResolveByIDNumbers(ctx context.Context, idNumbers []string) (map[string]ResolvedCohort, error) {
	normalized := make([]string, 0, len(idNumbers))
	seen := make(map[string]struct{}, len(idNumbers))
	for _, raw := range idNumbers {
		key := strings.ToLower(strings.TrimSpace(raw))
		if key == "" {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		normalized = append(normalized, key)
	}
	if len(normalized) == 0 {
		return map[string]ResolvedCohort{}, nil
	}
	rows, err := s.store.ListCohortsByIDNumbers(ctx, normalized)
	if err != nil {
		return nil, fmt.Errorf("cohort.ResolveByIDNumbers: %w", err)
	}
	out := make(map[string]ResolvedCohort, len(rows))
	for _, row := range rows {
		out[strings.ToLower(row.IDNumber)] = row
	}
	return out, nil
}

// CanManageScope reports whether actorID holds cohort:manage in the given scope.
func (s *Service) CanManageScope(ctx context.Context, actorID uuid.UUID, scope string, categoryID *uuid.UUID) (bool, error) {
	ctxType := rbac.ContextSystem
	var ctxID *uuid.UUID
	if scope == ScopeCategory && categoryID != nil {
		ctxType = rbac.ContextCategory
		id := *categoryID
		ctxID = &id
	}
	allowed, err := s.can(ctx, actorID, ctxType, ctxID, CapCohortManage)
	if err != nil {
		return false, fmt.Errorf("cohort.CanManageScope: %w", err)
	}
	return allowed, nil
}

func memberRecordIDs(records []MemberRecord) []uuid.UUID {
	ids := make([]uuid.UUID, len(records))
	for i, r := range records {
		ids[i] = r.UserID
	}
	return ids
}

func sameUUIDPtr(a, b *uuid.UUID) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func unionUUIDs(a, b []uuid.UUID) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(a)+len(b))
	seen := make(map[uuid.UUID]struct{}, len(a)+len(b))
	for _, id := range a {
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	for _, id := range b {
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out
}

func intersectUUIDs(a, b []uuid.UUID) []uuid.UUID {
	if len(a) == 0 || len(b) == 0 {
		return nil
	}
	var out []uuid.UUID
	for _, id := range a {
		if slices.Contains(b, id) {
			out = append(out, id)
		}
	}
	return out
}
