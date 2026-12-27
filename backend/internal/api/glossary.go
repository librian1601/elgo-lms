package api

// Adapters that give the glossary module what it needs from the activity and iam
// modules, so that none of them depends on another's types.

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/glossary"
)

// GlossaryActivities adapts the activity service to glossary.Activities.
type GlossaryActivities struct {
	activities *activity.Service
}

var _ glossary.Activities = GlossaryActivities{}

// NewGlossaryActivities creates a GlossaryActivities.
func NewGlossaryActivities(activities *activity.Service) GlossaryActivities {
	return GlossaryActivities{activities: activities}
}

// View implements glossary.Activities.
func (a GlossaryActivities) View(ctx context.Context, userID, activityID uuid.UUID) (glossary.Activity, bool, error) {
	found, manage, err := a.activities.View(ctx, userID, activityID)
	return glossary.Activity(found), manage, err
}

// AuthorizeSection implements glossary.Activities.
func (a GlossaryActivities) AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error {
	return a.activities.AuthorizeSection(ctx, actorID, courseID, sectionID)
}

// AnnounceCreated implements glossary.Activities.
func (a GlossaryActivities) AnnounceCreated(ctx context.Context, created glossary.Activity, actorID uuid.UUID) {
	a.activities.AnnounceCreated(ctx, activity.Activity(created), actorID)
}

// AnnounceUpdated implements glossary.Activities.
func (a GlossaryActivities) AnnounceUpdated(ctx context.Context, updated glossary.Activity, actorID uuid.UUID) {
	a.activities.AnnounceUpdated(ctx, activity.Activity(updated), actorID)
}

// GlossaryActivityWriter adapts the activity repository to glossary.ActivityWriter.
type GlossaryActivityWriter struct {
	activities *activity.Repository
}

var _ glossary.ActivityWriter = GlossaryActivityWriter{}

// NewGlossaryActivityWriter creates a GlossaryActivityWriter.
func NewGlossaryActivityWriter(activities *activity.Repository) GlossaryActivityWriter {
	return GlossaryActivityWriter{activities: activities}
}

// CreateActivity implements glossary.ActivityWriter.
func (w GlossaryActivityWriter) CreateActivity(ctx context.Context, tx pgx.Tx, a glossary.Activity) (glossary.Activity, error) {
	created, err := w.activities.CreateInTx(ctx, tx, activity.Activity(a))
	return glossary.Activity(created), err
}

// UpdateActivity implements glossary.ActivityWriter.
func (w GlossaryActivityWriter) UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes glossary.ActivityChanges) (glossary.Activity, error) {
	updated, err := w.activities.UpdateInTx(ctx, tx, id, activity.Changes{
		Title: changes.Title, Summary: changes.Summary, IsVisible: changes.IsVisible,
	})
	return glossary.Activity(updated), err
}

// GlossaryDirectory adapts iam accounts to glossary.Directory.
type GlossaryDirectory struct {
	users UserSummaries
}

var _ glossary.Directory = GlossaryDirectory{}

// NewGlossaryDirectory creates a GlossaryDirectory.
func NewGlossaryDirectory(users UserSummaries) GlossaryDirectory {
	return GlossaryDirectory{users: users}
}

// People implements glossary.Directory.
func (d GlossaryDirectory) People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]glossary.Person, error) {
	users, err := d.users.ListUserSummaries(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("api.GlossaryPeople: %w", err)
	}
	people := make(map[uuid.UUID]glossary.Person, len(users))
	for _, user := range users {
		people[user.ID] = glossary.Person{
			ID: user.ID, FullName: user.FullName, AvatarURL: user.AvatarURL,
		}
	}
	return people, nil
}
