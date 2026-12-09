package site

import (
	"time"

	"github.com/google/uuid"
)

// EventSettingsUpdated is published after new site settings are committed.
const EventSettingsUpdated = "site.settings_updated"

// SettingsUpdated carries the committed site settings.
type SettingsUpdated struct {
	ActorID                 uuid.UUID
	DefaultLocale           Locale
	AllowUserLocaleOverride bool
	OccurredAt              time.Time
}

// EventName implements eventbus.Event.
func (SettingsUpdated) EventName() string { return EventSettingsUpdated }
