package api

// Adapters that give the choice module what it needs from the activity and iam
// modules, so that none of them depends on another's types.

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/choice"
)

// ChoiceActivities adapts the activity service to choice.Activities.
type ChoiceActivities struct {
	activities *activity.Service
}

var _ choice.Activities = ChoiceActivities{}

// NewChoiceActivities creates a ChoiceActivities.
func NewChoiceActivities(activities *activity.Service) ChoiceActivities {
	return ChoiceActivities{activities: activities}
}

// View implements choice.Activities.
func (a ChoiceActivities) View(ctx context.Context, userID, activityID uuid.UUID) (choice.Activity, bool, error) {
	found, manage, err := a.activities.View(ctx, userID, activityID)
	return choice.Activity(found), manage, err
}

// AuthorizeSection implements choice.Activities.
func (a ChoiceActivities) AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error {
	return a.activities.AuthorizeSection(ctx, actorID, courseID, sectionID)
}

// AnnounceCreated implements choice.Activities.
func (a ChoiceActivities) AnnounceCreated(ctx context.Context, created choice.Activity, actorID uuid.UUID) {
	a.activities.AnnounceCreated(ctx, activity.Activity(created), actorID)
}

// AnnounceUpdated implements choice.Activities.
func (a ChoiceActivities) AnnounceUpdated(ctx context.Context, updated choice.Activity, actorID uuid.UUID) {
	a.activities.AnnounceUpdated(ctx, activity.Activity(updated), actorID)
}

// ChoiceActivityWriter adapts the activity repository to choice.ActivityWriter.
type ChoiceActivityWriter struct {
	activities *activity.Repository
}

var _ choice.ActivityWriter = ChoiceActivityWriter{}

// NewChoiceActivityWriter creates a ChoiceActivityWriter.
func NewChoiceActivityWriter(activities *activity.Repository) ChoiceActivityWriter {
	return ChoiceActivityWriter{activities: activities}
}

// CreateActivity implements choice.ActivityWriter.
func (w ChoiceActivityWriter) CreateActivity(ctx context.Context, tx pgx.Tx, a choice.Activity) (choice.Activity, error) {
	created, err := w.activities.CreateInTx(ctx, tx, activity.Activity(a))
	return choice.Activity(created), err
}

// UpdateActivity implements choice.ActivityWriter.
func (w ChoiceActivityWriter) UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes choice.ActivityChanges) (choice.Activity, error) {
	updated, err := w.activities.UpdateInTx(ctx, tx, id, activity.Changes{
		Title: changes.Title, Summary: changes.Summary, IsVisible: changes.IsVisible,
	})
	return choice.Activity(updated), err
}

// ChoiceDirectory adapts iam accounts to choice.Directory.
type ChoiceDirectory struct {
	users UserSummaries
}

var _ choice.Directory = ChoiceDirectory{}

// NewChoiceDirectory creates a ChoiceDirectory.
func NewChoiceDirectory(users UserSummaries) ChoiceDirectory {
	return ChoiceDirectory{users: users}
}

// People implements choice.Directory. iam applies each user's email_visibility
// to the caller of ctx.
func (d ChoiceDirectory) People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]choice.Person, error) {
	users, err := d.users.ListUserSummaries(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("api.ChoicePeople: %w", err)
	}
	people := make(map[uuid.UUID]choice.Person, len(users))
	for _, user := range users {
		people[user.ID] = choice.Person{
			ID: user.ID, FullName: user.FullName, Email: user.Email, AvatarURL: user.AvatarURL,
		}
	}
	return people, nil
}
