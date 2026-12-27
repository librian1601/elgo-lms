package feedback

import (
	"time"

	"github.com/google/uuid"
)

// EventResponseSubmitted is published after a participant's response commits.
const EventResponseSubmitted = "feedback.response_submitted"

// ResponseSubmitted tells that a participant responded to a survey, for activity
// completion. It names the participant, so it must never carry the submission id
// or an answer: together they would undo the anonymity of the survey.
type ResponseSubmitted struct {
	ActivityID uuid.UUID
	CourseID   uuid.UUID
	UserID     uuid.UUID
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (ResponseSubmitted) EventName() string { return EventResponseSubmitted }
