package api

// Adapters that give modules/scorm what it needs from the activity and iam
// modules. Its files are served by the route of MountPackages.

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/scorm"
)

// ScormActivities adapts *activity.Service to scorm.Activities.
type ScormActivities struct {
	activities *activity.Service
}

var _ scorm.Activities = ScormActivities{}

// NewScormActivities creates a ScormActivities.
func NewScormActivities(activities *activity.Service) ScormActivities {
	return ScormActivities{activities: activities}
}

// View implements scorm.Activities.
func (a ScormActivities) View(ctx context.Context, userID, activityID uuid.UUID) (scorm.Activity, bool, error) {
	found, manage, err := a.activities.View(ctx, userID, activityID)
	return scorm.Activity(found), manage, err
}

// Find implements scorm.Activities.
func (a ScormActivities) Find(ctx context.Context, activityID uuid.UUID) (scorm.Activity, error) {
	found, err := a.activities.Find(ctx, activityID)
	return scorm.Activity(found), err
}

// AuthorizeSection implements scorm.Activities.
func (a ScormActivities) AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error {
	return a.activities.AuthorizeSection(ctx, actorID, courseID, sectionID)
}

// AnnounceCreated implements scorm.Activities.
func (a ScormActivities) AnnounceCreated(ctx context.Context, created scorm.Activity, actorID uuid.UUID) {
	a.activities.AnnounceCreated(ctx, activity.Activity(created), actorID)
}

// AnnounceUpdated implements scorm.Activities.
func (a ScormActivities) AnnounceUpdated(ctx context.Context, updated scorm.Activity, actorID uuid.UUID) {
	a.activities.AnnounceUpdated(ctx, activity.Activity(updated), actorID)
}

// ScormActivityWriter adapts *activity.Repository to scorm.ActivityWriter.
type ScormActivityWriter struct {
	activities *activity.Repository
}

var _ scorm.ActivityWriter = ScormActivityWriter{}

// NewScormActivityWriter creates a ScormActivityWriter.
func NewScormActivityWriter(activities *activity.Repository) ScormActivityWriter {
	return ScormActivityWriter{activities: activities}
}

// CreateActivity implements scorm.ActivityWriter.
func (w ScormActivityWriter) CreateActivity(ctx context.Context, tx pgx.Tx, a scorm.Activity) (scorm.Activity, error) {
	created, err := w.activities.CreateInTx(ctx, tx, activity.Activity(a))
	return scorm.Activity(created), err
}

// UpdateActivity implements scorm.ActivityWriter.
func (w ScormActivityWriter) UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes scorm.ActivityChanges) (scorm.Activity, error) {
	updated, err := w.activities.UpdateInTx(ctx, tx, id, activity.Changes{
		Title: changes.Title, Summary: changes.Summary, IsVisible: changes.IsVisible,
	})
	return scorm.Activity(updated), err
}

// ScormDirectory adapts iam accounts to scorm.Directory.
type ScormDirectory struct {
	users UserSummaries
}

var _ scorm.Directory = ScormDirectory{}

// NewScormDirectory creates a ScormDirectory.
func NewScormDirectory(users UserSummaries) ScormDirectory {
	return ScormDirectory{users: users}
}

// People implements scorm.Directory.
func (d ScormDirectory) People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]scorm.Person, error) {
	users, err := d.users.ListUserSummaries(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("api.ScormPeople: %w", err)
	}
	people := make(map[uuid.UUID]scorm.Person, len(users))
	for _, user := range users {
		people[user.ID] = scorm.Person{ID: user.ID, FullName: user.FullName, Email: user.Email, AvatarURL: user.AvatarURL}
	}
	return people, nil
}
