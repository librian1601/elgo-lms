package api

// Adapters giving modules/database access to activity and iam user summaries
// without cross-module SQL joins or direct type coupling.

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/database"
)

// DatabaseActivities adapts *activity.Service to database.Activities.
type DatabaseActivities struct {
	activities *activity.Service
}

var _ database.Activities = DatabaseActivities{}

// NewDatabaseActivities creates a DatabaseActivities.
func NewDatabaseActivities(activities *activity.Service) DatabaseActivities {
	return DatabaseActivities{activities: activities}
}

// View implements database.Activities.
func (a DatabaseActivities) View(ctx context.Context, userID, activityID uuid.UUID) (database.Activity, bool, error) {
	found, manage, err := a.activities.View(ctx, userID, activityID)
	return database.Activity(found), manage, err
}

// AuthorizeSection implements database.Activities.
func (a DatabaseActivities) AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error {
	return a.activities.AuthorizeSection(ctx, actorID, courseID, sectionID)
}

// AnnounceCreated implements database.Activities.
func (a DatabaseActivities) AnnounceCreated(ctx context.Context, created database.Activity, actorID uuid.UUID) {
	a.activities.AnnounceCreated(ctx, activity.Activity(created), actorID)
}

// AnnounceUpdated implements database.Activities.
func (a DatabaseActivities) AnnounceUpdated(ctx context.Context, updated database.Activity, actorID uuid.UUID) {
	a.activities.AnnounceUpdated(ctx, activity.Activity(updated), actorID)
}

// DatabaseActivityWriter adapts *activity.Repository to database.ActivityWriter.
type DatabaseActivityWriter struct {
	activities *activity.Repository
}

var _ database.ActivityWriter = DatabaseActivityWriter{}

// NewDatabaseActivityWriter creates a DatabaseActivityWriter.
func NewDatabaseActivityWriter(activities *activity.Repository) DatabaseActivityWriter {
	return DatabaseActivityWriter{activities: activities}
}

// CreateActivity implements database.ActivityWriter.
func (w DatabaseActivityWriter) CreateActivity(ctx context.Context, tx pgx.Tx, a database.Activity) (database.Activity, error) {
	created, err := w.activities.CreateInTx(ctx, tx, activity.Activity(a))
	return database.Activity(created), err
}

// UpdateActivity implements database.ActivityWriter.
func (w DatabaseActivityWriter) UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes database.ActivityChanges) (database.Activity, error) {
	updated, err := w.activities.UpdateInTx(ctx, tx, id, activity.Changes{
		Title: changes.Title, Summary: changes.Summary, IsVisible: changes.IsVisible,
	})
	return database.Activity(updated), err
}

// DatabaseDirectory adapts iam summaries to database.Directory.
type DatabaseDirectory struct {
	users UserSummaries
}

var _ database.Directory = DatabaseDirectory{}

// NewDatabaseDirectory creates a DatabaseDirectory.
func NewDatabaseDirectory(users UserSummaries) DatabaseDirectory {
	return DatabaseDirectory{users: users}
}

// People implements database.Directory.
func (d DatabaseDirectory) People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]database.Person, error) {
	if len(ids) == 0 {
		return map[uuid.UUID]database.Person{}, nil
	}
	users, err := d.users.ListUserSummaries(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("api.DatabaseDirectory.People: %w", err)
	}
	out := make(map[uuid.UUID]database.Person, len(users))
	for _, u := range users {
		out[u.ID] = database.Person{
			ID:        u.ID,
			FullName:  u.FullName,
			Email:     u.Email,
			AvatarURL: u.AvatarURL,
		}
	}
	return out, nil
}
