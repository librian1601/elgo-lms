// Package glossary owns glossary activities: glossary_settings and
// glossary_entries. Activity rows belong to the activity module, enrolments to
// course, and user identities to iam.
package glossary

import (
	"time"

	"github.com/google/uuid"
)

// KindGlossary matches activity.KindGlossary.
const KindGlossary = "glossary"

// Entry statuses persisted in glossary_entries.status. A pending entry is only
// visible to its author and to those who manage the glossary.
const (
	StatusApproved = "approved"
	StatusPending  = "pending"
)

const (
	maxConcept    = 200
	maxDefinition = 50000
	maxAliases    = 20
	maxAlias      = 100
	maxSearch     = 200
)

// otherLetters selects the concepts that start with anything but A to Z.
const otherLetters = "#"

// Page sizes of the list of entries.
const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// Conflict and denial codes shown to clients.
const (
	CodeConceptExists  = "glossary_concept_exists"
	CodeNotPending     = "glossary_entry_not_pending"
	CodeEntriesByStaff = "glossary_entries_by_staff"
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

// Settings holds the glossary_settings row.
type Settings struct {
	ActivityID uuid.UUID
	// RequireApproval holds the entries of participants back until someone who
	// manages the glossary approves them.
	RequireApproval bool
	// AllowStudentEntries lets participants add entries, and change and delete
	// their own.
	AllowStudentEntries    bool
	AllowDuplicateConcepts bool
}

// Entry holds one glossary_entries row.
type Entry struct {
	ID         uuid.UUID
	ActivityID uuid.UUID
	AuthorID   uuid.UUID
	Content
	Status string
	// ApprovedBy is nil for an entry that needed no approval.
	ApprovedBy *uuid.UUID
	ApprovedAt *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Content is what an entry says.
type Content struct {
	Concept string
	// DefinitionHTML is sanitized rich text and DefinitionText its text, which
	// is what the search reads.
	DefinitionHTML string
	DefinitionText string
	Aliases        []string
}

// Person is a resolved user summary from iam.
type Person struct {
	ID        uuid.UUID
	FullName  string
	AvatarURL string
}

// Glossary is the read model of a glossary for one reader.
type Glossary struct {
	Activity Activity
	Settings Settings
	Counts   Counts
	// CanAddEntry and CanManage are what the reader may do.
	CanAddEntry bool
	CanManage   bool
}

// Counts are the entries a reader can see.
type Counts struct {
	Approved int
	Pending  int
}

// EntryView is an entry as one reader sees it. Author is nil when the account no
// longer exists.
type EntryView struct {
	Entry
	Author     *Person
	CanEdit    bool
	CanApprove bool
}

// Page selects a part of a listing.
type Page struct {
	Limit  int
	Offset int
}

// EntryPage is one page of entries.
type EntryPage struct {
	Items []EntryView
	Total int
	Page  Page
}

// Search is what a reader asks of the list of entries. Empty fields select
// everything.
type Search struct {
	Query  string
	Letter string
	Status string
	Page   Page
}

// Filter is a checked Search with what its reader may see.
type Filter struct {
	ActivityID uuid.UUID
	// Viewer limits pending entries to those of one author; nil shows them all.
	Viewer *uuid.UUID
	// Pattern is an escaped ILIKE pattern.
	Pattern *string
	Letter  *string
	Status  *string
	Page    Page
}

// NewGlossary is the input to CreateGlossary.
type NewGlossary struct {
	Title                  string
	Summary                string
	IsVisible              bool
	RequireApproval        bool
	AllowStudentEntries    bool
	AllowDuplicateConcepts bool
}

// Changes is the input to UpdateGlossary.
type Changes struct {
	ActivityChanges
	RequireApproval        *bool
	AllowStudentEntries    *bool
	AllowDuplicateConcepts *bool
}

// EntryInput is the whole content of an entry as its author wrote it.
type EntryInput struct {
	Concept        string
	DefinitionHTML string
	Aliases        []string
}
