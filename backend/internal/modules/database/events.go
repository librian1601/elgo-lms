package database

import (
	"time"

	"github.com/google/uuid"
)

const (
	// EventEntrySubmitted is published after a database entry commits.
	EventEntrySubmitted = "database.entry_submitted"
	// EventEntryApproved is published after a pending database entry is approved.
	EventEntryApproved = "database.entry_approved"
)

// EntrySubmitted announces that a participant added a database entry.
// Status indicates whether it is already approved or waiting for approval.
type EntrySubmitted struct {
	ActivityID uuid.UUID
	CourseID   uuid.UUID
	EntryID    uuid.UUID
	AuthorID   uuid.UUID
	Status     string
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (EntrySubmitted) EventName() string { return EventEntrySubmitted }

// EntryApproved announces that a pending database entry was approved by staff.
type EntryApproved struct {
	ActivityID uuid.UUID
	CourseID   uuid.UUID
	EntryID    uuid.UUID
	AuthorID   uuid.UUID
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (EntryApproved) EventName() string { return EventEntryApproved }
