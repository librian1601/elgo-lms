package course

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// Querier is the persistence the service needs.
type Querier interface {
	HierarchyReader

	ListCategories(ctx context.Context) ([]Category, error)
	GetCategory(ctx context.Context, id uuid.UUID) (Category, error)
	// LockCategoryTree serializes changes to the shape of the tree until commit.
	LockCategoryTree(ctx context.Context) error
	// LockCategoryForShare keeps the category from being deleted until commit.
	LockCategoryForShare(ctx context.Context, id uuid.UUID) (Category, error)
	LockCategoryForUpdate(ctx context.Context, id uuid.UUID) (Category, error)
	CreateCategory(ctx context.Context, category Category) (Category, error)
	UpdateCategory(ctx context.Context, category Category) (Category, error)
	SoftDeleteCategory(ctx context.Context, id uuid.UUID) error
	CountSubcategories(ctx context.Context, id uuid.UUID) (int64, error)
	CountCoursesInCategory(ctx context.Context, id uuid.UUID) (int64, error)
	CategorySubtreeHeight(ctx context.Context, id uuid.UUID) (int, error)
	ListCategorySubtrees(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error)

	GetCourse(ctx context.Context, id uuid.UUID) (Course, error)
	GetCourseByImageKey(ctx context.Context, key string) (Course, error)
	// LockCourse serializes enrolments, section ordering and state changes of the
	// course until commit.
	LockCourse(ctx context.Context, id uuid.UUID) (Course, error)
	ListCourses(ctx context.Context, query CatalogQuery) ([]Course, int64, error)
	ListMyCourses(ctx context.Context, userID uuid.UUID, teaching []uuid.UUID, page Page) ([]Course, int64, error)
	CreateCourse(ctx context.Context, course Course) (Course, error)
	UpdateCourse(ctx context.Context, course Course) (Course, error)
	SoftDeleteCourse(ctx context.Context, id uuid.UUID) error

	ListCourseTags(ctx context.Context, courseID uuid.UUID) ([]string, error)
	ListCourseTagsByCourseIDs(ctx context.Context, courseIDs []uuid.UUID) (map[uuid.UUID][]string, error)
	// ReplaceCourseTags must run inside InTx.
	ReplaceCourseTags(ctx context.Context, courseID uuid.UUID, tags []string) error
	SearchCourseTags(ctx context.Context, pattern string, limit int32) ([]string, error)

	ListSections(ctx context.Context, courseID uuid.UUID) ([]Section, error)
	GetSection(ctx context.Context, courseID, sectionID uuid.UUID) (Section, error)
	// CreateSection appends the section after the existing ones.
	CreateSection(ctx context.Context, section Section) (Section, error)
	UpdateSection(ctx context.Context, section Section) (Section, error)
	DeleteSection(ctx context.Context, courseID, sectionID uuid.UUID) error
	CloseSectionGap(ctx context.Context, courseID uuid.UUID, removedPosition int32) error
	ReorderSections(ctx context.Context, courseID uuid.UUID, sectionIDs []uuid.UUID) error
	// HasActiveActivities works inside InTx only.
	HasActiveActivities(ctx context.Context, sectionID uuid.UUID) (bool, error)
	// HasStudentRecords reports whether an activity of the section, deleted
	// ones included, has student work such as submissions or quiz attempts. It
	// works inside InTx only.
	HasStudentRecords(ctx context.Context, sectionID uuid.UUID) (bool, error)

	ListEnrollments(ctx context.Context, courseID uuid.UUID, filter GroupFilter, page Page) ([]Enrollment, int64, error)
	GetEnrollment(ctx context.Context, courseID, enrollmentID uuid.UUID) (Enrollment, error)
	GetEnrollmentByUser(ctx context.Context, courseID, userID uuid.UUID) (Enrollment, error)
	ListEnrolledUserIDs(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error)
	CountOccupiedSeats(ctx context.Context, courseID uuid.UUID) (int64, error)
	CreateEnrollment(ctx context.Context, enrollment Enrollment) (Enrollment, error)
	UpdateEnrollment(ctx context.Context, enrollment Enrollment) (Enrollment, error)
	DeleteEnrollment(ctx context.Context, courseID, enrollmentID uuid.UUID) error
	ListEnrollmentsByCohortSync(ctx context.Context, courseID, cohortSyncID uuid.UUID) ([]Enrollment, error)
	ListEnrollmentsByCohortSyncAndUsers(ctx context.Context, courseID, cohortSyncID uuid.UUID, userIDs []uuid.UUID) ([]Enrollment, error)
	ReassignCohortSyncEnrollment(ctx context.Context, courseID, enrollmentID, newCohortSyncID uuid.UUID, roleSlug string) (Enrollment, error)

	// ListActiveStudentIDs lists the students with an active enrolment, oldest
	// enrolment first.
	ListActiveStudentIDs(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error)
	// ListActivelyEnrolledAmong returns which of userIDs hold an active
	// enrolment in the course, in any role.
	ListActivelyEnrolledAmong(ctx context.Context, courseID uuid.UUID, userIDs []uuid.UUID) ([]uuid.UUID, error)

	// ListGroups returns the live groups of a course, ordered by name, with
	// IsMember set for viewerID; onlyMine keeps the groups viewerID is in.
	ListGroups(ctx context.Context, courseID, viewerID uuid.UUID, onlyMine bool) ([]Group, error)
	// GetGroup returns apperr.ErrNotFound unless the group is a live group of
	// the course.
	GetGroup(ctx context.Context, courseID, groupID, viewerID uuid.UUID) (Group, error)
	// LockGroup serializes the membership changes of a live group until commit.
	LockGroup(ctx context.Context, courseID, groupID uuid.UUID) error
	CreateGroup(ctx context.Context, group Group) (Group, error)
	UpdateGroup(ctx context.Context, group Group) (Group, error)
	SoftDeleteGroup(ctx context.Context, courseID, groupID uuid.UUID) error
	ClearGroupMembers(ctx context.Context, groupID uuid.UUID) error
	// ListGroupNames returns the lower-cased names of the live groups.
	ListGroupNames(ctx context.Context, courseID uuid.UUID) ([]string, error)
	ListGroupMembers(ctx context.Context, groupID uuid.UUID) ([]GroupMember, error)
	// AddGroupMembers is idempotent.
	AddGroupMembers(ctx context.Context, groupID uuid.UUID, userIDs []uuid.UUID) error
	// RemoveGroupMember returns apperr.ErrNotFound if the user is not a member.
	RemoveGroupMember(ctx context.Context, groupID, userID uuid.UUID) error
	// RemoveUserFromGroups takes the user out of every group of the course.
	RemoveUserFromGroups(ctx context.Context, courseID, userID uuid.UUID) error
	ListUserGroupIDs(ctx context.Context, courseID, userID uuid.UUID) ([]uuid.UUID, error)
	// ListGroupedUserIDs returns the users in at least one live group.
	ListGroupedUserIDs(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error)

	// GrantCourseRole and RevokeCourseRole work inside InTx only.
	GrantCourseRole(ctx context.Context, userID, courseID uuid.UUID, roleSlug string) error
	RevokeCourseRole(ctx context.Context, userID, courseID uuid.UUID, roleSlug string) error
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
	InvalidateUser(ctx context.Context, userID uuid.UUID) error
}

// Directory looks users up. Unknown and deleted users are absent from the result.
type Directory interface {
	Participants(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Participant, error)
	SearchCandidates(ctx context.Context, query string, excludeIDs []uuid.UUID, limit, offset int) ([]Participant, int64, error)
}

// Publisher is satisfied by *eventbus.Bus.
type Publisher interface {
	PublishAsync(ctx context.Context, event eventbus.Event) error
}

// LocaleValidator checks whether a force_language code is currently enabled in
// site settings without querying site tables from course.
type LocaleValidator interface {
	IsLocaleEnabled(ctx context.Context, code string) (bool, error)
}

// Service holds the course business rules and permission checks.
type Service struct {
	store      Store
	authorizer Authorizer
	resolver   *ContextResolver
	directory  Directory
	files      Files
	publisher  Publisher
	locales    LocaleValidator
	logger     *slog.Logger
	now        func() time.Time
}

// NewService creates a Service. files may be nil where course cover images are
// not handled.
func NewService(store Store, authorizer Authorizer, directory Directory, files Files, publisher Publisher, logger *slog.Logger) *Service {
	return &Service{
		store: store, authorizer: authorizer, resolver: NewContextResolver(store),
		directory: directory, files: files, publisher: publisher, logger: logger, now: time.Now,
	}
}

// SetLocaleValidator attaches dynamic active-language validation from the site
// module. When unset (in isolated unit fixtures), only built-in id and en are
// accepted.
func (s *Service) SetLocaleValidator(v LocaleValidator) {
	s.locales = v
}

func (s *Service) validateForceLanguage(ctx context.Context, code string) error {
	if code == ForceLanguageNone {
		return nil
	}
	if !localeCodePattern.MatchString(code) {
		return apperr.Invalid("force_language", "must be empty or an active site language")
	}
	if s.locales == nil {
		if code != ForceLanguageID && code != ForceLanguageEN {
			return apperr.Invalid("force_language", "must be empty, id or en")
		}
		return nil
	}
	enabled, err := s.locales.IsLocaleEnabled(ctx, code)
	if err != nil {
		return fmt.Errorf("validate force_language: %w", err)
	}
	if !enabled {
		return apperr.Invalid("force_language", "must be empty or an active site language")
	}
	return nil
}

// require fails with apperr.ErrForbidden unless the user holds one of the
// capabilities in the context.
func (s *Service) require(ctx context.Context, userID uuid.UUID, contextType rbac.ContextType, contextID *uuid.UUID, capabilities ...string) error {
	for _, capability := range capabilities {
		allowed, err := s.authorizer.Can(ctx, userID, capability, contextType, contextID)
		if err != nil {
			return err
		}
		if allowed {
			return nil
		}
	}
	return fmt.Errorf("course: missing %v: %w", capabilities, apperr.ErrForbidden)
}

// requireInCategory checks a category, or the system context for the top level.
func (s *Service) requireInCategory(ctx context.Context, userID uuid.UUID, categoryID *uuid.UUID, capability string) error {
	contextType := rbac.ContextSystem
	if categoryID != nil {
		contextType = rbac.ContextCategory
	}
	return s.require(ctx, userID, contextType, categoryID, capability)
}

// courseFor loads a course for a user who holds one of the capabilities on it.
func (s *Service) courseFor(ctx context.Context, userID, courseID uuid.UUID, capabilities ...string) (Course, error) {
	course, err := s.store.GetCourse(ctx, courseID)
	if err != nil {
		return Course{}, err
	}
	if err := s.require(ctx, userID, rbac.ContextCourse, &course.ID, capabilities...); err != nil {
		return Course{}, err
	}
	return course, nil
}

// publish is called only after a successful commit. Failures are logged because
// the change itself already happened.
func (s *Service) publish(ctx context.Context, event eventbus.Event) {
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.ErrorContext(ctx, "publish event",
			slog.String("event", event.EventName()), slog.Any("error", err))
	}
}

// invalidate drops cached permissions after a committed change. If it fails the
// cache stays stale for at most rbac.CacheTTL.
func (s *Service) invalidate(ctx context.Context, userID uuid.UUID) {
	if err := s.authorizer.InvalidateUser(ctx, userID); err != nil {
		s.logger.WarnContext(ctx, "invalidate permissions",
			slog.String("user_id", userID.String()), slog.Any("error", err))
	}
}
