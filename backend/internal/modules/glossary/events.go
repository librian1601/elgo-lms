package glossary

import (
	"time"

	"github.com/google/uuid"
)

const (
	// EventEntrySubmitted is published after a new entry commits.
	EventEntrySubmitted = "glossary.entry_submitted"
	// EventEntryApproved is published after a pending entry was approved.
	EventEntryApproved = "glossary.entry_approved"
)

// EntrySubmitted tells that an entry was added. Status says whether it still
// waits for approval.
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

// EntryApproved tells that an entry that waited for approval is now visible to
// everyone in the course.
type EntryApproved struct {
	ActivityID uuid.UUID
	CourseID   uuid.UUID
	EntryID    uuid.UUID
	AuthorID   uuid.UUID
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (EntryApproved) EventName() string { return EventEntryApproved }
