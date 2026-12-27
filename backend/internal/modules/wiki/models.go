// Package wiki owns collaborative wiki activities: wiki_settings, wiki_pages,
// and wiki_page_versions. Activity rows belong to the activity module,
// enrolments to course, and user identities to iam.
package wiki

import (
	"time"

	"github.com/google/uuid"
)

// KindWiki matches activity.KindWiki.
const KindWiki = "wiki"

const (
	defaultFirstPageTitle = "Home"
	defaultHomeSlug       = "home"
	defaultPageSlug       = "page"
	maxPageTitle          = 200
	maxPageSlug           = 120
	maxContentHTML        = 200000
	maxEditSummary        = 300
	maxPagesPerWiki       = 500
)

// Conflict and denial error codes returned to clients.
const (
	CodeWikiLocked        = "wiki_locked"
	CodePageLocked        = "wiki_page_locked"
	CodeVersionConflict   = "wiki_version_conflict"
	CodeSlugExists        = "wiki_slug_exists"
	CodeHomePageProtected = "wiki_home_page_protected"
	CodeAlreadyCurrent    = "wiki_already_current"
	CodeTooManyPages      = "wiki_too_many_pages"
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

// Settings holds the wiki_settings row.
type Settings struct {
	ActivityID     uuid.UUID
	FirstPageTitle string
	Locked         bool
}

// Page holds one wiki_pages row.
type Page struct {
	ID                   uuid.UUID
	ActivityID           uuid.UUID
	Slug                 string
	Title                string
	IsHome               bool
	CurrentVersionNumber int
	Locked               bool
	CreatedBy            uuid.UUID
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

// PageVersion holds one wiki_page_versions row.
type PageVersion struct {
	ID            uuid.UUID
	PageID        uuid.UUID
	VersionNumber int
	ContentHTML   string
	EditSummary   string
	AuthorID      uuid.UUID
	ContentLength int
	CreatedAt     time.Time
}

// Person is a resolved user summary from iam.
type Person struct {
	ID        uuid.UUID
	FullName  string
	AvatarURL string
}

// Wiki is the read model of a wiki activity together with its page list.
type Wiki struct {
	Activity      Activity
	Settings      Settings
	HomePageID    uuid.UUID
	CanCreatePage bool
	CanManage     bool
	Pages         []Page
}

// PageView is a wiki page together with its latest version content and permissions.
type PageView struct {
	Page
	ContentHTML string
	EditSummary string
	Author      *Person
	CanEdit     bool
	CanLock     bool
	CanDelete   bool
}

// VersionView is a page version enriched with its author summary.
type VersionView struct {
	PageVersion
	Author *Person
}

// NewWiki is the input to CreateWiki.
type NewWiki struct {
	Title          string
	Summary        string
	IsVisible      bool
	FirstPageTitle string
	Locked         bool
}

// Changes is the input to UpdateWiki.
type Changes struct {
	ActivityChanges
	FirstPageTitle *string
	Locked         *bool
}

// CreatePageInput creates a new wiki page.
type CreatePageInput struct {
	Title       string
	Slug        string
	ContentHTML string
	EditSummary string
}

// UpdatePageInput edits an existing wiki page with optimistic concurrency.
type UpdatePageInput struct {
	Title           string
	ContentHTML     string
	EditSummary     string
	ExpectedVersion int
}

// RevertInput reverts a wiki page to an older version by creating a new version.
type RevertInput struct {
	ExpectedVersion *int
	EditSummary     string
}
