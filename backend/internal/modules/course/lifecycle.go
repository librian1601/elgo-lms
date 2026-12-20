package course

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// NewCourse is the input of CreateCourse. Nil optional fields fall back to
// safe course defaults.
type NewCourse struct {
	CategoryID               uuid.UUID
	Code                     string
	IDNumber                 *string
	Title                    string
	ShortName                string
	Summary                  string
	Visibility               string // empty means public
	Visible                  *bool  // nil means true
	StartDate                *time.Time
	EndDate                  *time.Time
	CourseFormat             string // empty means topics
	HiddenSections           string // empty means collapsed
	CourseLayout             string // empty means all_sections
	ForceLanguage            string // empty means none
	AnnouncementsCount       *int   // nil means DefaultAnnouncementsCount (5)
	ShowGrades               *bool  // nil means true
	ShowActivityDates        *bool  // nil means true
	MaxUploadBytes           *int64 // nil means SiteMaxUploadBytes (25 MiB)
	CompletionEnabled        *bool  // nil means false
	ShowCompletionConditions *bool  // nil means true
	GroupMode                string // empty means none
	ForceGroupMode           *bool  // nil means false
	Tags                     []string
	SelfEnrolEnabled         bool
	EnrollmentKey            *string
	MaxStudents              *int
}

// CourseChanges is the input of UpdateCourse; nil fields are left unchanged.
type CourseChanges struct {
	CategoryID *uuid.UUID
	Code       *string
	// SetIDNumber replaces id_number; a nil or blank IDNumber clears it.
	SetIDNumber bool
	IDNumber    *string
	Title       *string
	ShortName   *string
	Summary     *string
	Visibility  *string
	Visible     *bool
	// SetStartDate / SetEndDate replace the timestamps; nil clears them.
	SetStartDate             bool
	StartDate                *time.Time
	SetEndDate               bool
	EndDate                  *time.Time
	CourseFormat             *string
	HiddenSections           *string
	CourseLayout             *string
	ForceLanguage            *string
	AnnouncementsCount       *int
	ShowGrades               *bool
	ShowActivityDates        *bool
	MaxUploadBytes           *int64
	CompletionEnabled        *bool
	ShowCompletionConditions *bool
	GroupMode                *string
	ForceGroupMode           *bool
	// SetTags replaces the course's tags with Tags (empty clears them).
	SetTags          bool
	Tags             []string
	SelfEnrolEnabled *bool
	// SetEnrollmentKey replaces the key; a nil EnrollmentKey removes it.
	SetEnrollmentKey bool
	EnrollmentKey    *string
	// SetMaxStudents replaces the limit; a nil MaxStudents removes it.
	SetMaxStudents bool
	MaxStudents    *int
}

func seatLimit(value *int) (*int32, error) {
	if value == nil {
		return nil, nil
	}
	limit, err := int32Value("max_students", *value, 1)
	if err != nil {
		return nil, err
	}
	return &limit, nil
}

func announcementsCountValue(value *int, fallback int32) (int32, error) {
	if value == nil {
		return fallback, nil
	}
	if *value < 0 || *value > int(MaxAnnouncementsCount) {
		return 0, apperr.Invalid("announcements_count", "must be between 0 and 10")
	}
	return int32(*value), nil // #nosec G115 -- range checked above
}

func boolOr(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}

func stringOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func int64Or(value *int64, fallback int64) int64 {
	if value == nil {
		return fallback
	}
	return *value
}

// CreateCourse creates a draft and enrols its creator as the teacher.
func (s *Service) CreateCourse(ctx context.Context, actorID uuid.UUID, input NewCourse) (Course, error) {
	maxStudents, err := seatLimit(input.MaxStudents)
	if err != nil {
		return Course{}, err
	}
	announcementsCount, err := announcementsCountValue(input.AnnouncementsCount, DefaultAnnouncementsCount)
	if err != nil {
		return Course{}, err
	}
	tags, err := normalizeCourseTags(input.Tags)
	if err != nil {
		return Course{}, err
	}
	course, err := normalizeCourse(Course{
		CategoryID:               input.CategoryID,
		Code:                     input.Code,
		IDNumber:                 input.IDNumber,
		Title:                    input.Title,
		ShortName:                input.ShortName,
		Summary:                  input.Summary,
		Status:                   StatusDraft,
		Visibility:               stringOr(input.Visibility, VisibilityPublic),
		Visible:                  boolOr(input.Visible, true),
		StartDate:                input.StartDate,
		EndDate:                  input.EndDate,
		CourseFormat:             stringOr(input.CourseFormat, FormatTopics),
		HiddenSections:           stringOr(input.HiddenSections, HiddenSectionsCollapsed),
		CourseLayout:             stringOr(input.CourseLayout, LayoutAllSections),
		ForceLanguage:            input.ForceLanguage,
		AnnouncementsCount:       announcementsCount,
		ShowGrades:               boolOr(input.ShowGrades, true),
		ShowActivityDates:        boolOr(input.ShowActivityDates, true),
		MaxUploadBytes:           int64Or(input.MaxUploadBytes, SiteMaxUploadBytes),
		CompletionEnabled:        boolOr(input.CompletionEnabled, false),
		ShowCompletionConditions: boolOr(input.ShowCompletionConditions, true),
		GroupMode:                stringOr(input.GroupMode, GroupModeNone),
		ForceGroupMode:           boolOr(input.ForceGroupMode, false),
		SelfEnrolEnabled:         input.SelfEnrolEnabled,
		EnrollmentKey:            input.EnrollmentKey,
		MaxStudents:              maxStudents,
		CreatedBy:                actorID,
	})
	if err != nil {
		return Course{}, err
	}
	if err = s.validateForceLanguage(ctx, course.ForceLanguage); err != nil {
		return Course{}, err
	}
	if course.CategoryID == uuid.Nil {
		return Course{}, apperr.Invalid("category_id", "unknown category")
	}
	if err = s.requireInCategory(ctx, actorID, &course.CategoryID, CapCourseCreate); err != nil {
		return Course{}, fmt.Errorf("course.CreateCourse: %w", err)
	}
	if course.ID, err = uuid.NewV7(); err != nil {
		return Course{}, fmt.Errorf("course.CreateCourse: %w", err)
	}
	teacher, err := newEnrollment(course.ID, actorID, actorID, RoleTeacher, MethodManual)
	if err != nil {
		return Course{}, fmt.Errorf("course.CreateCourse: %w", err)
	}

	err = s.store.InTx(ctx, func(q Querier) error {
		if lockErr := lockTargetCategory(ctx, q, course.CategoryID); lockErr != nil {
			return lockErr
		}
		if course, err = q.CreateCourse(ctx, course); err != nil {
			return err
		}
		if len(tags) > 0 {
			if err = q.ReplaceCourseTags(ctx, course.ID, tags); err != nil {
				return err
			}
		}
		teacher, err = enrol(ctx, q, teacher)
		return err
	})
	if err != nil {
		return Course{}, fmt.Errorf("course.CreateCourse: %w", err)
	}
	course.Tags = tags

	s.invalidate(ctx, actorID)
	s.publish(ctx, CourseCreated{
		CourseID: course.ID, CategoryID: course.CategoryID, Code: course.Code, Title: course.Title,
		ActorID: actorID, OccurredAt: s.now().UTC(),
	})
	s.publish(ctx, UserEnrolled{s.enrolmentChange(teacher, actorID)})
	return course, nil
}

// lockTargetCategory holds the category a course is placed in until commit.
func lockTargetCategory(ctx context.Context, q Querier, categoryID uuid.UUID) error {
	_, err := q.LockCategoryForShare(ctx, categoryID)
	if errors.Is(err, apperr.ErrNotFound) {
		return apperr.Invalid("category_id", "unknown category")
	}
	return err
}

// UpdateCourse changes a course. Moving it to another category also needs
// course:create there.
func (s *Service) UpdateCourse(ctx context.Context, actorID, courseID uuid.UUID, changes CourseChanges) (Course, error) {
	current, err := s.courseFor(ctx, actorID, courseID, CapCourseEdit)
	if err != nil {
		return Course{}, fmt.Errorf("course.UpdateCourse: %w", err)
	}
	moving := changes.CategoryID != nil && *changes.CategoryID != current.CategoryID
	if moving {
		if *changes.CategoryID == uuid.Nil {
			return Course{}, apperr.Invalid("category_id", "unknown category")
		}
		if err = s.requireInCategory(ctx, actorID, changes.CategoryID, CapCourseCreate); err != nil {
			return Course{}, fmt.Errorf("course.UpdateCourse: %w", err)
		}
	}
	maxStudents, err := seatLimit(changes.MaxStudents)
	if err != nil {
		return Course{}, err
	}
	var nextAnnouncementsCount *int32
	if changes.AnnouncementsCount != nil {
		v, countErr := announcementsCountValue(changes.AnnouncementsCount, 0)
		if countErr != nil {
			return Course{}, countErr
		}
		nextAnnouncementsCount = &v
	}
	var normalizedTags []string
	if changes.SetTags {
		if normalizedTags, err = normalizeCourseTags(changes.Tags); err != nil {
			return Course{}, err
		}
	}
	if changes.ForceLanguage != nil {
		if err = s.validateForceLanguage(ctx, *changes.ForceLanguage); err != nil {
			return Course{}, err
		}
	}

	var updated Course
	err = s.store.InTx(ctx, func(q Querier) (txErr error) {
		course, txErr := q.LockCourse(ctx, courseID)
		if txErr != nil {
			return txErr
		}
		if moving {
			// The permission checks assumed this category.
			if course.CategoryID != current.CategoryID {
				return fmt.Errorf("course was moved concurrently: %w", apperr.ErrConflict)
			}
			if txErr = lockTargetCategory(ctx, q, *changes.CategoryID); txErr != nil {
				return txErr
			}
			course.CategoryID = *changes.CategoryID
		}
		apply(&course.Code, changes.Code)
		if changes.SetIDNumber {
			course.IDNumber = changes.IDNumber
		}
		apply(&course.Title, changes.Title)
		apply(&course.ShortName, changes.ShortName)
		apply(&course.Summary, changes.Summary)
		apply(&course.Visibility, changes.Visibility)
		apply(&course.Visible, changes.Visible)
		if changes.SetStartDate {
			course.StartDate = changes.StartDate
		}
		if changes.SetEndDate {
			course.EndDate = changes.EndDate
		}
		apply(&course.CourseFormat, changes.CourseFormat)
		apply(&course.HiddenSections, changes.HiddenSections)
		apply(&course.CourseLayout, changes.CourseLayout)
		apply(&course.ForceLanguage, changes.ForceLanguage)
		apply(&course.AnnouncementsCount, nextAnnouncementsCount)
		apply(&course.ShowGrades, changes.ShowGrades)
		apply(&course.ShowActivityDates, changes.ShowActivityDates)
		apply(&course.MaxUploadBytes, changes.MaxUploadBytes)
		apply(&course.CompletionEnabled, changes.CompletionEnabled)
		apply(&course.ShowCompletionConditions, changes.ShowCompletionConditions)
		apply(&course.GroupMode, changes.GroupMode)
		apply(&course.ForceGroupMode, changes.ForceGroupMode)
		apply(&course.SelfEnrolEnabled, changes.SelfEnrolEnabled)
		if changes.SetEnrollmentKey {
			course.EnrollmentKey = changes.EnrollmentKey
		}
		if changes.SetMaxStudents {
			course.MaxStudents = maxStudents
		}
		if course, txErr = normalizeCourse(course); txErr != nil {
			return txErr
		}
		updated, txErr = q.UpdateCourse(ctx, course)
		if txErr != nil {
			return txErr
		}
		if changes.SetTags {
			if txErr = q.ReplaceCourseTags(ctx, courseID, normalizedTags); txErr != nil {
				return txErr
			}
			updated.Tags = normalizedTags
		} else {
			tags, tagErr := q.ListCourseTags(ctx, courseID)
			if tagErr != nil {
				return tagErr
			}
			updated.Tags = tags
		}
		return nil
	})
	if err != nil {
		return Course{}, fmt.Errorf("course.UpdateCourse: %w", err)
	}
	if updated.Tags == nil {
		updated.Tags = []string{}
	}
	return updated, nil
}

// PublishCourse makes a course published.
func (s *Service) PublishCourse(ctx context.Context, actorID, courseID uuid.UUID) (Course, error) {
	course, changed, err := s.setStatus(ctx, actorID, courseID, StatusPublished)
	if err != nil {
		return Course{}, fmt.Errorf("course.PublishCourse: %w", err)
	}
	if changed {
		s.publish(ctx, CoursePublished{s.statusChange(course, actorID)})
	}
	return course, nil
}

// ArchiveCourse makes a course archived.
func (s *Service) ArchiveCourse(ctx context.Context, actorID, courseID uuid.UUID) (Course, error) {
	course, changed, err := s.setStatus(ctx, actorID, courseID, StatusArchived)
	if err != nil {
		return Course{}, fmt.Errorf("course.ArchiveCourse: %w", err)
	}
	if changed {
		s.publish(ctx, CourseArchived{s.statusChange(course, actorID)})
	}
	return course, nil
}

// setStatus reports whether the state changed, so that repeating a request does
// not repeat its event.
func (s *Service) setStatus(ctx context.Context, actorID, courseID uuid.UUID, status string) (Course, bool, error) {
	var result Course
	var changed bool
	err := s.editCourse(ctx, actorID, courseID, func(q Querier, course Course) (err error) {
		if course.Status == status {
			result = course
		} else {
			course.Status = status
			changed = true
			if result, err = q.UpdateCourse(ctx, course); err != nil {
				return err
			}
		}
		tags, tagErr := q.ListCourseTags(ctx, courseID)
		if tagErr != nil {
			return tagErr
		}
		if tags == nil {
			tags = []string{}
		}
		result.Tags = tags
		return nil
	})
	return result, changed, err
}

func (s *Service) statusChange(course Course, actorID uuid.UUID) StatusChange {
	return StatusChange{
		CourseID: course.ID, CategoryID: course.CategoryID, ActorID: actorID, OccurredAt: s.now().UTC(),
	}
}

// DeleteCourse soft deletes a course.
func (s *Service) DeleteCourse(ctx context.Context, actorID, courseID uuid.UUID) error {
	if _, err := s.courseFor(ctx, actorID, courseID, CapCourseDelete); err != nil {
		return fmt.Errorf("course.DeleteCourse: %w", err)
	}
	if err := s.store.SoftDeleteCourse(ctx, courseID); err != nil {
		return fmt.Errorf("course.DeleteCourse: %w", err)
	}
	return nil
}

// editCourse runs fn with the course locked, for callers with course:edit.
func (s *Service) editCourse(ctx context.Context, actorID, courseID uuid.UUID, fn func(Querier, Course) error) error {
	if _, err := s.courseFor(ctx, actorID, courseID, CapCourseEdit); err != nil {
		return err
	}
	return s.store.InTx(ctx, func(q Querier) error {
		course, err := q.LockCourse(ctx, courseID)
		if err != nil {
			return err
		}
		return fn(q, course)
	})
}
