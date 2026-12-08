package api

// Adapters that give the assignment module what it needs from the activity,
// course and iam modules, so that none of them depends on another's types.

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/assignment"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func assignmentActivity(a activity.Activity) assignment.Activity {
	return assignment.Activity(a)
}

// AssignmentActivities adapts the activity service to assignment.Activities.
type AssignmentActivities struct {
	activities *activity.Service
}

var _ assignment.Activities = AssignmentActivities{}

// NewAssignmentActivities creates an AssignmentActivities.
func NewAssignmentActivities(activities *activity.Service) AssignmentActivities {
	return AssignmentActivities{activities: activities}
}

// Find implements assignment.Activities.
func (a AssignmentActivities) Find(ctx context.Context, activityID uuid.UUID) (assignment.Activity, error) {
	found, err := a.activities.Find(ctx, activityID)
	return assignmentActivity(found), err
}

// View implements assignment.Activities.
func (a AssignmentActivities) View(ctx context.Context, userID, activityID uuid.UUID) (assignment.Activity, error) {
	found, _, err := a.activities.View(ctx, userID, activityID)
	return assignmentActivity(found), err
}

// AuthorizeSection implements assignment.Activities.
func (a AssignmentActivities) AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error {
	return a.activities.AuthorizeSection(ctx, actorID, courseID, sectionID)
}

// AnnounceCreated implements assignment.Activities.
func (a AssignmentActivities) AnnounceCreated(ctx context.Context, created assignment.Activity, actorID uuid.UUID) {
	a.activities.AnnounceCreated(ctx, activity.Activity(created), actorID)
}

// AnnounceUpdated implements assignment.Activities.
func (a AssignmentActivities) AnnounceUpdated(ctx context.Context, updated assignment.Activity, actorID uuid.UUID) {
	a.activities.AnnounceUpdated(ctx, activity.Activity(updated), actorID)
}

// AssignmentActivityWriter adapts the activity repository to
// assignment.ActivityWriter.
type AssignmentActivityWriter struct {
	activities *activity.Repository
}

var _ assignment.ActivityWriter = AssignmentActivityWriter{}

// NewAssignmentActivityWriter creates an AssignmentActivityWriter.
func NewAssignmentActivityWriter(activities *activity.Repository) AssignmentActivityWriter {
	return AssignmentActivityWriter{activities: activities}
}

// CreateActivity implements assignment.ActivityWriter.
func (w AssignmentActivityWriter) CreateActivity(ctx context.Context, tx pgx.Tx, a assignment.Activity) (assignment.Activity, error) {
	created, err := w.activities.CreateInTx(ctx, tx, activity.Activity(a))
	return assignmentActivity(created), err
}

// UpdateActivity implements assignment.ActivityWriter.
func (w AssignmentActivityWriter) UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes assignment.ActivityChanges) (assignment.Activity, error) {
	updated, err := w.activities.UpdateInTx(ctx, tx, id, activity.Changes{
		Title: changes.Title, Summary: changes.Summary, IsVisible: changes.IsVisible,
	})
	return assignmentActivity(updated), err
}

// EnrollmentReader is the part of the course module the adapter needs.
type EnrollmentReader interface {
	GetEnrollmentByUser(ctx context.Context, courseID, userID uuid.UUID) (course.Enrollment, error)
}

// AssignmentEnrolments adapts course enrolments to assignment.Enrolments.
type AssignmentEnrolments struct {
	enrollments EnrollmentReader
}

var _ assignment.Enrolments = AssignmentEnrolments{}

// NewAssignmentEnrolments creates an AssignmentEnrolments.
func NewAssignmentEnrolments(enrollments EnrollmentReader) AssignmentEnrolments {
	return AssignmentEnrolments{enrollments: enrollments}
}

// ActivelyEnrolled implements assignment.Enrolments.
func (e AssignmentEnrolments) ActivelyEnrolled(ctx context.Context, courseID, userID uuid.UUID) (bool, error) {
	found, err := e.enrollments.GetEnrollmentByUser(ctx, courseID, userID)
	if errors.Is(err, apperr.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("api.ActivelyEnrolled: %w", err)
	}
	return found.Status == course.EnrollmentActive, nil
}

// AssignmentDirectory adapts iam accounts to assignment.Directory.
type AssignmentDirectory struct {
	users UserSummaries
}

var _ assignment.Directory = AssignmentDirectory{}

// NewAssignmentDirectory creates an AssignmentDirectory.
func NewAssignmentDirectory(users UserSummaries) AssignmentDirectory {
	return AssignmentDirectory{users: users}
}

// Participants implements assignment.Directory.
func (d AssignmentDirectory) Participants(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]assignment.Participant, error) {
	users, err := d.users.ListUserSummaries(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("api.Participants: %w", err)
	}
	participants := make(map[uuid.UUID]assignment.Participant, len(users))
	for _, user := range users {
		participants[user.ID] = assignment.Participant{
			ID: user.ID, Username: user.Username, FullName: user.FullName, Email: user.Email,
		}
	}
	return participants, nil
}
