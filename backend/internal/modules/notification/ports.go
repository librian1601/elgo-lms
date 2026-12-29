package notification

import (
	"context"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
	"github.com/librian1601/elgo-lms/backend/internal/platform/worker"
)

// Store is the module-isolated persistence interface over notifications and
// notification_preferences.
type Store interface {
	CreateBatch(ctx context.Context, items []Notification) ([]Notification, error)
	List(ctx context.Context, userID uuid.UUID, unreadOnly bool, category Category, cursor *listCursor, limit int) ([]Notification, error)
	CountUnread(ctx context.Context, userID uuid.UUID) (int64, error)
	CountUnreadByUsers(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]int64, error)
	MarkRead(ctx context.Context, userID, notificationID uuid.UUID) (Notification, error)
	MarkAllRead(ctx context.Context, userID uuid.UUID) (int64, error)
	ListPreferences(ctx context.Context, userID uuid.UUID) ([]Preference, error)
	ListPreferencesForUsers(ctx context.Context, userIDs []uuid.UUID, category Category) (map[uuid.UUID]Preference, error)
	UpsertPreferences(ctx context.Context, userID uuid.UUID, items []PreferenceInput) ([]Preference, error)
}

// Broadcaster publishes realtime frames to user rooms; *realtime.Hub satisfies it.
type Broadcaster interface {
	Publish(ctx context.Context, room string, msg realtime.Message) error
}

// TicketIssuer issues single-use WebSocket handshake tickets.
type TicketIssuer interface {
	Issue(ctx context.Context, userID uuid.UUID) (string, error)
}

// JobEnqueuer schedules asynchronous email jobs on platform/worker.
type JobEnqueuer interface {
	Enqueue(ctx context.Context, opts worker.EnqueueOptions) (worker.Job, error)
}

// Mailer checks SMTP availability and sends notification emails via modules/iam.
type Mailer interface {
	IsSMTPConfigured(ctx context.Context) (bool, error)
	SendNotificationEmail(ctx context.Context, to, name, title, body, linkURL string) (sent bool, err error)
}

// RecipientInfo is the minimal user projection for email delivery.
type RecipientInfo struct {
	ID       uuid.UUID
	Email    string
	FullName string
	Active   bool
}

// UserDirectory resolves recipient details and active user IDs without SQL joins.
type UserDirectory interface {
	GetRecipient(ctx context.Context, userID uuid.UUID) (RecipientInfo, error)
	ListActiveUserIDs(ctx context.Context, limit, offset int32) ([]uuid.UUID, error)
}

// CourseReader resolves course titles and active rosters without SQL joins.
type CourseReader interface {
	GetCourseTitle(ctx context.Context, courseID uuid.UUID) (string, error)
	ListActiveStudentIDs(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error)
	ListActiveParticipantIDs(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error)
	ListGroupMemberIDs(ctx context.Context, courseID, groupID uuid.UUID) ([]uuid.UUID, error)
}

// ForumThreadInfo carries thread metadata for forum notification dispatch.
type ForumThreadInfo struct {
	CourseID    uuid.UUID
	ForumID     uuid.UUID
	ForumTitle  string
	ForumType   string
	ThreadID    uuid.UUID
	ThreadTitle string
	GroupID     *uuid.UUID
}

// ForumReader resolves forum thread details without SQL joins.
type ForumReader interface {
	GetThreadInfo(ctx context.Context, forumID, threadID uuid.UUID) (ForumThreadInfo, error)
}

// PortalAnnouncementInfo carries minimal announcement info for notifications.
type PortalAnnouncementInfo struct {
	ID        uuid.UUID
	Title     string
	BodyHTML  string
	Published bool
}

// PortalAgendaInfo carries minimal agenda info for notifications.
type PortalAgendaInfo struct {
	ID          uuid.UUID
	Title       string
	Description string
	Location    string
	Published   bool
}

// SitePortalReader reads portal announcements, agenda items, and site locale.
type SitePortalReader interface {
	GetAnnouncement(ctx context.Context, id uuid.UUID) (PortalAnnouncementInfo, error)
	GetAgendaItem(ctx context.Context, id uuid.UUID) (PortalAgendaInfo, error)
	DefaultLocale(ctx context.Context) string
}
