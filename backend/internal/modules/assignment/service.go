package assignment

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// Querier is the persistence the service needs.
type Querier interface {
	GetAssignment(ctx context.Context, activityID uuid.UUID) (Settings, error)
	// LockAssignmentForShare keeps the settings unchanged until commit.
	LockAssignmentForShare(ctx context.Context, activityID uuid.UUID) (Settings, error)
	LockAssignmentForUpdate(ctx context.Context, activityID uuid.UUID) (Settings, error)
	CreateAssignment(ctx context.Context, settings Settings) (Settings, error)
	UpdateAssignment(ctx context.Context, settings Settings) (Settings, error)

	// LockSubmissionSlot serializes the submissions of one user until commit.
	LockSubmissionSlot(ctx context.Context, assignmentID, userID uuid.UUID) error
	GetSubmissionByUser(ctx context.Context, assignmentID, userID uuid.UUID) (Submission, error)
	LockSubmissionByUser(ctx context.Context, assignmentID, userID uuid.UUID) (Submission, error)
	LockSubmission(ctx context.Context, assignmentID, submissionID uuid.UUID) (Submission, error)
	CreateSubmission(ctx context.Context, submission Submission) (Submission, error)
	ReplaceSubmission(ctx context.Context, submission Submission) (Submission, error)
	GradeSubmission(ctx context.Context, submission Submission) (Submission, error)
	// HighestScore is 0 when nothing has been graded.
	HighestScore(ctx context.Context, assignmentID uuid.UUID) (float64, error)
	// ListSubmissions returns every status when filter.Status is empty.
	ListSubmissions(ctx context.Context, assignmentID uuid.UUID, filter SubmissionFilter, page Page) ([]Submission, int64, error)
	// ListGradedSubmissions returns the graded submissions, oldest grade first.
	ListGradedSubmissions(ctx context.Context, assignmentID uuid.UUID) ([]GradedSubmission, error)

	// CreateActivity and UpdateActivity are carried out by the activity module
	// and work inside InTx only.
	CreateActivity(ctx context.Context, activity Activity) (Activity, error)
	UpdateActivity(ctx context.Context, id uuid.UUID, changes ActivityChanges) (Activity, error)
}

// Store is a Querier that can also run transactions.
type Store interface {
	Querier
	InTx(ctx context.Context, fn func(Querier) error) error
}

// Activities answers for the activity module outside of transactions.
type Activities interface {
	// Find returns a live activity of a live course.
	Find(ctx context.Context, activityID uuid.UUID) (Activity, error)
	// View is Find for a reader: apperr.ErrForbidden without access to the
	// content, apperr.ErrNotFound if it is hidden from the user.
	View(ctx context.Context, userID, activityID uuid.UUID) (Activity, error)
	// AuthorizeSection checks that the user may add activities to the section.
	AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error
	// AnnounceCreated and AnnounceUpdated publish the activity events, after the
	// commit.
	AnnounceCreated(ctx context.Context, activity Activity, actorID uuid.UUID)
	AnnounceUpdated(ctx context.Context, activity Activity, actorID uuid.UUID)
}

// Enrolments answers for the course module.
type Enrolments interface {
	// ActivelyEnrolled reports whether the user has an active enrolment.
	ActivelyEnrolled(ctx context.Context, courseID, userID uuid.UUID) (bool, error)
}

// Groups answers for the course module about the members of its groups.
type Groups interface {
	// ListGroupMemberIDs returns the members of a live group of the course,
	// apperr.ErrNotFound when the group is not one of it.
	ListGroupMemberIDs(ctx context.Context, courseID, groupID uuid.UUID) ([]uuid.UUID, error)
}

// CourseLimits reads per-course upload limits from the course module.
type CourseLimits interface {
	CourseMaxUploadBytes(ctx context.Context, courseID uuid.UUID) (int64, error)
}

// Directory looks users up. Unknown and deleted users are absent from the result.
type Directory interface {
	Participants(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Participant, error)
}

// Authorizer is satisfied by *rbac.Checker.
type Authorizer interface {
	Can(ctx context.Context, userID uuid.UUID, capability string, contextType rbac.ContextType, contextID *uuid.UUID) (bool, error)
}

// Files is the part of storage.Store this module uses.
type Files interface {
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) (storage.ObjectInfo, error)
	Delete(ctx context.Context, key string) error
	SignDownloadURL(key string, filename string, ttl time.Duration) (string, error)
}

// Publisher is satisfied by *eventbus.Bus.
type Publisher interface {
	PublishAsync(ctx context.Context, event eventbus.Event) error
}

// Dependencies are what a Service works with. Courses is optional; when nil,
// MaxFileSizeLimit applies. Groups is required to filter submissions by group.
type Dependencies struct {
	Store      Store
	Activities Activities
	Enrolments Enrolments
	Groups     Groups
	Courses    CourseLimits
	Directory  Directory
	Authorizer Authorizer
	Files      Files
	Publisher  Publisher
	Logger     *slog.Logger
}

// Service holds the assignment business rules and permission checks.
type Service struct {
	store      Store
	activities Activities
	enrolments Enrolments
	groups     Groups
	courses    CourseLimits
	directory  Directory
	authorizer Authorizer
	files      Files
	publisher  Publisher
	logger     *slog.Logger
	now        func() time.Time
}

// NewService creates a Service.
func NewService(deps Dependencies) *Service {
	return &Service{
		store: deps.Store, activities: deps.Activities, enrolments: deps.Enrolments, groups: deps.Groups,
		courses: deps.Courses, directory: deps.Directory, authorizer: deps.Authorizer,
		files: deps.Files, publisher: deps.Publisher, logger: deps.Logger, now: time.Now,
	}
}

func (s *Service) courseMaxUploadBytes(ctx context.Context, courseID uuid.UUID) (int64, error) {
	if s.courses == nil {
		return MaxFileSizeLimit, nil
	}
	limit, err := s.courses.CourseMaxUploadBytes(ctx, courseID)
	if err != nil {
		return 0, err
	}
	if limit <= 0 || limit > MaxFileSizeLimit {
		return MaxFileSizeLimit, nil
	}
	return limit, nil
}

// ---- permissions ----

func (s *Service) require(ctx context.Context, userID uuid.UUID, capability string, activityID uuid.UUID) error {
	allowed, err := s.authorizer.Can(ctx, userID, capability, rbac.ContextActivity, &activityID)
	if err != nil {
		return err
	}
	if !allowed {
		return fmt.Errorf("assignment: missing %s: %w", capability, apperr.ErrForbidden)
	}
	return nil
}

// isAssignment turns an activity of another kind into apperr.ErrNotFound.
func isAssignment(activity Activity) error {
	if activity.Kind != kindAssignment {
		return fmt.Errorf("assignment: activity is a %s: %w", activity.Kind, apperr.ErrNotFound)
	}
	return nil
}

// readable loads an assignment for a user who may read it.
func (s *Service) readable(ctx context.Context, userID, assignmentID uuid.UUID) (Assignment, error) {
	activity, err := s.activities.View(ctx, userID, assignmentID)
	if err != nil {
		return Assignment{}, err
	}
	return s.load(ctx, activity)
}

// privileged loads an assignment for a user holding the capability on it.
func (s *Service) privileged(ctx context.Context, userID, assignmentID uuid.UUID, capability string) (Assignment, error) {
	activity, err := s.activities.Find(ctx, assignmentID)
	if err != nil {
		return Assignment{}, err
	}
	if err = isAssignment(activity); err != nil {
		return Assignment{}, err
	}
	if err = s.require(ctx, userID, capability, activity.ID); err != nil {
		return Assignment{}, err
	}
	return s.load(ctx, activity)
}

func (s *Service) load(ctx context.Context, activity Activity) (Assignment, error) {
	if err := isAssignment(activity); err != nil {
		return Assignment{}, err
	}
	settings, err := s.store.GetAssignment(ctx, activity.ID)
	if err != nil {
		return Assignment{}, err
	}
	return Assignment{Activity: activity, Settings: settings}, nil
}

// ---- assignments ----

// Create appends an assignment to a section. The activity and its settings are
// written in one transaction.
func (s *Service) Create(ctx context.Context, actorID, courseID, sectionID uuid.UUID, input NewAssignment) (Detail, error) {
	if err := s.activities.AuthorizeSection(ctx, actorID, courseID, sectionID); err != nil {
		return Detail{}, fmt.Errorf("assignment.Create: %w", err)
	}
	courseLimit, err := s.courseMaxUploadBytes(ctx, courseID)
	if err != nil {
		return Detail{}, fmt.Errorf("assignment.Create: %w", err)
	}
	maxFileSize := min(DefaultMaxFileSize, courseLimit)
	if input.MaxFileSizeBytes != nil {
		maxFileSize = *input.MaxFileSizeBytes
	}
	settings, err := normalizeSettings(Settings{
		Instructions:     input.Instructions,
		SubmissionType:   valueOr(input.SubmissionType, TypeBoth),
		MaxScore:         valueOr(input.MaxScore, DefaultMaxScore),
		DueAt:            input.DueAt,
		AllowLate:        valueOr(input.AllowLate, true),
		LateCutoffAt:     input.LateCutoffAt,
		MaxFileSizeBytes: maxFileSize,
	})
	if err != nil {
		return Detail{}, err
	}
	if settings.MaxFileSizeBytes > courseLimit {
		return Detail{}, apperr.Invalid("max_file_size_bytes", "exceeds the course upload limit")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Detail{}, fmt.Errorf("assignment.Create: %w", err)
	}

	var created Assignment
	err = s.store.InTx(ctx, func(q Querier) (txErr error) {
		created.Activity, txErr = q.CreateActivity(ctx, Activity{
			ID: id, CourseID: courseID, SectionID: sectionID, Kind: kindAssignment,
			Title: input.Title, Summary: input.Summary, IsVisible: input.IsVisible, CreatedBy: actorID,
		})
		if txErr != nil {
			return txErr
		}
		settings.ActivityID = created.Activity.ID
		created.Settings, txErr = q.CreateAssignment(ctx, settings)
		return txErr
	})
	if err != nil {
		return Detail{}, fmt.Errorf("assignment.Create: %w", err)
	}

	s.activities.AnnounceCreated(ctx, created.Activity, actorID)
	s.publish(ctx, AssignmentCreated{
		CourseID: courseID, ActivityID: created.Activity.ID, Title: created.Activity.Title,
		MaxScore: created.Settings.MaxScore, DueAt: created.Settings.DueAt,
		ActorID: actorID, OccurredAt: s.now().UTC(),
	})
	return Detail{Assignment: created}, nil
}

// Get returns an assignment with the user's own submission.
func (s *Service) Get(ctx context.Context, userID, assignmentID uuid.UUID) (Detail, error) {
	found, err := s.readable(ctx, userID, assignmentID)
	if err != nil {
		return Detail{}, fmt.Errorf("assignment.Get: %w", err)
	}
	detail, err := s.withMine(ctx, userID, found)
	if err != nil {
		return Detail{}, fmt.Errorf("assignment.Get: %w", err)
	}
	return detail, nil
}

func (s *Service) withMine(ctx context.Context, userID uuid.UUID, found Assignment) (Detail, error) {
	mine, err := previous(s.store.GetSubmissionByUser(ctx, found.Activity.ID, userID))
	if err != nil {
		return Detail{}, err
	}
	return Detail{Assignment: found, MySubmission: mine}, nil
}

// Update changes an assignment. The maximum score cannot drop below a score
// already given.
func (s *Service) Update(ctx context.Context, actorID, assignmentID uuid.UUID, changes Changes) (Detail, error) {
	current, err := s.privileged(ctx, actorID, assignmentID, CapActivityManage)
	if err != nil {
		return Detail{}, fmt.Errorf("assignment.Update: %w", err)
	}
	courseLimit, err := s.courseMaxUploadBytes(ctx, current.Activity.CourseID)
	if err != nil {
		return Detail{}, fmt.Errorf("assignment.Update: %w", err)
	}
	if changes.MaxFileSizeBytes != nil && *changes.MaxFileSizeBytes > courseLimit {
		return Detail{}, apperr.Invalid("max_file_size_bytes", "exceeds the course upload limit")
	}

	updated := Assignment{Activity: current.Activity}
	err = s.store.InTx(ctx, func(q Querier) (txErr error) {
		// The activity row is locked before the assignment row.
		if !changes.Activity.empty() {
			if updated.Activity, txErr = q.UpdateActivity(ctx, assignmentID, changes.Activity); txErr != nil {
				return txErr
			}
		}
		settings, txErr := q.LockAssignmentForUpdate(ctx, assignmentID)
		if txErr != nil {
			return txErr
		}
		apply(&settings.Instructions, changes.Instructions)
		apply(&settings.SubmissionType, changes.SubmissionType)
		apply(&settings.MaxScore, changes.MaxScore)
		apply(&settings.AllowLate, changes.AllowLate)
		apply(&settings.MaxFileSizeBytes, changes.MaxFileSizeBytes)
		if changes.DueAt.Set {
			settings.DueAt = changes.DueAt.Value
		}
		if changes.LateCutoffAt.Set {
			settings.LateCutoffAt = changes.LateCutoffAt.Value
		}
		if settings, txErr = normalizeSettings(settings); txErr != nil {
			return txErr
		}
		highest, txErr := q.HighestScore(ctx, assignmentID)
		if txErr != nil {
			return txErr
		}
		if settings.MaxScore < highest {
			return apperr.Invalid("max_score", "is lower than a score already given")
		}
		updated.Settings, txErr = q.UpdateAssignment(ctx, settings)
		return txErr
	})
	if err != nil {
		return Detail{}, fmt.Errorf("assignment.Update: %w", err)
	}

	if !changes.Activity.empty() {
		s.activities.AnnounceUpdated(ctx, updated.Activity, actorID)
	}
	detail, err := s.withMine(ctx, actorID, updated)
	if err != nil {
		return Detail{}, fmt.Errorf("assignment.Update: %w", err)
	}
	return detail, nil
}

// ---- helpers ----

// previous turns "no submission" into nil.
func previous(submission Submission, err error) (*Submission, error) {
	if errors.Is(err, apperr.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &submission, nil
}

// publish is called only after a successful commit. Failures are logged because
// the change itself already happened.
func (s *Service) publish(ctx context.Context, event eventbus.Event) {
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.ErrorContext(ctx, "publish event",
			slog.String("event", event.EventName()), slog.Any("error", err))
	}
}

func apply[T any](target, value *T) {
	if value != nil {
		*target = *value
	}
}

func valueOr[T any](value *T, fallback T) T {
	if value != nil {
		return *value
	}
	return fallback
}
