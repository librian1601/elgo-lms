package api

// Adapters that give the wiki module what it needs from the activity and iam
// modules, so that none of them depends on another's types.

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/wiki"
)

// WikiActivities adapts the activity service to wiki.Activities.
type WikiActivities struct {
	activities *activity.Service
}

var _ wiki.Activities = WikiActivities{}

// NewWikiActivities creates a WikiActivities.
func NewWikiActivities(activities *activity.Service) WikiActivities {
	return WikiActivities{activities: activities}
}

// View implements wiki.Activities.
func (a WikiActivities) View(ctx context.Context, userID, activityID uuid.UUID) (wiki.Activity, bool, error) {
	found, manage, err := a.activities.View(ctx, userID, activityID)
	return wiki.Activity(found), manage, err
}

// AuthorizeSection implements wiki.Activities.
func (a WikiActivities) AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error {
	return a.activities.AuthorizeSection(ctx, actorID, courseID, sectionID)
}

// AnnounceCreated implements wiki.Activities.
func (a WikiActivities) AnnounceCreated(ctx context.Context, created wiki.Activity, actorID uuid.UUID) {
	a.activities.AnnounceCreated(ctx, activity.Activity(created), actorID)
}

// AnnounceUpdated implements wiki.Activities.
func (a WikiActivities) AnnounceUpdated(ctx context.Context, updated wiki.Activity, actorID uuid.UUID) {
	a.activities.AnnounceUpdated(ctx, activity.Activity(updated), actorID)
}

// WikiActivityWriter adapts the activity repository to wiki.ActivityWriter.
type WikiActivityWriter struct {
	activities *activity.Repository
}

var _ wiki.ActivityWriter = WikiActivityWriter{}

// NewWikiActivityWriter creates a WikiActivityWriter.
func NewWikiActivityWriter(activities *activity.Repository) WikiActivityWriter {
	return WikiActivityWriter{activities: activities}
}

// CreateActivity implements wiki.ActivityWriter.
func (w WikiActivityWriter) CreateActivity(ctx context.Context, tx pgx.Tx, a wiki.Activity) (wiki.Activity, error) {
	created, err := w.activities.CreateInTx(ctx, tx, activity.Activity(a))
	return wiki.Activity(created), err
}

// UpdateActivity implements wiki.ActivityWriter.
func (w WikiActivityWriter) UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes wiki.ActivityChanges) (wiki.Activity, error) {
	updated, err := w.activities.UpdateInTx(ctx, tx, id, activity.Changes{
		Title: changes.Title, Summary: changes.Summary, IsVisible: changes.IsVisible,
	})
	return wiki.Activity(updated), err
}

// WikiDirectory adapts iam accounts to wiki.Directory.
type WikiDirectory struct {
	users UserSummaries
}

var _ wiki.Directory = WikiDirectory{}

// NewWikiDirectory creates a WikiDirectory.
func NewWikiDirectory(users UserSummaries) WikiDirectory {
	return WikiDirectory{users: users}
}

// People implements wiki.Directory.
func (d WikiDirectory) People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]wiki.Person, error) {
	users, err := d.users.ListUserSummaries(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("api.WikiPeople: %w", err)
	}
	people := make(map[uuid.UUID]wiki.Person, len(users))
	for _, user := range users {
		people[user.ID] = wiki.Person{
			ID: user.ID, FullName: user.FullName, AvatarURL: user.AvatarURL,
		}
	}
	return people, nil
}
