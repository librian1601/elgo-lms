package attendance

import (
	"time"

	"github.com/google/uuid"
)

// Names of events published by this module after DB commit.
const (
	EventSessionCreated = "attendance.session_created"
	EventSessionUpdated = "attendance.session_updated"
	EventSessionDeleted = "attendance.session_deleted"
	EventRecordsSaved   = "attendance.records_saved"
	EventSelfMarked     = "attendance.self_marked"
)

// SessionChange identifies a session lifecycle event.
type SessionChange struct {
	ActivityID uuid.UUID
	CourseID   uuid.UUID
	SessionID  uuid.UUID
	ActorID    uuid.UUID
	OccurredAt time.Time
}

// SessionCreated is published after a session is created.
type SessionCreated struct{ SessionChange }

// EventName implements eventbus.Event.
func (SessionCreated) EventName() string { return EventSessionCreated }

// SessionUpdated is published after a session is updated.
type SessionUpdated struct{ SessionChange }

// EventName implements eventbus.Event.
func (SessionUpdated) EventName() string { return EventSessionUpdated }

// SessionDeleted is published after a session is soft-deleted.
type SessionDeleted struct{ SessionChange }

// EventName implements eventbus.Event.
func (SessionDeleted) EventName() string { return EventSessionDeleted }

// RecordsSaved is published after a teacher saves bulk roll-call records.
type RecordsSaved struct {
	ActivityID uuid.UUID
	CourseID   uuid.UUID
	SessionID  uuid.UUID
	ActorID    uuid.UUID
	Count      int
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (RecordsSaved) EventName() string { return EventRecordsSaved }

// SelfMarked is published after a student self-marks attendance.
type SelfMarked struct {
	ActivityID uuid.UUID
	CourseID   uuid.UUID
	SessionID  uuid.UUID
	UserID     uuid.UUID
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (SelfMarked) EventName() string { return EventSelfMarked }
