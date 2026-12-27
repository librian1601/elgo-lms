// Package h5p owns the H5P activity: h5p_packages and h5p_results. Activity rows
// belong to the activity module, enrolments to course, and user identities to
// iam. Activity completion hears of results through H5pLaunched and
// H5pCompleted.
//
// An .h5p file holds content and the libraries that show it, but not the player
// that loads them. The player (player/) is part of this application: the page
// of an activity is made here, and takes everything else from the package or
// from the player. It runs in a sandboxed frame that cannot call the
// application. A script in it (player/bridge.js) passes the xAPI statements of
// the content on to the framing page, which posts them to this module. As with
// any such player, the content reports its own score: it is only as trustworthy
// as the browser it runs in.
package h5p

import (
	"encoding/json"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
)

const (
	// KindH5p is the activities.kind of this module.
	KindH5p = "h5p"
	// MaxPackageBytes is the largest package accepted, whatever the course allows.
	MaxPackageBytes int64 = 25 << 20
)

// States persisted in h5p_results.status.
const (
	StatusInProgress = "in_progress"
	StatusCompleted  = "completed"
	StatusPassed     = "passed"
	StatusFailed     = "failed"
)

// Verbs of the xAPI statements that are recorded.
const (
	VerbAttempted  = "attempted"
	VerbAnswered   = "answered"
	VerbProgressed = "progressed"
	VerbCompleted  = "completed"
	VerbPassed     = "passed"
	VerbFailed     = "failed"
)

// Modes of a launch.
const (
	ModeNormal = "normal"
	// ModeBrowse shows the content to staff without recording anything.
	ModeBrowse = "browse"
)

const (
	maxTitleLen = 200
	// maxStatements bounds the statements of one request.
	maxStatements = 50
	// maxSessions is how many sessions a result remembers. Statements of older
	// ones are taken for new when they are sent again.
	maxSessions = 5
	// maxSessionSeconds and maxTotalSeconds bound the time that is counted.
	maxSessionSeconds = 24 * 60 * 60
	maxTotalSeconds   = 1_000_000_000
	// maxScore bounds the scores that a statement may report.
	maxScore = 1e6

	// trackingGrace lets the last statements in after the activity closed.
	trackingGrace = time.Minute
)

// Page sizes of the list of results.
const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// Conflict codes shown to clients.
const (
	CodeNotOpen = "h5p_not_open"
	CodeClosed  = "h5p_closed"
)

// Activity mirrors the parent row owned by modules/activity.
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

// ActivityChanges are the fields of the parent row that can be edited here.
type ActivityChanges struct {
	Title     *string
	Summary   *string
	IsVisible *bool
}

// Window is when participants can work on the content.
type Window struct {
	OpenAt  *time.Time
	CloseAt *time.Time
}

// Library is a library that the page of the content loads. Folder, CSS and JS
// are paths inside the package.
type Library struct {
	MachineName string   `json:"machine_name"`
	Major       int      `json:"major"`
	Minor       int      `json:"minor"`
	Patch       int      `json:"patch"`
	Folder      string   `json:"folder"`
	CSS         []string `json:"css"`
	JS          []string `json:"js"`
}

// Package is the h5p_packages row: the current revision and the opening times.
type Package struct {
	ActivityID uuid.UUID
	RevisionID uuid.UUID
	Filename   string
	Size       int64
	FileCount  int32
	TotalBytes int64
	// Title is the title in h5p.json.
	Title              string
	MainLibrary        string
	MainLibraryVersion string
	// Libraries are in the order in which they have to be loaded.
	Libraries []Library
	// Meta is h5p.json.
	Meta          json.RawMessage
	StoragePrefix string
	Window        Window
	UploadedBy    *uuid.UUID
	UpdatedAt     time.Time
}

// Score is a score as content reports it. Any part of it may be missing.
type Score struct {
	Raw    *float64
	Min    *float64
	Max    *float64
	Scaled *float64
}

// Session is what a result remembers of one launch.
type Session struct {
	ID string `json:"id"`
	// Sequence is the last statement recorded.
	Sequence int32 `json:"sequence"`
	Seconds  int32 `json:"seconds"`
}

// Result is a h5p_results row.
type Result struct {
	ID         uuid.UUID
	ActivityID uuid.UUID
	UserID     uuid.UUID
	Status     string
	Completed  bool
	// Success is nil until the content says whether the participant passed.
	Success *bool
	// Score is the best one.
	Score             Score
	DurationSeconds   int32
	StatementCount    int32
	LastVerb          *string
	Sessions          []Session
	FirstInteractedAt time.Time
	CompletedAt       *time.Time
	UpdatedAt         time.Time
}

// Statement is an xAPI statement of the content, reduced to what is recorded.
type Statement struct {
	// Sequence rises with every statement of a session.
	Sequence int32
	Verb     string
	// Root marks statements about the content as a whole. The others are about
	// a part of it, such as one question of a set.
	Root       bool
	Score      Score
	Completion *bool
	Success    *bool
	// Duration is in ISO 8601, or empty.
	Duration string
}

// Report is what the player sends on behalf of the content.
type Report struct {
	// Session tells one launch from another.
	Session    string
	Statements []Statement
}

// Upload is a package received from a client.
type Upload struct {
	Filename string
	Size     int64
	Content  io.ReaderAt
}

// Optional distinguishes omitted, null and a value in changes.
type Optional[T any] struct {
	Set   bool
	Value *T
}

// Changes is the input of Service.Create and Service.Update. What is not set
// stays as it is, or gets its default in a new activity.
type Changes struct {
	Activity ActivityChanges
	OpenAt   Optional[time.Time]
	CloseAt  Optional[time.Time]
	Package  *Upload
}

// Detail is what a reader sees of the activity.
type Detail struct {
	Activity  Activity
	Package   Package
	IsOpen    bool
	CanManage bool
	CanStart  bool
	// Result is that of the reader, or nil.
	Result *Result
	// ResultCount counts the results of everybody, for managers.
	ResultCount    *int
	MaxUploadBytes int64
}

// Launch is a signed address of the page that plays the content.
type Launch struct {
	Token      string
	BasePath   string
	Href       string
	Nonce      string
	RevisionID uuid.UUID
	ExpiresAt  time.Time
	Mode       string
}

// Person names a participant.
type Person struct {
	ID        uuid.UUID
	FullName  string
	Email     string
	AvatarURL string
}

// ResultRow is one result in the report.
type ResultRow struct {
	Result      Result
	Participant Person
}

// ResultStats sums up all results of an activity.
type ResultStats struct {
	Participants int
	Completed    int
	Passed       int
}

// Paging selects a part of a listing.
type Paging struct {
	Limit  int
	Offset int
}

// ResultPage is one page of the report.
type ResultPage struct {
	Items  []ResultRow
	Stats  ResultStats
	Paging Paging
}

// CSVExport is a rendered UTF-8 BOM CSV file ready to stream.
type CSVExport struct {
	Filename string
	Content  []byte
}

// ScopeFile is a stored file of an activity, for the recycle bin.
type ScopeFile struct {
	ActivityID uuid.UUID
	File       pkgzip.StoredFile
}
