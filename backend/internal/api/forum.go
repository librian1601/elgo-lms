package api

// Adapters that give the forum module what it needs from the activity and iam
// modules, so that none of them depends on another's types.

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/forum"
)

// ForumActivities adapts the activity service to forum.Activities.
type ForumActivities struct {
	activities *activity.Service
}

var _ forum.Activities = ForumActivities{}

// NewForumActivities creates a ForumActivities.
func NewForumActivities(activities *activity.Service) ForumActivities {
	return ForumActivities{activities: activities}
}

// View implements forum.Activities.
func (a ForumActivities) View(ctx context.Context, userID, activityID uuid.UUID) (forum.Activity, bool, error) {
	found, manage, err := a.activities.View(ctx, userID, activityID)
	return forum.Activity(found), manage, err
}

// AuthorizeSection implements forum.Activities.
func (a ForumActivities) AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error {
	return a.activities.AuthorizeSection(ctx, actorID, courseID, sectionID)
}

// AnnounceCreated implements forum.Activities.
func (a ForumActivities) AnnounceCreated(ctx context.Context, created forum.Activity, actorID uuid.UUID) {
	a.activities.AnnounceCreated(ctx, activity.Activity(created), actorID)
}

// AnnounceUpdated implements forum.Activities.
func (a ForumActivities) AnnounceUpdated(ctx context.Context, updated forum.Activity, actorID uuid.UUID) {
	a.activities.AnnounceUpdated(ctx, activity.Activity(updated), actorID)
}

// ForumActivityWriter adapts the activity repository to forum.ActivityWriter.
type ForumActivityWriter struct {
	activities *activity.Repository
}

var _ forum.ActivityWriter = ForumActivityWriter{}

// NewForumActivityWriter creates a ForumActivityWriter.
func NewForumActivityWriter(activities *activity.Repository) ForumActivityWriter {
	return ForumActivityWriter{activities: activities}
}

// CreateActivity implements forum.ActivityWriter.
func (w ForumActivityWriter) CreateActivity(ctx context.Context, tx pgx.Tx, a forum.Activity) (forum.Activity, error) {
	created, err := w.activities.CreateInTx(ctx, tx, activity.Activity(a))
	return forum.Activity(created), err
}

// UpdateActivity implements forum.ActivityWriter.
func (w ForumActivityWriter) UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes forum.ActivityChanges) (forum.Activity, error) {
	updated, err := w.activities.UpdateInTx(ctx, tx, id, activity.Changes{
		Title: changes.Title, Summary: changes.Summary, IsVisible: changes.IsVisible,
	})
	return forum.Activity(updated), err
}

// ForumDirectory adapts iam accounts to forum.Directory.
type ForumDirectory struct {
	users UserSummaries
}

var _ forum.Directory = ForumDirectory{}

// NewForumDirectory creates a ForumDirectory.
func NewForumDirectory(users UserSummaries) ForumDirectory {
	return ForumDirectory{users: users}
}

// Authors implements forum.Directory. iam applies each user's email_visibility
// to the caller of ctx.
func (d ForumDirectory) Authors(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]forum.Author, error) {
	users, err := d.users.ListUserSummaries(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("api.Authors: %w", err)
	}
	authors := make(map[uuid.UUID]forum.Author, len(users))
	for _, user := range users {
		authors[user.ID] = forum.Author{
			ID: user.ID, FullName: user.FullName, Email: user.Email, AvatarURL: user.AvatarURL,
		}
	}
	return authors, nil
}
