package assignment

import (
	"time"

	"github.com/google/uuid"
)

// Names of the events published by this module.
const (
	EventAssignmentCreated   = "assignment.created"
	EventAssignmentSubmitted = "assignment.submitted"
	EventAssignmentGraded    = "assignment.graded"
)

// AssignmentCreated is published after an assignment was added.
type AssignmentCreated struct {
	CourseID   uuid.UUID
	ActivityID uuid.UUID
	Title      string
	MaxScore   float64
	DueAt      *time.Time
	ActorID    uuid.UUID
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (AssignmentCreated) EventName() string { return EventAssignmentCreated }

// AssignmentSubmitted is published after work was handed in, also again.
type AssignmentSubmitted struct {
	CourseID     uuid.UUID
	ActivityID   uuid.UUID
	SubmissionID uuid.UUID
	UserID       uuid.UUID
	IsLate       bool
	SubmittedAt  time.Time
}

// EventName implements eventbus.Event.
func (AssignmentSubmitted) EventName() string { return EventAssignmentSubmitted }

// AssignmentGraded is published after a submission was graded, also again.
// Delivery is asynchronous and unordered: of two grades for one SubmissionID,
// the one with the later GradedAt holds.
type AssignmentGraded struct {
	CourseID     uuid.UUID
	ActivityID   uuid.UUID
	SubmissionID uuid.UUID
	// UserID is the student who was graded.
	UserID   uuid.UUID
	Title    string
	Score    float64
	MaxScore float64
	GradedBy uuid.UUID
	GradedAt time.Time
}

// EventName implements eventbus.Event.
func (AssignmentGraded) EventName() string { return EventAssignmentGraded }
