package api

// Adapters that give the feedback module what it needs from the activity and iam
// modules, so that none of them depends on another's types.

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/feedback"
)

// FeedbackActivities adapts the activity service to feedback.Activities.
type FeedbackActivities struct {
	activities *activity.Service
}

var _ feedback.Activities = FeedbackActivities{}

// NewFeedbackActivities creates a FeedbackActivities.
func NewFeedbackActivities(activities *activity.Service) FeedbackActivities {
	return FeedbackActivities{activities: activities}
}

// View implements feedback.Activities.
func (a FeedbackActivities) View(ctx context.Context, userID, activityID uuid.UUID) (feedback.Activity, bool, error) {
	found, manage, err := a.activities.View(ctx, userID, activityID)
	return feedback.Activity(found), manage, err
}

// AuthorizeSection implements feedback.Activities.
func (a FeedbackActivities) AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error {
	return a.activities.AuthorizeSection(ctx, actorID, courseID, sectionID)
}

// AnnounceCreated implements feedback.Activities.
func (a FeedbackActivities) AnnounceCreated(ctx context.Context, created feedback.Activity, actorID uuid.UUID) {
	a.activities.AnnounceCreated(ctx, activity.Activity(created), actorID)
}

// AnnounceUpdated implements feedback.Activities.
func (a FeedbackActivities) AnnounceUpdated(ctx context.Context, updated feedback.Activity, actorID uuid.UUID) {
	a.activities.AnnounceUpdated(ctx, activity.Activity(updated), actorID)
}

// FeedbackActivityWriter adapts the activity repository to feedback.ActivityWriter.
type FeedbackActivityWriter struct {
	activities *activity.Repository
}

var _ feedback.ActivityWriter = FeedbackActivityWriter{}

// NewFeedbackActivityWriter creates a FeedbackActivityWriter.
func NewFeedbackActivityWriter(activities *activity.Repository) FeedbackActivityWriter {
	return FeedbackActivityWriter{activities: activities}
}

// CreateActivity implements feedback.ActivityWriter.
func (w FeedbackActivityWriter) CreateActivity(ctx context.Context, tx pgx.Tx, a feedback.Activity) (feedback.Activity, error) {
	created, err := w.activities.CreateInTx(ctx, tx, activity.Activity(a))
	return feedback.Activity(created), err
}

// UpdateActivity implements feedback.ActivityWriter.
func (w FeedbackActivityWriter) UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes feedback.ActivityChanges) (feedback.Activity, error) {
	updated, err := w.activities.UpdateInTx(ctx, tx, id, activity.Changes{
		Title: changes.Title, Summary: changes.Summary, IsVisible: changes.IsVisible,
	})
	return feedback.Activity(updated), err
}

// FeedbackDirectory adapts iam accounts to feedback.Directory.
type FeedbackDirectory struct {
	users UserSummaries
}

var _ feedback.Directory = FeedbackDirectory{}

// NewFeedbackDirectory creates a FeedbackDirectory.
func NewFeedbackDirectory(users UserSummaries) FeedbackDirectory {
	return FeedbackDirectory{users: users}
}

// People implements feedback.Directory. iam applies each user's email_visibility
// to the caller of ctx.
func (d FeedbackDirectory) People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]feedback.Person, error) {
	users, err := d.users.ListUserSummaries(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("api.FeedbackPeople: %w", err)
	}
	people := make(map[uuid.UUID]feedback.Person, len(users))
	for _, user := range users {
		people[user.ID] = feedback.Person{
			ID: user.ID, FullName: user.FullName, Email: user.Email, AvatarURL: user.AvatarURL,
		}
	}
	return people, nil
}
