package api

// Adapters that give the lesson module what it needs from the activity and iam
// modules, so that none of them depends on another's types.

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/lesson"
)

// LessonActivities adapts the activity service to lesson.Activities.
type LessonActivities struct {
	activities *activity.Service
}

var _ lesson.Activities = LessonActivities{}

// NewLessonActivities creates a LessonActivities.
func NewLessonActivities(activities *activity.Service) LessonActivities {
	return LessonActivities{activities: activities}
}

// View implements lesson.Activities.
func (a LessonActivities) View(ctx context.Context, userID, activityID uuid.UUID) (lesson.Activity, bool, error) {
	found, manage, err := a.activities.View(ctx, userID, activityID)
	return lesson.Activity(found), manage, err
}

// Find implements lesson.Activities.
func (a LessonActivities) Find(ctx context.Context, activityID uuid.UUID) (lesson.Activity, error) {
	found, err := a.activities.Find(ctx, activityID)
	return lesson.Activity(found), err
}

// AuthorizeSection implements lesson.Activities.
func (a LessonActivities) AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error {
	return a.activities.AuthorizeSection(ctx, actorID, courseID, sectionID)
}

// AnnounceCreated implements lesson.Activities.
func (a LessonActivities) AnnounceCreated(ctx context.Context, created lesson.Activity, actorID uuid.UUID) {
	a.activities.AnnounceCreated(ctx, activity.Activity(created), actorID)
}

// AnnounceUpdated implements lesson.Activities.
func (a LessonActivities) AnnounceUpdated(ctx context.Context, updated lesson.Activity, actorID uuid.UUID) {
	a.activities.AnnounceUpdated(ctx, activity.Activity(updated), actorID)
}

// LessonActivityWriter adapts the activity repository to lesson.ActivityWriter.
type LessonActivityWriter struct {
	activities *activity.Repository
}

var _ lesson.ActivityWriter = LessonActivityWriter{}

// NewLessonActivityWriter creates a LessonActivityWriter.
func NewLessonActivityWriter(activities *activity.Repository) LessonActivityWriter {
	return LessonActivityWriter{activities: activities}
}

// CreateActivity implements lesson.ActivityWriter.
func (w LessonActivityWriter) CreateActivity(ctx context.Context, tx pgx.Tx, a lesson.Activity) (lesson.Activity, error) {
	created, err := w.activities.CreateInTx(ctx, tx, activity.Activity(a))
	return lesson.Activity(created), err
}

// UpdateActivity implements lesson.ActivityWriter.
func (w LessonActivityWriter) UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes lesson.ActivityChanges) (lesson.Activity, error) {
	updated, err := w.activities.UpdateInTx(ctx, tx, id, activity.Changes{
		Title: changes.Title, Summary: changes.Summary, IsVisible: changes.IsVisible,
	})
	return lesson.Activity(updated), err
}

// LessonDirectory adapts iam accounts to lesson.Directory.
type LessonDirectory struct {
	users UserSummaries
}

var _ lesson.Directory = LessonDirectory{}

// NewLessonDirectory creates a LessonDirectory.
func NewLessonDirectory(users UserSummaries) LessonDirectory {
	return LessonDirectory{users: users}
}

// People implements lesson.Directory.
func (d LessonDirectory) People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]lesson.Person, error) {
	users, err := d.users.ListUserSummaries(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("api.LessonPeople: %w", err)
	}
	people := make(map[uuid.UUID]lesson.Person, len(users))
	for _, user := range users {
		people[user.ID] = lesson.Person{
			ID: user.ID, FullName: user.FullName, Email: user.Email, AvatarURL: user.AvatarURL,
		}
	}
	return people, nil
}
