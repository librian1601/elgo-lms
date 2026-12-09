package course

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// EnrollmentChanges is the input of UpdateEnrollment; nil fields are unchanged.
type EnrollmentChanges struct {
	RoleSlug *string
	Status   *string
}

// ListEnrollments returns one page of participants and their total number.
func (s *Service) ListEnrollments(ctx context.Context, actorID, courseID uuid.UUID, limit, offset int) ([]EnrollmentDetail, int64, error) {
	if _, err := s.courseFor(ctx, actorID, courseID, CapCourseEnrollManage, CapCourseEdit); err != nil {
		return nil, 0, fmt.Errorf("course.ListEnrollments: %w", err)
	}
	page, err := newPage(limit, offset)
	if err != nil {
		return nil, 0, err
	}
	enrollments, total, err := s.store.ListEnrollments(ctx, courseID, page)
	if err != nil {
		return nil, 0, fmt.Errorf("course.ListEnrollments: %w", err)
	}
	details, err := s.withUsers(ctx, enrollments...)
	if err != nil {
		return nil, 0, fmt.Errorf("course.ListEnrollments: %w", err)
	}
	return details, total, nil
}

// withUsers looks the participants up in one batch.
func (s *Service) withUsers(ctx context.Context, enrollments ...Enrollment) ([]EnrollmentDetail, error) {
	details := make([]EnrollmentDetail, len(enrollments))
	if len(enrollments) == 0 {
		return details, nil
	}
	ids := make([]uuid.UUID, len(enrollments))
	for i, enrollment := range enrollments {
		ids[i] = enrollment.UserID
	}
	users, err := s.directory.Participants(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i, enrollment := range enrollments {
		details[i] = EnrollmentDetail{Enrollment: enrollment}
		if user, ok := users[enrollment.UserID]; ok {
			details[i].User = &user
		}
	}
	return details, nil
}

// CreateEnrollment enrols another user. It is not limited by max_students: the
// limit protects against self enrolment, not against the course staff.
func (s *Service) CreateEnrollment(ctx context.Context, actorID, courseID, userID uuid.UUID, roleSlug string) (EnrollmentDetail, error) {
	if _, err := s.courseFor(ctx, actorID, courseID, CapCourseEnrollManage); err != nil {
		return EnrollmentDetail{}, fmt.Errorf("course.CreateEnrollment: %w", err)
	}
	if roleSlug == "" {
		roleSlug = RoleStudent
	}
	if err := validRole(roleSlug); err != nil {
		return EnrollmentDetail{}, err
	}
	users, err := s.directory.Participants(ctx, []uuid.UUID{userID})
	if err != nil {
		return EnrollmentDetail{}, fmt.Errorf("course.CreateEnrollment: %w", err)
	}
	user, ok := users[userID]
	if !ok || !user.IsActive {
		return EnrollmentDetail{}, apperr.Invalid("user_id", "unknown or inactive user")
	}
	enrollment, err := newEnrollment(courseID, userID, actorID, roleSlug, MethodManual)
	if err != nil {
		return EnrollmentDetail{}, fmt.Errorf("course.CreateEnrollment: %w", err)
	}

	err = s.store.InTx(ctx, func(q Querier) error {
		if _, lockErr := q.LockCourse(ctx, courseID); lockErr != nil {
			return lockErr
		}
		enrollment, err = enrol(ctx, q, enrollment)
		return err
	})
	if err != nil {
		return EnrollmentDetail{}, fmt.Errorf("course.CreateEnrollment: %w", err)
	}

	s.invalidate(ctx, userID)
	s.publish(ctx, UserEnrolled{s.enrolmentChange(enrollment, actorID)})
	return EnrollmentDetail{Enrollment: enrollment, User: &user}, nil
}

// SelfEnrol enrols the caller as a student of a published course that allows it.
func (s *Service) SelfEnrol(ctx context.Context, userID, courseID uuid.UUID, key string) (EnrollmentDetail, error) {
	// Reject without taking the row lock, so that guessing keys cannot stall
	// the course.
	course, err := s.store.GetCourse(ctx, courseID)
	if err != nil {
		return EnrollmentDetail{}, fmt.Errorf("course.SelfEnrol: %w", err)
	}
	if err = checkSelfEnrol(course, key); err != nil {
		return EnrollmentDetail{}, fmt.Errorf("course.SelfEnrol: %w", err)
	}
	enrollment, err := newEnrollment(courseID, userID, userID, RoleStudent, MethodSelfEnrolKey)
	if err != nil {
		return EnrollmentDetail{}, fmt.Errorf("course.SelfEnrol: %w", err)
	}

	err = s.store.InTx(ctx, func(q Querier) (txErr error) {
		// The lock makes counting the seats and taking one a single step.
		course, txErr := q.LockCourse(ctx, courseID)
		if txErr != nil {
			return txErr
		}
		// The settings may have changed since the first check.
		if txErr = checkSelfEnrol(course, key); txErr != nil {
			return txErr
		}
		if txErr = ensureNotEnrolled(ctx, q, courseID, userID); txErr != nil {
			return txErr
		}
		if course.MaxStudents != nil {
			taken, countErr := q.CountOccupiedSeats(ctx, courseID)
			if countErr != nil {
				return countErr
			}
			if taken >= int64(*course.MaxStudents) {
				return apperr.Conflict(CodeCourseFull, "the course has no free places left")
			}
		}
		enrollment, txErr = enrol(ctx, q, enrollment)
		return txErr
	})
	if err != nil {
		return EnrollmentDetail{}, fmt.Errorf("course.SelfEnrol: %w", err)
	}

	s.invalidate(ctx, userID)
	s.publish(ctx, UserEnrolled{s.enrolmentChange(enrollment, userID)})
	// The enrolment is committed, so a failed lookup must not report failure.
	details, err := s.withUsers(ctx, enrollment)
	if err != nil {
		s.logger.WarnContext(ctx, "look up participant", slog.Any("error", err))
		return EnrollmentDetail{Enrollment: enrollment}, nil
	}
	return details[0], nil
}

func checkSelfEnrol(course Course, key string) error {
	if course.Status != StatusPublished || !course.SelfEnrolEnabled {
		return fmt.Errorf("self enrolment is closed: %w", apperr.ErrForbidden)
	}
	// Stored keys are trimmed, so a pasted key with stray spaces still matches.
	if course.EnrollmentKey != nil && !keyMatches(*course.EnrollmentKey, strings.TrimSpace(key)) {
		return apperr.Invalid("enrollment_key", "is incorrect")
	}
	return nil
}

// keyMatches compares digests, so that the time taken reveals neither the
// content nor the length of the key.
func keyMatches(want, got string) bool {
	wantSum := sha256.Sum256([]byte(want))
	gotSum := sha256.Sum256([]byte(got))
	return subtle.ConstantTimeCompare(wantSum[:], gotSum[:]) == 1
}

// ensureNotEnrolled also keeps a suspended user from re-enrolling themselves.
func ensureNotEnrolled(ctx context.Context, q Querier, courseID, userID uuid.UUID) error {
	_, err := q.GetEnrollmentByUser(ctx, courseID, userID)
	if err == nil {
		return apperr.Conflict(CodeAlreadyEnrolled, "you already have an enrolment in this course")
	}
	if errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	return err
}

func newEnrollment(courseID, userID, actorID uuid.UUID, roleSlug, method string) (Enrollment, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return Enrollment{}, err
	}
	return Enrollment{
		ID: id, CourseID: courseID, UserID: userID, RoleSlug: roleSlug,
		Status: EnrollmentActive, EnrolMethod: method, EnrolledBy: &actorID,
	}, nil
}

// enrol stores the enrolment and grants its course role. Call it inside a
// transaction. A second enrolment of the same user is an apperr.ErrConflict.
func enrol(ctx context.Context, q Querier, enrollment Enrollment) (Enrollment, error) {
	created, err := q.CreateEnrollment(ctx, enrollment)
	if err != nil {
		return Enrollment{}, err
	}
	if err := q.GrantCourseRole(ctx, created.UserID, created.CourseID, created.RoleSlug); err != nil {
		return Enrollment{}, err
	}
	return created, nil
}

// UpdateEnrollment changes the role or status and keeps the course role in step.
func (s *Service) UpdateEnrollment(ctx context.Context, actorID, courseID, enrollmentID uuid.UUID, changes EnrollmentChanges) (EnrollmentDetail, error) {
	if _, err := s.courseFor(ctx, actorID, courseID, CapCourseEnrollManage); err != nil {
		return EnrollmentDetail{}, fmt.Errorf("course.UpdateEnrollment: %w", err)
	}
	if changes.RoleSlug != nil {
		if err := validRole(*changes.RoleSlug); err != nil {
			return EnrollmentDetail{}, err
		}
	}
	if changes.Status != nil {
		if err := validEnrollmentStatus(*changes.Status); err != nil {
			return EnrollmentDetail{}, err
		}
	}

	var updated Enrollment
	err := s.store.InTx(ctx, func(q Querier) error {
		if _, err := q.LockCourse(ctx, courseID); err != nil {
			return err
		}
		enrollment, err := q.GetEnrollment(ctx, courseID, enrollmentID)
		if err != nil {
			return err
		}
		before := enrollment.grantedRole()
		apply(&enrollment.RoleSlug, changes.RoleSlug)
		apply(&enrollment.Status, changes.Status)
		if updated, err = q.UpdateEnrollment(ctx, enrollment); err != nil {
			return err
		}
		after := updated.grantedRole()
		if before == after {
			return nil
		}
		if before != "" {
			if err := q.RevokeCourseRole(ctx, updated.UserID, courseID, before); err != nil {
				return err
			}
		}
		if after != "" {
			return q.GrantCourseRole(ctx, updated.UserID, courseID, after)
		}
		return nil
	})
	if err != nil {
		return EnrollmentDetail{}, fmt.Errorf("course.UpdateEnrollment: %w", err)
	}

	s.invalidate(ctx, updated.UserID)
	details, err := s.withUsers(ctx, updated)
	if err != nil {
		s.logger.WarnContext(ctx, "look up participant", slog.Any("error", err))
		return EnrollmentDetail{Enrollment: updated}, nil
	}
	return details[0], nil
}

// DeleteEnrollment unenrols a user and takes the course role away.
func (s *Service) DeleteEnrollment(ctx context.Context, actorID, courseID, enrollmentID uuid.UUID) error {
	if _, err := s.courseFor(ctx, actorID, courseID, CapCourseEnrollManage); err != nil {
		return fmt.Errorf("course.DeleteEnrollment: %w", err)
	}
	var removed Enrollment
	err := s.store.InTx(ctx, func(q Querier) error {
		if _, err := q.LockCourse(ctx, courseID); err != nil {
			return err
		}
		enrollment, err := q.GetEnrollment(ctx, courseID, enrollmentID)
		if err != nil {
			return err
		}
		removed = enrollment
		if err := q.DeleteEnrollment(ctx, courseID, enrollmentID); err != nil {
			return err
		}
		if role := enrollment.grantedRole(); role != "" {
			return q.RevokeCourseRole(ctx, enrollment.UserID, courseID, role)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("course.DeleteEnrollment: %w", err)
	}

	s.invalidate(ctx, removed.UserID)
	s.publish(ctx, UserUnenrolled{s.enrolmentChange(removed, actorID)})
	return nil
}

func (s *Service) enrolmentChange(e Enrollment, actorID uuid.UUID) EnrolmentChange {
	return EnrolmentChange{
		EnrollmentID: e.ID, CourseID: e.CourseID, UserID: e.UserID, RoleSlug: e.RoleSlug,
		EnrolMethod: e.EnrolMethod, ActorID: actorID, OccurredAt: s.now().UTC(),
	}
}
