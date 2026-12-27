package stickynotes

import (
	"time"

	"github.com/google/uuid"
)

// EventNoteCreated is published after a new sticky note commits.
const EventNoteCreated = "sticky_notes.note_created"

// NoteCreated tells that a participant or staff member posted a note on a board.
type NoteCreated struct {
	ActivityID uuid.UUID
	CourseID   uuid.UUID
	NoteID     uuid.UUID
	ColumnID   uuid.UUID
	AuthorID   uuid.UUID
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (NoteCreated) EventName() string { return EventNoteCreated }
