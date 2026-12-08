package api

// Adapters that give the quiz module what it needs from the activity, course
// and iam modules, so that none of them depends on another's types.

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
)

func quizActivity(a activity.Activity) quiz.Activity {
	return quiz.Activity(a)
}

// QuizActivities adapts the activity service to quiz.Activities.
type QuizActivities struct {
	activities *activity.Service
}

var _ quiz.Activities = QuizActivities{}

// NewQuizActivities creates a QuizActivities.
func NewQuizActivities(activities *activity.Service) QuizActivities {
	return QuizActivities{activities: activities}
}

// Find implements quiz.Activities.
func (a QuizActivities) Find(ctx context.Context, activityID uuid.UUID) (quiz.Activity, error) {
	found, err := a.activities.Find(ctx, activityID)
	return quizActivity(found), err
}

// View implements quiz.Activities.
func (a QuizActivities) View(ctx context.Context, userID, activityID uuid.UUID) (quiz.Activity, error) {
	found, _, err := a.activities.View(ctx, userID, activityID)
	return quizActivity(found), err
}

// AuthorizeSection implements quiz.Activities.
func (a QuizActivities) AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error {
	return a.activities.AuthorizeSection(ctx, actorID, courseID, sectionID)
}

// AnnounceCreated implements quiz.Activities.
func (a QuizActivities) AnnounceCreated(ctx context.Context, created quiz.Activity, actorID uuid.UUID) {
	a.activities.AnnounceCreated(ctx, activity.Activity(created), actorID)
}

// AnnounceUpdated implements quiz.Activities.
func (a QuizActivities) AnnounceUpdated(ctx context.Context, updated quiz.Activity, actorID uuid.UUID) {
	a.activities.AnnounceUpdated(ctx, activity.Activity(updated), actorID)
}

// QuizActivityWriter adapts the activity repository to quiz.ActivityWriter.
type QuizActivityWriter struct {
	activities *activity.Repository
}

var _ quiz.ActivityWriter = QuizActivityWriter{}

// NewQuizActivityWriter creates a QuizActivityWriter.
func NewQuizActivityWriter(activities *activity.Repository) QuizActivityWriter {
	return QuizActivityWriter{activities: activities}
}

// CreateActivity implements quiz.ActivityWriter.
func (w QuizActivityWriter) CreateActivity(ctx context.Context, tx pgx.Tx, a quiz.Activity) (quiz.Activity, error) {
	created, err := w.activities.CreateInTx(ctx, tx, activity.Activity(a))
	return quizActivity(created), err
}

// UpdateActivity implements quiz.ActivityWriter.
func (w QuizActivityWriter) UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes quiz.ActivityChanges) (quiz.Activity, error) {
	updated, err := w.activities.UpdateInTx(ctx, tx, id, activity.Changes{
		Title: changes.Title, Summary: changes.Summary, IsVisible: changes.IsVisible,
	})
	return quizActivity(updated), err
}

// CourseGetter is the part of the course module QuizCourses needs.
type CourseGetter interface {
	GetCourse(ctx context.Context, id uuid.UUID) (course.Course, error)
}

// QuizCourses adapts the course module to quiz.Courses.
type QuizCourses struct {
	courses CourseGetter
}

var _ quiz.Courses = QuizCourses{}

// NewQuizCourses creates a QuizCourses.
func NewQuizCourses(courses CourseGetter) QuizCourses {
	return QuizCourses{courses: courses}
}

// Live implements quiz.Courses.
func (c QuizCourses) Live(ctx context.Context, courseID uuid.UUID) error {
	if _, err := c.courses.GetCourse(ctx, courseID); err != nil {
		return fmt.Errorf("api.Live: %w", err)
	}
	return nil
}

// QuizEnrolments adapts course enrolments to quiz.Enrolments, with the rules
// assignments use.
type QuizEnrolments struct {
	AssignmentEnrolments
}

var _ quiz.Enrolments = QuizEnrolments{}

// NewQuizEnrolments creates a QuizEnrolments.
func NewQuizEnrolments(enrollments EnrollmentReader) QuizEnrolments {
	return QuizEnrolments{NewAssignmentEnrolments(enrollments)}
}

// QuizDirectory adapts iam accounts to quiz.Directory.
type QuizDirectory struct {
	users UserSummaries
}

var _ quiz.Directory = QuizDirectory{}

// NewQuizDirectory creates a QuizDirectory.
func NewQuizDirectory(users UserSummaries) QuizDirectory {
	return QuizDirectory{users: users}
}

// Participants implements quiz.Directory.
func (d QuizDirectory) Participants(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]quiz.Participant, error) {
	users, err := d.users.ListUserSummaries(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("api.Participants: %w", err)
	}
	participants := make(map[uuid.UUID]quiz.Participant, len(users))
	for _, user := range users {
		participants[user.ID] = quiz.Participant{
			ID: user.ID, Username: user.Username, FullName: user.FullName, Email: user.Email,
		}
	}
	return participants, nil
}
