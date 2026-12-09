package api

// Adapters that give the gradebook module what it needs from the course,
// activity and iam modules, so that none of them depends on another's types.

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/gradebook"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// GradebookCourses adapts the course module to gradebook.Courses.
type GradebookCourses struct {
	courses CourseGetter
}

var _ gradebook.Courses = GradebookCourses{}

// NewGradebookCourses creates a GradebookCourses.
func NewGradebookCourses(courses CourseGetter) GradebookCourses {
	return GradebookCourses{courses: courses}
}

// Find implements gradebook.Courses.
func (c GradebookCourses) Find(ctx context.Context, courseID uuid.UUID) (gradebook.Course, error) {
	found, err := c.courses.GetCourse(ctx, courseID)
	if err != nil {
		return gradebook.Course{}, fmt.Errorf("api.Find: %w", err)
	}
	return gradebook.Course{ID: found.ID, Code: found.Code, Title: found.Title}, nil
}

// StudentLister is the part of the course module GradebookRoster needs besides
// EnrollmentReader.
type StudentLister interface {
	ListActiveStudentIDs(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error)
}

// RosterReader is what GradebookRoster reads enrolments with.
type RosterReader interface {
	EnrollmentReader
	StudentLister
}

// GradebookRoster adapts course enrolments to gradebook.Roster. Like
// Enrolments, only active enrolments count.
type GradebookRoster struct {
	enrollments RosterReader
}

var _ gradebook.Roster = GradebookRoster{}

// NewGradebookRoster creates a GradebookRoster.
func NewGradebookRoster(enrollments RosterReader) GradebookRoster {
	return GradebookRoster{enrollments: enrollments}
}

// ActiveStudents implements gradebook.Roster.
func (r GradebookRoster) ActiveStudents(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := r.enrollments.ListActiveStudentIDs(ctx, courseID)
	if err != nil {
		return nil, fmt.Errorf("api.ActiveStudents: %w", err)
	}
	return ids, nil
}

// IsActiveStudent implements gradebook.Roster.
func (r GradebookRoster) IsActiveStudent(ctx context.Context, courseID, userID uuid.UUID) (bool, error) {
	found, err := r.enrollment(ctx, courseID, userID)
	if err != nil || found == nil {
		return false, err
	}
	return found.Status == course.EnrollmentActive && found.RoleSlug == course.RoleStudent, nil
}

// ActivelyEnrolled implements gradebook.Roster.
func (r GradebookRoster) ActivelyEnrolled(ctx context.Context, courseID, userID uuid.UUID) (bool, error) {
	return NewEnrolments(r.enrollments).ActivelyEnrolled(ctx, courseID, userID)
}

// enrollment is nil when the user is not enrolled.
func (r GradebookRoster) enrollment(ctx context.Context, courseID, userID uuid.UUID) (*course.Enrollment, error) {
	found, err := r.enrollments.GetEnrollmentByUser(ctx, courseID, userID)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("api.enrollment: %w", err)
	}
	return &found, nil
}

// GradebookDirectory adapts iam accounts to gradebook.Directory.
type GradebookDirectory struct {
	users UserSummaries
}

var _ gradebook.Directory = GradebookDirectory{}

// NewGradebookDirectory creates a GradebookDirectory.
func NewGradebookDirectory(users UserSummaries) GradebookDirectory {
	return GradebookDirectory{users: users}
}

// Participants implements gradebook.Directory.
func (d GradebookDirectory) Participants(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]gradebook.Participant, error) {
	users, err := d.users.ListUserSummaries(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("api.Participants: %w", err)
	}
	participants := make(map[uuid.UUID]gradebook.Participant, len(users))
	for _, user := range users {
		participants[user.ID] = gradebook.Participant{
			ID: user.ID, Username: user.Username, FullName: user.FullName, Email: user.Email,
		}
	}
	return participants, nil
}

// ActivityFinder is the part of the activity module GradebookActivities needs.
type ActivityFinder interface {
	Find(ctx context.Context, activityID uuid.UUID) (activity.Activity, error)
}

// GradebookActivities adapts the activity module to gradebook.Activities.
type GradebookActivities struct {
	activities ActivityFinder
}

var _ gradebook.Activities = GradebookActivities{}

// NewGradebookActivities creates a GradebookActivities.
func NewGradebookActivities(activities ActivityFinder) GradebookActivities {
	return GradebookActivities{activities: activities}
}

// Live implements gradebook.Activities.
func (a GradebookActivities) Live(ctx context.Context, activityID uuid.UUID) (bool, error) {
	_, err := a.activities.Find(ctx, activityID)
	if errors.Is(err, apperr.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("api.Live: %w", err)
	}
	return true, nil
}
