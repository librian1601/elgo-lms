package scorm

import (
	"time"

	"github.com/google/uuid"
)

// Names of the events published by this module, always after the commit.
const (
	EventScormCreated   = "scorm.created"
	EventScormUpdated   = "scorm.updated"
	EventScormGraded    = "scorm.graded"
	EventScormCompleted = "scorm.completed"
)

// ScormCreated is published after a package was added, or came back from the
// recycle bin.
type ScormCreated struct {
	CourseID   uuid.UUID
	ActivityID uuid.UUID
	Title      string
	MaxScore   float64
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (ScormCreated) EventName() string { return EventScormCreated }

// ScormUpdated is published after the title or the maximum score changed. The
// grades follow as ScormGraded when the scale changed.
type ScormUpdated struct {
	CourseID         uuid.UUID
	ActivityID       uuid.UUID
	Title            string
	PreviousMaxScore float64
	MaxScore         float64
	OccurredAt       time.Time
}

// EventName implements eventbus.Event.
func (ScormUpdated) EventName() string { return EventScormUpdated }

// ScormGraded tells the grade of a participant over all of their attempts, by
// the grading method. It is published whenever that grade changes. Delivery is
// asynchronous and unordered: of two grades for one participant, the one with
// the later GradedAt holds.
type ScormGraded struct {
	CourseID   uuid.UUID
	ActivityID uuid.UUID
	// AttemptID is the latest attempt that counts.
	AttemptID uuid.UUID
	UserID    uuid.UUID
	Title     string
	// Score is on the scale of MaxScore.
	Score    float64
	MaxScore float64
	GradedAt time.Time
}

// EventName implements eventbus.Event.
func (ScormGraded) EventName() string { return EventScormGraded }

// ScormCompleted is published when an attempt completes or passes the content,
// with the passing score of the activity if there is one.
type ScormCompleted struct {
	CourseID   uuid.UUID
	ActivityID uuid.UUID
	AttemptID  uuid.UUID
	UserID     uuid.UUID
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (ScormCompleted) EventName() string { return EventScormCompleted }
