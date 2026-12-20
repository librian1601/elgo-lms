// Package assignment owns assignments and their submissions: the work students
// hand in and the grades they get for it. The activity an assignment belongs to
// is owned by the activity module.
package assignment

import (
	"io"
	"time"

	"github.com/google/uuid"
)

// Capabilities checked by this module, seeded by migration 00002.
const (
	CapActivityManage = "activity:manage"
	CapSubmit         = "assignment:submit"
	CapGrade          = "assignment:grade"
)

// kindAssignment is the activities.kind of every assignment.
const kindAssignment = "assignment"

// Submission types: what a submission may contain.
const (
	TypeText = "text"
	TypeFile = "file"
	TypeBoth = "both"
)

// Submission states.
const (
	StatusSubmitted = "submitted"
	StatusGraded    = "graded"
)

// Codes of the conflicts this module reports to clients.
const (
	CodeSubmissionsClosed = "submissions_closed"
	CodeSubmissionGraded  = "submission_graded"
	CodeSubmissionChanged = "submission_changed"
)

const (
	// MaxFileSizeLimit is the largest limit an assignment can set.
	MaxFileSizeLimit = 25 << 20
	// DefaultMaxFileSize applies when the author chooses no limit.
	DefaultMaxFileSize = 10 << 20
	// DefaultMaxScore applies when the author chooses no maximum.
	DefaultMaxScore = 100
	// DownloadTTL is how long a signed download URL works. Anyone holding the
	// URL can use it, so it is kept short.
	DownloadTTL = 5 * time.Minute
)

// Activity is the part of an assignment that the activity module owns.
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

// ActivityChanges are the changes to that part; nil fields are left unchanged.
type ActivityChanges struct {
	Title     *string
	Summary   *string
	IsVisible *bool
}

func (c ActivityChanges) empty() bool {
	return c.Title == nil && c.Summary == nil && c.IsVisible == nil
}

// Settings is the assignments row: everything but the activity.
type Settings struct {
	ActivityID uuid.UUID
	// Instructions is untrusted markdown, stored as written. Whoever renders it
	// sanitizes it.
	Instructions     string
	SubmissionType   string
	MaxScore         float64
	DueAt            *time.Time
	AllowLate        bool
	LateCutoffAt     *time.Time
	MaxFileSizeBytes int64
	UpdatedAt        time.Time
}

// Assignment is an activity with its settings.
type Assignment struct {
	Activity Activity
	Settings Settings
}

// SubmissionFilter narrows a submission listing.
type SubmissionFilter struct {
	// Status keeps one status; empty keeps every one.
	Status string
	// OnlyUsers keeps the submissions of UserIDs.
	OnlyUsers bool
	UserIDs   []uuid.UUID
}

// Submission is the work of one user for one assignment.
type Submission struct {
	ID           uuid.UUID
	AssignmentID uuid.UUID
	UserID       uuid.UUID
	Status       string
	// TextContent is untrusted input.
	TextContent string
	// StorageKey locates the file and is never returned to clients.
	StorageKey  *string
	FileName    *string
	MimeType    *string
	FileSize    *int64
	SubmittedAt time.Time
	IsLate      bool
	Score       *float64
	Feedback    string
	GradedBy    *uuid.UUID
	GradedAt    *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// SubmissionDetail is a submission as it is returned to someone allowed to see
// it.
type SubmissionDetail struct {
	Submission
	// DownloadURL and DownloadExpiresAt are set when there is a file.
	DownloadURL       string
	DownloadExpiresAt time.Time
	// User is set for graders, while the account still exists.
	User *Participant
}

// Participant is what this module needs to know about a user.
type Participant struct {
	ID       uuid.UUID
	Username string
	FullName string
	Email    string
}

// Detail is an assignment as one user sees it.
type Detail struct {
	Assignment
	// MySubmission is nil when the user has not submitted.
	MySubmission *Submission
}

// NewAssignment is the input of Create; nil fields get their default.
type NewAssignment struct {
	Title            string
	Summary          string
	IsVisible        bool
	Instructions     string
	SubmissionType   *string
	MaxScore         *float64
	DueAt            *time.Time
	AllowLate        *bool
	LateCutoffAt     *time.Time
	MaxFileSizeBytes *int64
}

// OptionalTime is a change to a time that can also be removed.
type OptionalTime struct {
	// Set says that the time changes, to Value, which may be nil.
	Set   bool
	Value *time.Time
}

// Changes is the input of Update; unset fields are left unchanged.
type Changes struct {
	Activity         ActivityChanges
	Instructions     *string
	SubmissionType   *string
	MaxScore         *float64
	DueAt            OptionalTime
	AllowLate        *bool
	LateCutoffAt     OptionalTime
	MaxFileSizeBytes *int64
}

// Upload is a file handed in with a submission.
type Upload struct {
	FileName    string
	ContentType string
	Size        int64
	Content     io.Reader
}

// Work is the input of Submit. It replaces whatever was submitted before.
type Work struct {
	Text string
	File *Upload
}

// Grade is the input of GradeSubmission.
type Grade struct {
	Score    float64
	Feedback string
	// SubmittedAt, if set, is the version of the work the grader looked at.
	SubmittedAt *time.Time
}

// Page is a validated slice of a listing.
type Page struct {
	Limit  int32
	Offset int32
}

// SubmissionPage is one page of the submissions of an assignment.
type SubmissionPage struct {
	Items []SubmissionDetail
	Total int64
	Page  Page
}
