package api

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/assignment"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// EnrollmentReader is the part of the course module Enrolments needs.
type EnrollmentReader interface {
	GetEnrollmentByUser(ctx context.Context, courseID, userID uuid.UUID) (course.Enrollment, error)
}

// Enrolments adapts course enrolments to the Enrolments interfaces of the
// modules whose activities only enrolled students take part in, so that every
// one of them applies the same rule.
type Enrolments struct {
	enrollments EnrollmentReader
}

var (
	_ assignment.Enrolments = Enrolments{}
	_ quiz.Enrolments       = Enrolments{}
)

// NewEnrolments creates an Enrolments.
func NewEnrolments(enrollments EnrollmentReader) Enrolments {
	return Enrolments{enrollments: enrollments}
}

// ActivelyEnrolled reports whether the user has an active enrolment in the
// course. Suspended and completed enrolments do not count.
func (e Enrolments) ActivelyEnrolled(ctx context.Context, courseID, userID uuid.UUID) (bool, error) {
	found, err := e.enrollments.GetEnrollmentByUser(ctx, courseID, userID)
	if errors.Is(err, apperr.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("api.ActivelyEnrolled: %w", err)
	}
	return found.Status == course.EnrollmentActive, nil
}
