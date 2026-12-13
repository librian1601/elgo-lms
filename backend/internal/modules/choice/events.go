package choice

import (
	"time"

	"github.com/google/uuid"
)

// EventResponseSubmitted is published after a participant's response commits.
const EventResponseSubmitted = "choice.response_submitted"

// ResponseSubmitted notifies subscribers after a choice response transaction
// commits.
type ResponseSubmitted struct {
	ActivityID uuid.UUID
	CourseID   uuid.UUID
	UserID     uuid.UUID
	OptionIDs  []uuid.UUID
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (ResponseSubmitted) EventName() string { return EventResponseSubmitted }
