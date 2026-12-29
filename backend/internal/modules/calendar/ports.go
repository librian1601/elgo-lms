package calendar

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// TokenStore persists personal feed token hashes in calendar_feed_tokens.
type TokenStore interface {
	GetFeedTokenByUser(ctx context.Context, userID uuid.UUID) (FeedTokenRecord, error)
	UpsertFeedToken(ctx context.Context, userID uuid.UUID, tokenHash string) (FeedTokenRecord, error)
	DeleteFeedToken(ctx context.Context, userID uuid.UUID) error
	GetFeedUserByTokenHash(ctx context.Context, tokenHash string) (uuid.UUID, error)
}

// UserChecker verifies that a feed token owner is still an active account.
type UserChecker interface {
	IsUserActive(ctx context.Context, userID uuid.UUID) (bool, error)
}

// CourseSummary is a course visible to a user in their calendar.
type CourseSummary struct {
	ID                uuid.UUID
	Code              string
	Title             string
	CanViewHidden     bool
	VisibleSectionIDs map[uuid.UUID]struct{}
}

// CourseSource resolves courses accessible to a user (zero cross-module SQL).
type CourseSource interface {
	ListUserCourses(ctx context.Context, userID uuid.UUID) ([]CourseSummary, error)
}

// ActivitySummary is a lightweight calendar-capable activity projection.
type ActivitySummary struct {
	ID        uuid.UUID
	CourseID  uuid.UUID
	SectionID uuid.UUID
	Kind      string
	Title     string
	Summary   string
	IsVisible bool
}

// ActivitySource loads activities for a set of courses and kinds.
type ActivitySource interface {
	ListActivities(ctx context.Context, courseIDs []uuid.UUID, kinds []string) ([]ActivitySummary, error)
}

// AssignmentDueItem is an assignment with a due date in range.
type AssignmentDueItem struct {
	ActivityID   uuid.UUID
	Instructions string
	DueAt        time.Time
}

// AssignmentSource loads due-dated assignments in range.
type AssignmentSource interface {
	ListAssignmentsDue(ctx context.Context, activityIDs []uuid.UUID, fromAt, toAt time.Time) ([]AssignmentDueItem, error)
}

// QuizWindowItem is a quiz with open_at and/or close_at in range.
type QuizWindowItem struct {
	ActivityID   uuid.UUID
	Instructions string
	OpenAt       *time.Time
	CloseAt      *time.Time
}

// QuizSource loads quizzes with open/close windows in range.
type QuizSource interface {
	ListQuizWindows(ctx context.Context, activityIDs []uuid.UUID, fromAt, toAt time.Time) ([]QuizWindowItem, error)
}

// AttendanceSessionItem is a live attendance session overlapping range.
type AttendanceSessionItem struct {
	SessionID   uuid.UUID
	ActivityID  uuid.UUID
	Title       string
	Description string
	StartsAt    time.Time
	EndsAt      time.Time
}

// AttendanceSource loads attendance sessions overlapping range.
type AttendanceSource interface {
	ListAttendanceSessions(ctx context.Context, activityIDs []uuid.UUID, fromAt, toAt time.Time) ([]AttendanceSessionItem, error)
}

// PortalAgendaItem is a published portal agenda item overlapping range.
type PortalAgendaItem struct {
	ID          uuid.UUID
	Title       string
	Description string
	Location    string
	StartsAt    time.Time
	EndsAt      *time.Time
}

// PortalAgendaSource loads published portal agenda items overlapping range.
type PortalAgendaSource interface {
	ListPortalAgenda(ctx context.Context, fromAt, toAt time.Time) ([]PortalAgendaItem, error)
}

// CalendarNameSource resolves the institution name for X-WR-CALNAME.
type CalendarNameSource interface {
	InstitutionName(ctx context.Context) string
}
