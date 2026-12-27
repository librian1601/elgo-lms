package imscp

import (
	"time"

	"github.com/google/uuid"
)

// EventProgressRecorded is published after a participant's progress commits.
const EventProgressRecorded = "imscp.progress_recorded"

// ProgressRecorded announces that a participant opened a page of a package.
type ProgressRecorded struct {
	ActivityID uuid.UUID
	CourseID   uuid.UUID
	UserID     uuid.UUID
	ItemID     string
	// Completed means that every page of the package was opened.
	Completed  bool
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (ProgressRecorded) EventName() string { return EventProgressRecorded }
