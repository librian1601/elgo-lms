package site

import (
	"time"

	"github.com/google/uuid"
)

// EventSettingsUpdated is published after new site settings are committed.
const EventSettingsUpdated = "site.settings_updated"

// SettingsUpdated carries the committed site settings.
type SettingsUpdated struct {
	ActorID       uuid.UUID
	DefaultLocale Locale
	// ChangedFields names what differs from the previous settings.
	ChangedFields []string
	OccurredAt    time.Time
}

// EventName implements eventbus.Event.
func (SettingsUpdated) EventName() string { return EventSettingsUpdated }

// Names of the portal events, published after each committed change.
const (
	EventAnnouncementChanged = "site.announcement_changed"
	EventAgendaChanged       = "site.agenda_changed"
)

// Actions of the portal events.
const (
	ActionCreated = "created"
	ActionUpdated = "updated"
	ActionDeleted = "deleted"
)

// PortalChange says which portal item changed and how.
type PortalChange struct {
	ID         uuid.UUID
	Action     string
	ActorID    uuid.UUID
	OccurredAt time.Time
}

// AnnouncementChanged is published after a portal announcement changed.
type AnnouncementChanged struct{ PortalChange }

// EventName implements eventbus.Event.
func (AnnouncementChanged) EventName() string { return EventAnnouncementChanged }

// AgendaChanged is published after a portal agenda item changed.
type AgendaChanged struct{ PortalChange }

// EventName implements eventbus.Event.
func (AgendaChanged) EventName() string { return EventAgendaChanged }

// EventLanguagePackChanged is published after a dynamic language pack is
// created, updated, toggled, or deleted.
const EventLanguagePackChanged = "site.language_pack_changed"

// LanguagePackChanged describes a committed change to a custom language pack.
type LanguagePackChanged struct {
	Code       Locale
	Action     string
	Version    int
	ActorID    uuid.UUID
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (LanguagePackChanged) EventName() string { return EventLanguagePackChanged }

// EventLegalPageUpdated is published after an administrator saves a legal page.
const EventLegalPageUpdated = "site.legal_page_updated"

// LegalPageUpdated describes a committed change to a public legal page.
type LegalPageUpdated struct {
	Slug       string
	ActorID    uuid.UUID
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (LegalPageUpdated) EventName() string { return EventLegalPageUpdated }

// Names of the home page events, published after each committed change of what
// visitors see. Saving a draft publishes nothing.
const (
	EventHomepagePublished = "site.homepage_published"
	EventHomepageReset     = "site.homepage_reset"
)

// HomepagePublished says that visitors see a new home page layout.
type HomepagePublished struct {
	ActorID    uuid.UUID
	Version    int
	Sections   int
	Widgets    int
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (HomepagePublished) EventName() string { return EventHomepagePublished }

// HomepageReset says that the built-in home page is back.
type HomepageReset struct {
	ActorID uuid.UUID
	Version int
	// WasPublished is false when only a draft was discarded.
	WasPublished bool
	OccurredAt   time.Time
}

// EventName implements eventbus.Event.
func (HomepageReset) EventName() string { return EventHomepageReset }
