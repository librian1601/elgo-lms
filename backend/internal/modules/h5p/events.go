package h5p

import (
	"time"

	"github.com/google/uuid"
)

// Names of the events published by this module, always after the commit.
const (
	EventH5pLaunched  = "h5p.launched"
	EventH5pCompleted = "h5p.completed"
)

// H5pLaunched is published when a participant opens the content.
type H5pLaunched struct {
	CourseID   uuid.UUID
	ActivityID uuid.UUID
	UserID     uuid.UUID
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (H5pLaunched) EventName() string { return EventH5pLaunched }

// H5pCompleted is published whenever the content reports that a participant
// completed or passed it, also if they had before.
type H5pCompleted struct {
	CourseID   uuid.UUID
	ActivityID uuid.UUID
	UserID     uuid.UUID
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (H5pCompleted) EventName() string { return EventH5pCompleted }
