package api

// Adapters that give the stickynotes module what it needs from the activity and
// iam modules, so that none of them depends on another's types.

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/stickynotes"
)

// StickyNotesActivities adapts the activity service to stickynotes.Activities.
type StickyNotesActivities struct {
	activities *activity.Service
}

var _ stickynotes.Activities = StickyNotesActivities{}

// NewStickyNotesActivities creates a StickyNotesActivities.
func NewStickyNotesActivities(activities *activity.Service) StickyNotesActivities {
	return StickyNotesActivities{activities: activities}
}

// View implements stickynotes.Activities.
func (a StickyNotesActivities) View(ctx context.Context, userID, activityID uuid.UUID) (stickynotes.Activity, bool, error) {
	found, manage, err := a.activities.View(ctx, userID, activityID)
	return stickynotes.Activity(found), manage, err
}

// AuthorizeSection implements stickynotes.Activities.
func (a StickyNotesActivities) AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error {
	return a.activities.AuthorizeSection(ctx, actorID, courseID, sectionID)
}

// AnnounceCreated implements stickynotes.Activities.
func (a StickyNotesActivities) AnnounceCreated(ctx context.Context, created stickynotes.Activity, actorID uuid.UUID) {
	a.activities.AnnounceCreated(ctx, activity.Activity(created), actorID)
}

// AnnounceUpdated implements stickynotes.Activities.
func (a StickyNotesActivities) AnnounceUpdated(ctx context.Context, updated stickynotes.Activity, actorID uuid.UUID) {
	a.activities.AnnounceUpdated(ctx, activity.Activity(updated), actorID)
}

// StickyNotesActivityWriter adapts the activity repository to stickynotes.ActivityWriter.
type StickyNotesActivityWriter struct {
	activities *activity.Repository
}

var _ stickynotes.ActivityWriter = StickyNotesActivityWriter{}

// NewStickyNotesActivityWriter creates a StickyNotesActivityWriter.
func NewStickyNotesActivityWriter(activities *activity.Repository) StickyNotesActivityWriter {
	return StickyNotesActivityWriter{activities: activities}
}

// CreateActivity implements stickynotes.ActivityWriter.
func (w StickyNotesActivityWriter) CreateActivity(ctx context.Context, tx pgx.Tx, a stickynotes.Activity) (stickynotes.Activity, error) {
	created, err := w.activities.CreateInTx(ctx, tx, activity.Activity(a))
	return stickynotes.Activity(created), err
}

// UpdateActivity implements stickynotes.ActivityWriter.
func (w StickyNotesActivityWriter) UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes stickynotes.ActivityChanges) (stickynotes.Activity, error) {
	updated, err := w.activities.UpdateInTx(ctx, tx, id, activity.Changes{
		Title: changes.Title, Summary: changes.Summary, IsVisible: changes.IsVisible,
	})
	return stickynotes.Activity(updated), err
}

// StickyNotesDirectory adapts iam accounts to stickynotes.Directory.
type StickyNotesDirectory struct {
	users UserSummaries
}

var _ stickynotes.Directory = StickyNotesDirectory{}

// NewStickyNotesDirectory creates a StickyNotesDirectory.
func NewStickyNotesDirectory(users UserSummaries) StickyNotesDirectory {
	return StickyNotesDirectory{users: users}
}

// People implements stickynotes.Directory.
func (d StickyNotesDirectory) People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]stickynotes.Person, error) {
	users, err := d.users.ListUserSummaries(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("api.StickyNotesPeople: %w", err)
	}
	people := make(map[uuid.UUID]stickynotes.Person, len(users))
	for _, user := range users {
		people[user.ID] = stickynotes.Person{
			ID: user.ID, FullName: user.FullName, AvatarURL: user.AvatarURL,
		}
	}
	return people, nil
}
