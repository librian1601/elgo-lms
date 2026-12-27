package wiki

import (
	"time"

	"github.com/google/uuid"
)

// EventPageSaved is published after a wiki page is created, edited, or reverted.
const EventPageSaved = "wiki.page_saved"

// PageSaved tells that a participant or staff member created or revised a wiki page.
type PageSaved struct {
	ActivityID    uuid.UUID
	CourseID      uuid.UUID
	PageID        uuid.UUID
	VersionNumber int
	AuthorID      uuid.UUID
	OccurredAt    time.Time
}

// EventName implements eventbus.Event.
func (PageSaved) EventName() string { return EventPageSaved }
