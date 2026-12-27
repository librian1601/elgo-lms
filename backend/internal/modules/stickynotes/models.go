// Package stickynotes owns collaborative sticky note boards:
// sticky_notes_settings, sticky_note_columns, sticky_notes, and
// sticky_note_votes. Activity rows belong to the activity module, enrolments
// to course, and user identities to iam.
package stickynotes

import (
	"time"

	"github.com/google/uuid"
)

// KindStickyNotes matches activity.KindStickyNotes.
const KindStickyNotes = "sticky_notes"

// Semantic column tones persisted in sticky_note_columns.tone.
const (
	ToneNeutral = "neutral"
	ToneAccent  = "accent"
	ToneInfo    = "info"
	ToneSuccess = "success"
	ToneWarning = "warning"
)

const (
	maxColumnTitle  = 120
	maxColumns      = 20
	maxNoteBody     = 1000
	maxNotesPerUser = 200
)

// Error codes returned to clients.
const (
	CodeBoardLocked      = "sticky_notes_locked"
	CodeVotesDisabled    = "sticky_notes_votes_disabled"
	CodeNoteLimitReached = "sticky_notes_limit_reached"
	CodeTooManyColumns   = "sticky_notes_too_many_columns"
)

// Activity mirrors activity.Activity so this module does not import activity.
type Activity struct {
	ID        uuid.UUID
	CourseID  uuid.UUID
	SectionID uuid.UUID
	Kind      string
	Title     string
	Summary   string
	Position  int32
	IsVisible bool
	CreatedBy uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ActivityChanges updates the activity row owned by the activity module.
type ActivityChanges struct {
	Title     *string
	Summary   *string
	IsVisible *bool
}

// OptionalInt distinguishes an omitted field from one set to null or a value.
type OptionalInt struct {
	Set   bool
	Value *int
}

// Settings holds the sticky_notes_settings row.
type Settings struct {
	ActivityID       uuid.UUID
	AllowVotes       bool
	AnonymousAuthors bool
	MaxNotesPerUser  *int
	Locked           bool
}

// Column holds one sticky_note_columns row.
type Column struct {
	ID         uuid.UUID
	ActivityID uuid.UUID
	Title      string
	Position   int32
	Tone       string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Note holds one sticky_notes row with aggregated vote stats for one viewer.
type Note struct {
	ID         uuid.UUID
	ActivityID uuid.UUID
	ColumnID   uuid.UUID
	AuthorID   uuid.UUID
	Body       string
	Position   int32
	VoteCount  int
	MyVoted    bool
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Person is a resolved user summary from iam.
type Person struct {
	ID        uuid.UUID
	FullName  string
	AvatarURL string
}

// NoteView is a sticky note shaped for one reader.
type NoteView struct {
	Note
	Author    *Person
	IsMine    bool
	CanEdit   bool
	CanDelete bool
	CanMove   bool
}

// ColumnView is a column together with its ordered notes.
type ColumnView struct {
	Column
	Notes []NoteView
}

// Board is the full read model of a sticky notes activity for one reader.
type Board struct {
	Activity    Activity
	Settings    Settings
	MyNoteCount int
	CanAddNote  bool
	CanVote     bool
	CanManage   bool
	Columns     []ColumnView
}

// NewBoard is the input to CreateBoard.
type NewBoard struct {
	Title            string
	Summary          string
	IsVisible        bool
	AllowVotes       bool
	AnonymousAuthors bool
	MaxNotesPerUser  *int
	Locked           bool
}

// Changes is the input to UpdateBoard.
type Changes struct {
	ActivityChanges
	AllowVotes       *bool
	AnonymousAuthors *bool
	MaxNotesPerUser  OptionalInt
	Locked           *bool
}

// ColumnInput creates a new column.
type ColumnInput struct {
	Title string
	Tone  string
}

// ColumnChanges updates a column.
type ColumnChanges struct {
	Title *string
	Tone  *string
}

// NoteInput creates a new note.
type NoteInput struct {
	ColumnID uuid.UUID
	Body     string
}

// NoteChanges edits a note's text and/or moves it to another column.
type NoteChanges struct {
	Body     *string
	ColumnID *uuid.UUID
}

// VoteResult reports the outcome of toggling a vote.
type VoteResult struct {
	NoteID    uuid.UUID
	Voted     bool
	VoteCount int
}
