package api

// Adapters giving modules/workshop access to activity, course roster, and iam
// user summaries without cross-module SQL joins or direct type coupling.

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/workshop"
)

// WorkshopActivities adapts *activity.Service to workshop.Activities.
type WorkshopActivities struct {
	activities *activity.Service
}

var _ workshop.Activities = WorkshopActivities{}

// NewWorkshopActivities creates a WorkshopActivities.
func NewWorkshopActivities(activities *activity.Service) WorkshopActivities {
	return WorkshopActivities{activities: activities}
}

// View implements workshop.Activities.
func (a WorkshopActivities) View(ctx context.Context, userID, activityID uuid.UUID) (workshop.Activity, bool, error) {
	found, manage, err := a.activities.View(ctx, userID, activityID)
	return workshop.Activity(found), manage, err
}

// Find implements workshop.Activities.
func (a WorkshopActivities) Find(ctx context.Context, activityID uuid.UUID) (workshop.Activity, error) {
	found, err := a.activities.Find(ctx, activityID)
	return workshop.Activity(found), err
}

// AuthorizeSection implements workshop.Activities.
func (a WorkshopActivities) AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error {
	return a.activities.AuthorizeSection(ctx, actorID, courseID, sectionID)
}

// AnnounceCreated implements workshop.Activities.
func (a WorkshopActivities) AnnounceCreated(ctx context.Context, created workshop.Activity, actorID uuid.UUID) {
	a.activities.AnnounceCreated(ctx, activity.Activity(created), actorID)
}

// AnnounceUpdated implements workshop.Activities.
func (a WorkshopActivities) AnnounceUpdated(ctx context.Context, updated workshop.Activity, actorID uuid.UUID) {
	a.activities.AnnounceUpdated(ctx, activity.Activity(updated), actorID)
}

// WorkshopActivityWriter adapts *activity.Repository to workshop.ActivityWriter.
type WorkshopActivityWriter struct {
	activities *activity.Repository
}

var _ workshop.ActivityWriter = WorkshopActivityWriter{}

// NewWorkshopActivityWriter creates a WorkshopActivityWriter.
func NewWorkshopActivityWriter(activities *activity.Repository) WorkshopActivityWriter {
	return WorkshopActivityWriter{activities: activities}
}

// CreateActivity implements workshop.ActivityWriter.
func (w WorkshopActivityWriter) CreateActivity(ctx context.Context, tx pgx.Tx, a workshop.Activity) (workshop.Activity, error) {
	created, err := w.activities.CreateInTx(ctx, tx, activity.Activity(a))
	return workshop.Activity(created), err
}

// UpdateActivity implements workshop.ActivityWriter.
func (w WorkshopActivityWriter) UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes workshop.ActivityChanges) (workshop.Activity, error) {
	updated, err := w.activities.UpdateInTx(ctx, tx, id, activity.Changes{
		Title: changes.Title, Summary: changes.Summary, IsVisible: changes.IsVisible,
	})
	return workshop.Activity(updated), err
}

// WorkshopRoster adapts course enrolments to workshop.Roster.
type WorkshopRoster struct {
	enrollments RosterReader
}

var _ workshop.Roster = WorkshopRoster{}

// NewWorkshopRoster creates a WorkshopRoster.
func NewWorkshopRoster(enrollments RosterReader) WorkshopRoster {
	return WorkshopRoster{enrollments: enrollments}
}

// ActivelyEnrolled implements workshop.Roster.
func (r WorkshopRoster) ActivelyEnrolled(ctx context.Context, courseID, userID uuid.UUID) (bool, error) {
	return NewEnrolments(r.enrollments).ActivelyEnrolled(ctx, courseID, userID)
}

// ListActiveStudentIDs implements workshop.Roster.
func (r WorkshopRoster) ListActiveStudentIDs(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := r.enrollments.ListActiveStudentIDs(ctx, courseID)
	if err != nil {
		return nil, fmt.Errorf("api.WorkshopRoster.ListActiveStudentIDs: %w", err)
	}
	return ids, nil
}

// WorkshopDirectory adapts iam summaries to workshop.Directory.
type WorkshopDirectory struct {
	users UserSummaries
}

var _ workshop.Directory = WorkshopDirectory{}

// NewWorkshopDirectory creates a WorkshopDirectory.
func NewWorkshopDirectory(users UserSummaries) WorkshopDirectory {
	return WorkshopDirectory{users: users}
}

// People implements workshop.Directory.
func (d WorkshopDirectory) People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]workshop.Person, error) {
	users, err := d.users.ListUserSummaries(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("api.WorkshopDirectory.People: %w", err)
	}
	people := make(map[uuid.UUID]workshop.Person, len(users))
	for _, user := range users {
		people[user.ID] = workshop.Person{
			ID:        user.ID,
			FullName:  user.FullName,
			Email:     user.Email,
			AvatarURL: user.AvatarURL,
		}
	}
	return people, nil
}
