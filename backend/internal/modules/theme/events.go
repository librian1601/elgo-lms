package theme

import (
	"time"

	"github.com/google/uuid"
)

// EventThemeUpdated is published after the active institution theme is saved or reset.
const EventThemeUpdated = "theme.updated"

// ThemeUpdated carries metadata about a committed theme change.
type ThemeUpdated struct {
	ActorID         uuid.UUID
	InstitutionName string
	RadiusPreset    RadiusPreset
	FontPreset      FontPreset
	Reset           bool
	OccurredAt      time.Time
}

// EventName implements eventbus.Event.
func (ThemeUpdated) EventName() string { return EventThemeUpdated }
