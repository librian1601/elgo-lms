// Package attendance owns attendance sessions, teacher roll-call records,
// student self-marking, summaries, and CSV exports. Activity rows belong to
// activity, enrolments/rosters to course, and user identities to iam.
package attendance

import (
	"time"

	"github.com/google/uuid"
)

// KindAttendance matches activity.KindAttendance.
const KindAttendance = "attendance"

// Attendance record statuses persisted in attendance_records.status.
const (
	StatusPresent = "present"
	StatusLate    = "late"
	StatusExcused = "excused"
	StatusAbsent  = "absent"
)

const (
	maxTitleLen       = 200
	maxDescriptionLen = 2000
	maxRemarksLen     = 500
	maxCodeLen        = 32
	maxBulkRecords    = 500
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

// AttendanceActivity pairs an attendance activity row with caller permission.
type AttendanceActivity struct {
	Activity  Activity
	CanManage bool
}

// NewAttendance is the input to CreateAttendance.
type NewAttendance struct {
	Title     string
	Summary   string
	IsVisible bool
}

// Session holds one attendance_sessions row.
type Session struct {
	ID            uuid.UUID
	ActivityID    uuid.UUID
	Title         string
	Description   string
	StartsAt      time.Time
	EndsAt        time.Time
	AllowSelfMark bool
	SelfMarkCode  *string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Record holds one attendance_records row.
type Record struct {
	ID         uuid.UUID
	SessionID  uuid.UUID
	UserID     uuid.UUID
	Status     string
	Remarks    string
	MarkedBy   uuid.UUID
	MarkedAt   time.Time
	SelfMarked bool
}

// SessionCounts aggregates status totals for one session.
type SessionCounts struct {
	Present     int
	Late        int
	Excused     int
	Absent      int
	TotalMarked int
}

// SessionView enriches Session with caller-appropriate state.
type SessionView struct {
	Session
	RequiresCode      bool
	VisibleCode       *string
	IsOpenForSelfMark bool
	MyRecord          *Record
	Counts            *SessionCounts
}

// SessionList is the response of ListSessions.
type SessionList struct {
	Items     []SessionView
	CanManage bool
}

// NewSession is the input to CreateSession.
type NewSession struct {
	Title         string
	Description   string
	StartsAt      time.Time
	EndsAt        time.Time
	AllowSelfMark bool
	SelfMarkCode  *string
}

// OptionalString distinguishes omitted vs null vs value in PATCH bodies.
type OptionalString struct {
	Set   bool
	Value *string
}

// SessionChanges is the input to UpdateSession.
type SessionChanges struct {
	Title         *string
	Description   *string
	StartsAt      *time.Time
	EndsAt        *time.Time
	AllowSelfMark *bool
	SelfMarkCode  OptionalString
}

// Person is a resolved user summary from iam (with email_visibility applied).
type Person struct {
	ID        uuid.UUID
	Username  string
	FullName  string
	Email     string
	AvatarURL string
}

// RosterEntry combines a course participant with their record in one session.
type RosterEntry struct {
	UserID     uuid.UUID
	Username   string
	FullName   string
	Email      string
	AvatarURL  string
	Status     *string
	Remarks    string
	MarkedBy   *uuid.UUID
	MarkedAt   *time.Time
	SelfMarked bool
}

// SessionRecordsView is the teacher roll-call view for one session.
type SessionRecordsView struct {
	Session SessionView
	Items   []RosterEntry
}

// RecordInput is one entry in PutSessionRecords.
type RecordInput struct {
	UserID  uuid.UUID
	Status  string
	Remarks string
}

// StudentSummary aggregates one student's attendance across all live sessions.
type StudentSummary struct {
	UserID         uuid.UUID
	Username       string
	FullName       string
	Email          string
	AvatarURL      string
	PresentCount   int
	LateCount      int
	ExcusedCount   int
	AbsentCount    int
	UnmarkedCount  int
	AttendanceRate float64
}

// Summary is the response of GetSummary.
type Summary struct {
	ActivityID    uuid.UUID
	TotalSessions int
	CanManage     bool
	Students      []StudentSummary
}

// CSVExport is a rendered UTF-8 BOM CSV file ready to stream.
type CSVExport struct {
	Filename string
	Content  []byte
}
