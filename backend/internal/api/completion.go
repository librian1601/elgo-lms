package api

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/completion"
)

// CompletionCourses adapts course settings to completion.Courses.
type CompletionCourses struct {
	courses CourseGetter
}

var _ completion.Courses = CompletionCourses{}

// NewCompletionCourses creates a CompletionCourses adapter.
func NewCompletionCourses(courses CourseGetter) CompletionCourses {
	return CompletionCourses{courses: courses}
}

// Settings implements completion.Courses.
func (c CompletionCourses) Settings(ctx context.Context, courseID uuid.UUID) (completion.CourseSettings, error) {
	found, err := c.courses.GetCourse(ctx, courseID)
	if err != nil {
		return completion.CourseSettings{}, fmt.Errorf("api.CompletionCourses.Settings: %w", err)
	}
	return completion.CourseSettings{
		CourseID:                 found.ID,
		CompletionEnabled:        found.CompletionEnabled,
		ShowCompletionConditions: found.ShowCompletionConditions,
	}, nil
}

// CompletionActivities adapts activity.Service to completion.Activities.
type CompletionActivities struct {
	activities *activity.Service
}

var _ completion.Activities = CompletionActivities{}

// NewCompletionActivities creates a CompletionActivities adapter.
func NewCompletionActivities(activities *activity.Service) CompletionActivities {
	return CompletionActivities{activities: activities}
}

// Find implements completion.Activities.
func (a CompletionActivities) Find(ctx context.Context, activityID uuid.UUID) (completion.ActivityInfo, error) {
	found, err := a.activities.Find(ctx, activityID)
	if err != nil {
		return completion.ActivityInfo{}, err
	}
	return toCompletionActivityInfo(found), nil
}

// View implements completion.Activities.
func (a CompletionActivities) View(ctx context.Context, userID, activityID uuid.UUID) (completion.ActivityInfo, bool, error) {
	found, manage, err := a.activities.View(ctx, userID, activityID)
	if err != nil {
		return completion.ActivityInfo{}, false, err
	}
	return toCompletionActivityInfo(found), manage, nil
}

// ListVisible implements completion.Activities.
func (a CompletionActivities) ListVisible(ctx context.Context, userID, courseID uuid.UUID) ([]completion.ActivityInfo, error) {
	items, err := a.activities.ListActivities(ctx, userID, courseID)
	if err != nil {
		return nil, err
	}
	out := make([]completion.ActivityInfo, len(items))
	for i, item := range items {
		out[i] = toCompletionActivityInfo(item.Activity)
	}
	return out, nil
}

// CourseActivities implements completion.Activities.
func (a CompletionActivities) CourseActivities(ctx context.Context, courseID uuid.UUID) ([]completion.ActivityInfo, error) {
	items, err := a.activities.CourseActivities(ctx, courseID)
	if err != nil {
		return nil, err
	}
	out := make([]completion.ActivityInfo, len(items))
	for i, item := range items {
		out[i] = toCompletionActivityInfo(item)
	}
	return out, nil
}

func toCompletionActivityInfo(a activity.Activity) completion.ActivityInfo {
	return completion.ActivityInfo{
		ID:        a.ID,
		CourseID:  a.CourseID,
		SectionID: a.SectionID,
		Kind:      a.Kind,
		Title:     a.Title,
		IsVisible: a.IsVisible,
	}
}

// CompletionRoster adapts course enrolments to completion.Roster.
type CompletionRoster struct {
	enrollments StudentLister
}

var _ completion.Roster = CompletionRoster{}

// NewCompletionRoster creates a CompletionRoster adapter.
func NewCompletionRoster(enrollments StudentLister) CompletionRoster {
	return CompletionRoster{enrollments: enrollments}
}

// ActiveStudents implements completion.Roster.
func (r CompletionRoster) ActiveStudents(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := r.enrollments.ListActiveStudentIDs(ctx, courseID)
	if err != nil {
		return nil, fmt.Errorf("api.CompletionRoster.ActiveStudents: %w", err)
	}
	return ids, nil
}

// CompletionDirectory adapts iam user summaries to completion.Directory.
type CompletionDirectory struct {
	users UserSummaries
}

var _ completion.Directory = CompletionDirectory{}

// NewCompletionDirectory creates a CompletionDirectory adapter.
func NewCompletionDirectory(users UserSummaries) CompletionDirectory {
	return CompletionDirectory{users: users}
}

// Participants implements completion.Directory. iam applies email_visibility to ctx's caller.
func (d CompletionDirectory) Participants(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]completion.Participant, error) {
	users, err := d.users.ListUserSummaries(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("api.CompletionDirectory.Participants: %w", err)
	}
	out := make(map[uuid.UUID]completion.Participant, len(users))
	for _, u := range users {
		var email *string
		if u.Email != "" {
			e := u.Email
			email = &e
		}
		out[u.ID] = completion.Participant{
			ID:       u.ID,
			Username: u.Username,
			FullName: u.FullName,
			Email:    email,
		}
	}
	return out, nil
}
