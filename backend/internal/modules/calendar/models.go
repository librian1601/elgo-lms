// Package calendar aggregates per-user academic schedules across enrolled and
// managed courses plus published portal agenda items through narrow Go ports
// (zero cross-module SQL), and serves personal RFC 5545 .ics feeds protected
// by SHA-256 hashed 32-byte random tokens.
package calendar

import (
	"html"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

// SourceType identifies the origin of a unified calendar event.
type SourceType string

const (
	SourceAssignmentDue     SourceType = "assignment_due"
	SourceQuizOpen          SourceType = "quiz_open"
	SourceQuizClose         SourceType = "quiz_close"
	SourceAttendanceSession SourceType = "attendance_session"
	SourcePortalAgenda      SourceType = "portal_agenda"
)

const (
	// MaxQuerySpanDays caps the inclusive date span accepted by GET /api/v1/calendar/events.
	MaxQuerySpanDays = 180
	// FeedLookbackDays and FeedLookaheadDays bound the personal .ics feed window.
	FeedLookbackDays  = 30
	FeedLookaheadDays = 180

	dateLayout = "2006-01-02"
)

// ValidSourceType reports whether st is a recognized calendar event source.
func ValidSourceType(st SourceType) bool {
	switch st {
	case SourceAssignmentDue, SourceQuizOpen, SourceQuizClose, SourceAttendanceSession, SourcePortalAgenda:
		return true
	default:
		return false
	}
}

// Event is one chronologically ordered entry in the unified calendar.
type Event struct {
	ID          string
	SourceType  SourceType
	Title       string
	Description string
	StartsAt    time.Time
	EndsAt      *time.Time
	AllDay      bool
	CourseID    *uuid.UUID
	CourseCode  string
	CourseTitle string
	ActivityID  *uuid.UUID
	LinkURL     string
}

// CourseOption is a filterable course accessible to the signed-in user.
type CourseOption struct {
	ID    uuid.UUID
	Code  string
	Title string
}

// EventList is the response payload of ListEvents.
type EventList struct {
	From    string
	To      string
	Items   []Event
	Courses []CourseOption
}

// ListQuery filters ListEvents.
type ListQuery struct {
	From     *string
	To       *string
	CourseID *uuid.UUID
	Types    []SourceType
}

// FeedTokenRecord is the persisted SHA-256 token metadata for one user.
type FeedTokenRecord struct {
	UserID    uuid.UUID
	TokenHash string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// FeedTokenStatus reports whether a user has an active personal feed token
// without ever revealing the secret.
type FeedTokenStatus struct {
	HasToken  bool
	CreatedAt *time.Time
	UpdatedAt *time.Time
}

// FeedTokenIssued holds the one-time raw token returned upon creation/rotation.
type FeedTokenIssued struct {
	Token     string
	FeedURL   string
	CreatedAt time.Time
	UpdatedAt time.Time
}

var (
	htmlTagPattern    = regexp.MustCompile(`<[^>]*>`)
	whitespacePattern = regexp.MustCompile(`\s+`)
)

const maxPreviewRunes = 240

// plainPreview strips HTML tags, unescapes entities, collapses whitespace, and
// truncates to maxPreviewRunes for clean calendar descriptions.
func plainPreview(raw string) string {
	cleaned := htmlTagPattern.ReplaceAllString(raw, " ")
	cleaned = html.UnescapeString(cleaned)
	cleaned = strings.TrimSpace(whitespacePattern.ReplaceAllString(cleaned, " "))
	runes := []rune(cleaned)
	if len(runes) <= maxPreviewRunes {
		return cleaned
	}
	return strings.TrimSpace(string(runes[:maxPreviewRunes])) + "…"
}
