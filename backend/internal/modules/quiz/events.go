package quiz

import (
	"time"

	"github.com/google/uuid"
)

// EventQuizGraded is the name of the event published by this module.
const EventQuizGraded = "quiz.graded"

// QuizGraded is published after an attempt was graded completely: at
// submission when every answer grades itself, or when a grader has graded the
// last essay, and again on every later change of a grade. Delivery is
// asynchronous and unordered: of two grades for one AttemptID, the one with the
// later GradedAt holds.
type QuizGraded struct {
	CourseID   uuid.UUID
	ActivityID uuid.UUID
	AttemptID  uuid.UUID
	// UserID is the student who was graded.
	UserID uuid.UUID
	Title  string
	// Score is on the scale of MaxScore, the quiz's when the attempt started.
	Score    float64
	MaxScore float64
	// GradedBy is nil when the attempt graded itself.
	GradedBy *uuid.UUID
	GradedAt time.Time
}

// EventName implements eventbus.Event.
func (QuizGraded) EventName() string { return EventQuizGraded }
