package api

// Adapters that give modules/h5p what it needs from the activity and iam
// modules. Its files are served by the route of MountPackages.

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/h5p"
)

// H5pActivities adapts *activity.Service to h5p.Activities.
type H5pActivities struct {
	activities *activity.Service
}

var _ h5p.Activities = H5pActivities{}

// NewH5pActivities creates a H5pActivities.
func NewH5pActivities(activities *activity.Service) H5pActivities {
	return H5pActivities{activities: activities}
}

// View implements h5p.Activities.
func (a H5pActivities) View(ctx context.Context, userID, activityID uuid.UUID) (h5p.Activity, bool, error) {
	found, manage, err := a.activities.View(ctx, userID, activityID)
	return h5p.Activity(found), manage, err
}

// Find implements h5p.Activities.
func (a H5pActivities) Find(ctx context.Context, activityID uuid.UUID) (h5p.Activity, error) {
	found, err := a.activities.Find(ctx, activityID)
	return h5p.Activity(found), err
}

// AuthorizeSection implements h5p.Activities.
func (a H5pActivities) AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error {
	return a.activities.AuthorizeSection(ctx, actorID, courseID, sectionID)
}

// AnnounceCreated implements h5p.Activities.
func (a H5pActivities) AnnounceCreated(ctx context.Context, created h5p.Activity, actorID uuid.UUID) {
	a.activities.AnnounceCreated(ctx, activity.Activity(created), actorID)
}

// AnnounceUpdated implements h5p.Activities.
func (a H5pActivities) AnnounceUpdated(ctx context.Context, updated h5p.Activity, actorID uuid.UUID) {
	a.activities.AnnounceUpdated(ctx, activity.Activity(updated), actorID)
}

// H5pActivityWriter adapts *activity.Repository to h5p.ActivityWriter.
type H5pActivityWriter struct {
	activities *activity.Repository
}

var _ h5p.ActivityWriter = H5pActivityWriter{}

// NewH5pActivityWriter creates a H5pActivityWriter.
func NewH5pActivityWriter(activities *activity.Repository) H5pActivityWriter {
	return H5pActivityWriter{activities: activities}
}

// CreateActivity implements h5p.ActivityWriter.
func (w H5pActivityWriter) CreateActivity(ctx context.Context, tx pgx.Tx, a h5p.Activity) (h5p.Activity, error) {
	created, err := w.activities.CreateInTx(ctx, tx, activity.Activity(a))
	return h5p.Activity(created), err
}

// UpdateActivity implements h5p.ActivityWriter.
func (w H5pActivityWriter) UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes h5p.ActivityChanges) (h5p.Activity, error) {
	updated, err := w.activities.UpdateInTx(ctx, tx, id, activity.Changes{
		Title: changes.Title, Summary: changes.Summary, IsVisible: changes.IsVisible,
	})
	return h5p.Activity(updated), err
}

// H5pDirectory adapts iam accounts to h5p.Directory.
type H5pDirectory struct {
	users UserSummaries
}

var _ h5p.Directory = H5pDirectory{}

// NewH5pDirectory creates a H5pDirectory.
func NewH5pDirectory(users UserSummaries) H5pDirectory {
	return H5pDirectory{users: users}
}

// People implements h5p.Directory.
func (d H5pDirectory) People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]h5p.Person, error) {
	users, err := d.users.ListUserSummaries(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("api.H5pPeople: %w", err)
	}
	people := make(map[uuid.UUID]h5p.Person, len(users))
	for _, user := range users {
		people[user.ID] = h5p.Person{ID: user.ID, FullName: user.FullName, Email: user.Email, AvatarURL: user.AvatarURL}
	}
	return people, nil
}
