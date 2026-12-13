package api

// Adapters that give the attendance module what it needs from the activity,
// course and iam modules, so that none of them depends on another's types.

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/attendance"
)

// AttendanceActivities adapts the activity service to attendance.Activities.
type AttendanceActivities struct {
	activities *activity.Service
}

var _ attendance.Activities = AttendanceActivities{}

// NewAttendanceActivities creates an AttendanceActivities.
func NewAttendanceActivities(activities *activity.Service) AttendanceActivities {
	return AttendanceActivities{activities: activities}
}

// View implements attendance.Activities.
func (a AttendanceActivities) View(ctx context.Context, userID, activityID uuid.UUID) (attendance.Activity, bool, error) {
	found, manage, err := a.activities.View(ctx, userID, activityID)
	return attendance.Activity(found), manage, err
}

// AuthorizeSection implements attendance.Activities.
func (a AttendanceActivities) AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error {
	return a.activities.AuthorizeSection(ctx, actorID, courseID, sectionID)
}

// AnnounceCreated implements attendance.Activities.
func (a AttendanceActivities) AnnounceCreated(ctx context.Context, created attendance.Activity, actorID uuid.UUID) {
	a.activities.AnnounceCreated(ctx, activity.Activity(created), actorID)
}

// AnnounceUpdated implements attendance.Activities.
func (a AttendanceActivities) AnnounceUpdated(ctx context.Context, updated attendance.Activity, actorID uuid.UUID) {
	a.activities.AnnounceUpdated(ctx, activity.Activity(updated), actorID)
}

// AttendanceActivityWriter adapts the activity repository to
// attendance.ActivityWriter.
type AttendanceActivityWriter struct {
	activities *activity.Repository
}

var _ attendance.ActivityWriter = AttendanceActivityWriter{}

// NewAttendanceActivityWriter creates an AttendanceActivityWriter.
func NewAttendanceActivityWriter(activities *activity.Repository) AttendanceActivityWriter {
	return AttendanceActivityWriter{activities: activities}
}

// CreateActivity implements attendance.ActivityWriter.
func (w AttendanceActivityWriter) CreateActivity(ctx context.Context, tx pgx.Tx, a attendance.Activity) (attendance.Activity, error) {
	created, err := w.activities.CreateInTx(ctx, tx, activity.Activity(a))
	return attendance.Activity(created), err
}

// UpdateActivity implements attendance.ActivityWriter.
func (w AttendanceActivityWriter) UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes attendance.ActivityChanges) (attendance.Activity, error) {
	updated, err := w.activities.UpdateInTx(ctx, tx, id, activity.Changes{
		Title: changes.Title, Summary: changes.Summary, IsVisible: changes.IsVisible,
	})
	return attendance.Activity(updated), err
}

// AttendanceRoster adapts course enrolments to attendance.Roster.
type AttendanceRoster struct {
	enrollments RosterReader
}

var _ attendance.Roster = AttendanceRoster{}

// NewAttendanceRoster creates an AttendanceRoster.
func NewAttendanceRoster(enrollments RosterReader) AttendanceRoster {
	return AttendanceRoster{enrollments: enrollments}
}

// ActiveStudents implements attendance.Roster.
func (r AttendanceRoster) ActiveStudents(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := r.enrollments.ListActiveStudentIDs(ctx, courseID)
	if err != nil {
		return nil, fmt.Errorf("api.AttendanceActiveStudents: %w", err)
	}
	return ids, nil
}

// ActivelyEnrolled implements attendance.Roster.
func (r AttendanceRoster) ActivelyEnrolled(ctx context.Context, courseID, userID uuid.UUID) (bool, error) {
	return NewEnrolments(r.enrollments).ActivelyEnrolled(ctx, courseID, userID)
}

// AttendanceDirectory adapts iam accounts to attendance.Directory.
type AttendanceDirectory struct {
	users UserSummaries
}

var _ attendance.Directory = AttendanceDirectory{}

// NewAttendanceDirectory creates an AttendanceDirectory.
func NewAttendanceDirectory(users UserSummaries) AttendanceDirectory {
	return AttendanceDirectory{users: users}
}

// People implements attendance.Directory. iam applies each user's
// email_visibility to the caller of ctx.
func (d AttendanceDirectory) People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]attendance.Person, error) {
	users, err := d.users.ListUserSummaries(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("api.AttendancePeople: %w", err)
	}
	people := make(map[uuid.UUID]attendance.Person, len(users))
	for _, user := range users {
		people[user.ID] = attendance.Person{
			ID: user.ID, Username: user.Username, FullName: user.FullName,
			Email: user.Email, AvatarURL: user.AvatarURL,
		}
	}
	return people, nil
}
