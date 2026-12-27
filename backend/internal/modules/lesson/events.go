package lesson

import (
	"time"

	"github.com/google/uuid"
)

// Names of the events published by this module.
const (
	EventLessonCreated = "lesson.created"
	EventLessonUpdated = "lesson.updated"
	EventLessonGraded  = "lesson.graded"
)

// LessonCreated is published after a lesson was added, or came back from the
// recycle bin.
type LessonCreated struct {
	CourseID   uuid.UUID
	ActivityID uuid.UUID
	Title      string
	MaxScore   float64
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (LessonCreated) EventName() string { return EventLessonCreated }

// LessonUpdated is published after the title or the maximum score of a lesson
// changed. The grades follow as LessonGraded when the scale changed.
type LessonUpdated struct {
	CourseID         uuid.UUID
	ActivityID       uuid.UUID
	Title            string
	PreviousMaxScore float64
	MaxScore         float64
	OccurredAt       time.Time
}

// EventName implements eventbus.Event.
func (LessonUpdated) EventName() string { return EventLessonUpdated }

// LessonGraded tells the grade of a participant over all of their completed
// attempts. It is published after an attempt was completed, and for everybody
// after the maximum score or the grading method changed. Delivery is
// asynchronous and unordered: of two grades for one participant, the one with
// the later GradedAt holds.
type LessonGraded struct {
	CourseID   uuid.UUID
	ActivityID uuid.UUID
	// AttemptID is the latest completed attempt.
	AttemptID uuid.UUID
	UserID    uuid.UUID
	Title     string
	// Score is on the scale of MaxScore.
	Score    float64
	MaxScore float64
	GradedAt time.Time
}

// EventName implements eventbus.Event.
func (LessonGraded) EventName() string { return EventLessonGraded }
