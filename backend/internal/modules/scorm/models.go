// Package scorm owns the SCORM package activity: scorm_packages, scorm_attempts
// and scorm_cmi_entries. Activity rows belong to the activity module, enrolments
// to course, and user identities to iam. The gradebook and activity completion
// hear of results through ScormGraded and ScormCompleted.
//
// The content runs in a sandboxed frame that cannot call the application. A
// runtime (runtime.js) answers its SCORM calls in the frame, the player posts
// the changes to this module, and everything is checked here again. As with any
// SCORM player, the content reports its own score: it is only as trustworthy as
// the browser it runs in.
package scorm

import (
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/imsmanifest"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
)

const (
	// KindScorm is the activities.kind of this module.
	KindScorm = "scorm"
	// MaxPackageBytes is the largest ZIP file accepted, whatever the course allows.
	MaxPackageBytes int64 = 25 << 20
)

// Versions persisted in scorm_packages.scorm_version.
const (
	Version12   = imsmanifest.SCORM12
	Version2004 = imsmanifest.SCORM2004
)

// Grading methods persisted in scorm_packages.grading_method.
const (
	GradingHighest = "highest"
	GradingLatest  = "latest"
	GradingAverage = "average"
)

// Attempt states persisted in scorm_attempts.status.
const (
	StatusInProgress = "in_progress"
	StatusCompleted  = "completed"
)

// Completion states persisted in scorm_attempts.completion_status, in the words
// of SCORM 2004. SCORM 1.2 has a single status, which readState splits.
const (
	CompletionCompleted    = "completed"
	CompletionIncomplete   = "incomplete"
	CompletionNotAttempted = "not attempted"
	CompletionUnknown      = "unknown"
)

// Success states persisted in scorm_attempts.success_status.
const (
	SuccessPassed  = "passed"
	SuccessFailed  = "failed"
	SuccessUnknown = "unknown"
)

// Modes of a launch.
const (
	ModeNormal = "normal"
	// ModeBrowse shows the content to staff without recording anything.
	ModeBrowse = "browse"
)

const (
	maxTitleLen     = 200
	defaultMaxScore = 100
	// maxMaxScore is the largest score NUMERIC(6,2) and the gradebook hold.
	maxMaxScore    = 9999.99
	maxMaxAttempts = 1000

	// trackingGrace lets the last changes in after the package closed.
	trackingGrace = time.Minute
)

// Page sizes of the list of attempts.
const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// Conflict codes shown to clients.
const (
	CodeNotOpen           = "scorm_not_open"
	CodeClosed            = "scorm_closed"
	CodeAttemptsExhausted = "scorm_attempts_exhausted"
	CodeAttemptCompleted  = "scorm_attempt_completed"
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

// Settings are the rules for attempts and grades.
type Settings struct {
	MaxScore float64
	// MaxAttempts is nil when attempts are not limited.
	MaxAttempts   *int32
	GradingMethod string
	// PassingScore is on the scale of MaxScore, or nil to leave passing to the
	// content.
	PassingScore *float64
	OpenAt       *time.Time
	CloseAt      *time.Time
}

// Package is the scorm_packages row: the current revision and the settings.
type Package struct {
	ActivityID    uuid.UUID
	RevisionID    uuid.UUID
	Version       string
	Filename      string
	Size          int64
	FileCount     int32
	TotalBytes    int64
	ManifestTitle string
	Items         []imsmanifest.SCORMItem
	DefaultSCO    string
	StoragePrefix string
	Settings      Settings
	UploadedBy    *uuid.UUID
	UpdatedAt     time.Time
}

// Attempt is a scorm_attempts row.
type Attempt struct {
	ID         uuid.UUID
	ActivityID uuid.UUID
	UserID     uuid.UUID
	Number     int32
	Status     string
	// Completion and Success sum up what the SCOs reported. Settings.success
	// says whether the attempt passed.
	Completion string
	Success    string
	Raw        *float64
	Min        *float64
	Max        *float64
	Scaled     *float64
	// Score is on the scale of Settings.MaxScore.
	Score            *float64
	TotalTimeSeconds int32
	StartedAt        time.Time
	LastAccessedAt   time.Time
	CompletedAt      *time.Time
}

// SCOState is what one SCO reported in an attempt.
type SCOState struct {
	SCOID      string
	Completion string
	Success    string
	Raw        *float64
	Min        *float64
	Max        *float64
	Scaled     *float64
	Score      *float64
}

// Upload is a ZIP file received from a client.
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
	Activity      ActivityChanges
	MaxScore      *float64
	MaxAttempts   Optional[int32]
	GradingMethod *string
	PassingScore  Optional[float64]
	OpenAt        Optional[time.Time]
	CloseAt       Optional[time.Time]
	Package       *Upload
}

// Detail is what a reader sees of the activity.
type Detail struct {
	Activity  Activity
	Package   Package
	IsOpen    bool
	CanManage bool
	CanStart  bool
	// AttemptsLeft is nil without a limit.
	AttemptsLeft *int
	FinalScore   *float64
	// Attempts are those of the reader.
	Attempts []Attempt
	// States are those of the last of Attempts.
	States []SCOState
	// AttemptCount counts the attempts of everybody, for managers.
	AttemptCount   *int
	MaxUploadBytes int64
}

// Launch is a signed address of an item of the package.
type Launch struct {
	Token      string
	BasePath   string
	Href       string
	Nonce      string
	RevisionID uuid.UUID
	ExpiresAt  time.Time
	SCOID      string
	Mode       string
	// Attempt is nil in ModeBrowse.
	Attempt  *Attempt
	Settings Settings
}

// Report is what the player sends on behalf of an SCO.
type Report struct {
	SCOID  string
	Values map[string]string
	// Terminate ends the session.
	Terminate bool
	// BySCO means that the content ended the session itself.
	BySCO bool
}

// Person names a participant.
type Person struct {
	ID        uuid.UUID
	FullName  string
	Email     string
	AvatarURL string
}

// AttemptRow is one attempt in the report.
type AttemptRow struct {
	Attempt     Attempt
	Participant Person
	// FinalScore is the grade of the participant, over all of their attempts.
	FinalScore *float64
}

// AttemptStats sums up all attempts of a package.
type AttemptStats struct {
	Participants int
	Attempts     int
	// Completed counts attempts whose content was completed or passed.
	Completed int
}

// Paging selects a part of a listing.
type Paging struct {
	Limit  int
	Offset int
}

// AttemptPage is one page of the report.
type AttemptPage struct {
	Items    []AttemptRow
	Stats    AttemptStats
	Settings Settings
	Paging   Paging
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
