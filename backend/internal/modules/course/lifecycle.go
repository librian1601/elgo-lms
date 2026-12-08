package course

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// NewCourse is the input of CreateCourse.
type NewCourse struct {
	CategoryID       uuid.UUID
	Code             string
	Title            string
	ShortName        string
	Summary          string
	Visibility       string // empty means public
	SelfEnrolEnabled bool
	EnrollmentKey    *string
	MaxStudents      *int
}

// CourseChanges is the input of UpdateCourse; nil fields are left unchanged.
type CourseChanges struct {
	CategoryID       *uuid.UUID
	Code             *string
	Title            *string
	ShortName        *string
	Summary          *string
	Visibility       *string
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

// CreateCourse creates a draft and enrols its creator as the teacher.
func (s *Service) CreateCourse(ctx context.Context, actorID uuid.UUID, input NewCourse) (Course, error) {
	maxStudents, err := seatLimit(input.MaxStudents)
	if err != nil {
		return Course{}, err
	}
	if input.Visibility == "" {
		input.Visibility = VisibilityPublic
	}
	course, err := normalizeCourse(Course{
		CategoryID: input.CategoryID, Code: input.Code, Title: input.Title, ShortName: input.ShortName,
		Summary: input.Summary, Status: StatusDraft, Visibility: input.Visibility,
		SelfEnrolEnabled: input.SelfEnrolEnabled, EnrollmentKey: input.EnrollmentKey,
		MaxStudents: maxStudents, CreatedBy: actorID,
	})
	if err != nil {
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
		teacher, err = enrol(ctx, q, teacher)
		return err
	})
	if err != nil {
		return Course{}, fmt.Errorf("course.CreateCourse: %w", err)
	}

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
		apply(&course.Title, changes.Title)
		apply(&course.ShortName, changes.ShortName)
		apply(&course.Summary, changes.Summary)
		apply(&course.Visibility, changes.Visibility)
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
		return txErr
	})
	if err != nil {
		return Course{}, fmt.Errorf("course.UpdateCourse: %w", err)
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
			return nil
		}
		course.Status = status
		changed = true
		result, err = q.UpdateCourse(ctx, course)
		return err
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
