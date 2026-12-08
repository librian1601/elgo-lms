package activity

import (
	"time"

	"github.com/google/uuid"
)

// Names of the events published by this module.
const (
	EventActivityCreated = "activity.created"
	EventActivityUpdated = "activity.updated"
	EventActivityDeleted = "activity.deleted"
)

// Change describes what happened to which activity.
type Change struct {
	ActivityID uuid.UUID
	CourseID   uuid.UUID
	SectionID  uuid.UUID
	Kind       string
	ActorID    uuid.UUID
	OccurredAt time.Time
}

// ActivityCreated is published after an activity was added.
type ActivityCreated struct{ Change }

// EventName implements eventbus.Event.
func (ActivityCreated) EventName() string { return EventActivityCreated }

// ActivityUpdated is published after an activity changed, including its position.
type ActivityUpdated struct{ Change }

// EventName implements eventbus.Event.
func (ActivityUpdated) EventName() string { return EventActivityUpdated }

// ActivityDeleted is published after an activity was deleted.
type ActivityDeleted struct{ Change }

// EventName implements eventbus.Event.
func (ActivityDeleted) EventName() string { return EventActivityDeleted }
