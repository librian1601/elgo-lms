package notification

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
	"github.com/librian1601/elgo-lms/backend/internal/platform/worker"
)

// Dependencies wires a notification Service. Optional dependencies (Broadcaster,
// Tickets, Enqueuer, Mailer, Users, Courses, Forums, Portal) may be nil in
// focused unit tests.
type Dependencies struct {
	Store       Store
	Broadcaster Broadcaster
	Tickets     TicketIssuer
	Enqueuer    JobEnqueuer
	Mailer      Mailer
	Users       UserDirectory
	Courses     CourseReader
	Forums      ForumReader
	Portal      SitePortalReader
	Logger      *slog.Logger
}

// Service manages notifications, user preferences, realtime pushes, and email jobs.
type Service struct {
	store       Store
	broadcaster Broadcaster
	tickets     TicketIssuer
	enqueuer    JobEnqueuer
	mailer      Mailer
	users       UserDirectory
	courses     CourseReader
	forums      ForumReader
	portal      SitePortalReader
	logger      *slog.Logger
	now         func() time.Time
}

// NewService constructs a Service.
func NewService(deps Dependencies) *Service {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		store:       deps.Store,
		broadcaster: deps.Broadcaster,
		tickets:     deps.Tickets,
		enqueuer:    deps.Enqueuer,
		mailer:      deps.Mailer,
		users:       deps.Users,
		courses:     deps.Courses,
		forums:      deps.Forums,
		portal:      deps.Portal,
		logger:      logger,
		now:         time.Now,
	}
}

// List returns keyset-paginated notifications for userID along with live unread_count.
func (s *Service) List(ctx context.Context, userID uuid.UUID, q ListQuery) (NotificationPage, error) {
	limit := q.Limit
	if limit == 0 {
		limit = defaultListLimit
	}
	if limit < 1 || limit > maxListLimit {
		return NotificationPage{}, apperr.Invalid("limit", "must be between 1 and 100")
	}
	if q.Category != "" && !ValidCategory(q.Category) {
		return NotificationPage{}, apperr.Invalid("category", "must be a valid notification category")
	}
	var cursor *listCursor
	if strings.TrimSpace(q.Cursor) != "" {
		parsed, err := decodeCursor(q.Cursor)
		if err != nil {
			return NotificationPage{}, err
		}
		cursor = &parsed
	}

	items, err := s.store.List(ctx, userID, q.UnreadOnly, q.Category, cursor, limit+1)
	if err != nil {
		return NotificationPage{}, fmt.Errorf("notification.List: %w", err)
	}
	var nextCursor *string
	if len(items) > limit {
		items = items[:limit]
		last := items[len(items)-1]
		encoded := encodeCursor(last.CreatedAt, last.ID)
		nextCursor = &encoded
	}
	unread, err := s.store.CountUnread(ctx, userID)
	if err != nil {
		return NotificationPage{}, fmt.Errorf("notification.List: %w", err)
	}
	return NotificationPage{
		Items:       items,
		UnreadCount: unread,
		NextCursor:  nextCursor,
	}, nil
}

// UnreadCount returns the current unread count for userID.
func (s *Service) UnreadCount(ctx context.Context, userID uuid.UUID) (int64, error) {
	count, err := s.store.CountUnread(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("notification.UnreadCount: %w", err)
	}
	return count, nil
}

// MarkRead marks one notification belonging to userID as read and broadcasts
// notification.read to the user's open tabs. Returns ErrNotFound if not found
// or owned by another user.
func (s *Service) MarkRead(ctx context.Context, userID, notificationID uuid.UUID) (Notification, error) {
	item, err := s.store.MarkRead(ctx, userID, notificationID)
	if err != nil {
		return Notification{}, fmt.Errorf("notification.MarkRead: %w", err)
	}
	unread, err := s.store.CountUnread(ctx, userID)
	if err != nil {
		s.logger.WarnContext(ctx, "count unread after mark read", slog.Any("error", err))
		return item, nil
	}
	s.publishToUser(ctx, userID, realtime.TypeNotificationRead, ReadPayload{
		NotificationID: item.ID,
		UnreadCount:    unread,
	})
	return item, nil
}

// MarkAllRead marks all unread notifications of userID as read and broadcasts
// notification.read_all across the user's open tabs.
func (s *Service) MarkAllRead(ctx context.Context, userID uuid.UUID) (int64, error) {
	updated, err := s.store.MarkAllRead(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("notification.MarkAllRead: %w", err)
	}
	s.publishToUser(ctx, userID, realtime.TypeNotificationReadAll, ReadAllPayload{
		UnreadCount: 0,
	})
	return updated, nil
}

// GetPreferences returns all 6 categories with stored overrides merged over
// defaults (both in-app and email enabled by default), plus SMTP availability.
func (s *Service) GetPreferences(ctx context.Context, userID uuid.UUID) (PreferencesResult, error) {
	stored, err := s.store.ListPreferences(ctx, userID)
	if err != nil {
		return PreferencesResult{}, fmt.Errorf("notification.GetPreferences: %w", err)
	}
	smtpEnabled := false
	if s.mailer != nil {
		configured, smtpErr := s.mailer.IsSMTPConfigured(ctx)
		if smtpErr != nil {
			s.logger.WarnContext(ctx, "check smtp for notification preferences", slog.Any("error", smtpErr))
		} else {
			smtpEnabled = configured
		}
	}
	return PreferencesResult{
		Items:       mergeDefaultPreferences(stored),
		SMTPEnabled: smtpEnabled,
	}, nil
}

// UpdatePreferences validates and saves per-category delivery preferences.
func (s *Service) UpdatePreferences(ctx context.Context, userID uuid.UUID, items []PreferenceInput) (PreferencesResult, error) {
	if len(items) == 0 {
		return PreferencesResult{}, apperr.Invalid("items", "at least one preference entry is required")
	}
	seen := make(map[Category]struct{}, len(items))
	for _, item := range items {
		if !ValidCategory(item.Category) {
			return PreferencesResult{}, apperr.Invalid("items", fmt.Sprintf("unknown category %q", item.Category))
		}
		if _, dup := seen[item.Category]; dup {
			return PreferencesResult{}, apperr.Invalid("items", fmt.Sprintf("duplicate category %q", item.Category))
		}
		seen[item.Category] = struct{}{}
	}
	stored, err := s.store.UpsertPreferences(ctx, userID, items)
	if err != nil {
		return PreferencesResult{}, fmt.Errorf("notification.UpdatePreferences: %w", err)
	}
	smtpEnabled := false
	if s.mailer != nil {
		configured, smtpErr := s.mailer.IsSMTPConfigured(ctx)
		if smtpErr != nil {
			s.logger.WarnContext(ctx, "check smtp after update preferences", slog.Any("error", smtpErr))
		} else {
			smtpEnabled = configured
		}
	}
	return PreferencesResult{
		Items:       mergeDefaultPreferences(stored),
		SMTPEnabled: smtpEnabled,
	}, nil
}

// IssueRealtimeTicket issues a single-use WebSocket ticket for userID.
func (s *Service) IssueRealtimeTicket(ctx context.Context, userID uuid.UUID) (RealtimeTicket, error) {
	if s.tickets == nil {
		return RealtimeTicket{}, apperr.Unavailable("realtime_unavailable", "realtime notifications are not configured")
	}
	issuedAt := s.now().UTC()
	ticket, err := s.tickets.Issue(ctx, userID)
	if err != nil {
		return RealtimeTicket{}, fmt.Errorf("notification.IssueRealtimeTicket: %w", err)
	}
	return RealtimeTicket{
		Ticket:       ticket,
		ExpiresAt:    issuedAt.Add(realtime.TicketTTL),
		Path:         SocketRoute,
		Subprotocols: []string{realtime.Subprotocol, realtime.TicketSubprotocolPrefix + ticket},
	}, nil
}

// Dispatch fans out one event to recipients, skipping ActorID (no self-notify),
// honouring per-user in_app_enabled and email_enabled preferences, batch-writing
// in-app rows, pushing realtime frames, and queueing background email jobs.
func (s *Service) Dispatch(ctx context.Context, in DispatchInput) error {
	if !ValidCategory(in.Category) {
		return fmt.Errorf("notification.Dispatch: invalid category %q", in.Category)
	}
	title := strings.TrimSpace(in.Title)
	eventType := strings.TrimSpace(in.EventType)
	if title == "" || eventType == "" {
		return nil
	}
	recipients := deduplicateRecipients(in.RecipientIDs, in.ActorID, maxFanOutUsers)
	if len(recipients) == 0 {
		return nil
	}
	body := strings.TrimSpace(in.Body)
	linkURL := sanitizeInternalLink(in.LinkURL)
	now := s.now().UTC()

	for start := 0; start < len(recipients); start += dispatchBatch {
		end := min(start+dispatchBatch, len(recipients))
		chunk := recipients[start:end]

		prefsByUser, err := s.store.ListPreferencesForUsers(ctx, chunk, in.Category)
		if err != nil {
			return fmt.Errorf("notification.Dispatch: preferences: %w", err)
		}

		toCreate := make([]Notification, 0, len(chunk))
		inAppUsers := make([]uuid.UUID, 0, len(chunk))
		emailUsers := make([]uuid.UUID, 0, len(chunk))

		for _, uid := range chunk {
			inApp := true
			email := true
			if pref, has := prefsByUser[uid]; has {
				inApp = pref.InAppEnabled
				email = pref.EmailEnabled
			}
			if inApp {
				id, idErr := uuid.NewV7()
				if idErr != nil {
					return fmt.Errorf("notification.Dispatch: uuid: %w", idErr)
				}
				toCreate = append(toCreate, Notification{
					ID:        id,
					UserID:    uid,
					Category:  in.Category,
					EventType: eventType,
					Title:     title,
					Body:      body,
					LinkURL:   linkURL,
					Metadata:  in.Metadata,
					CreatedAt: now,
				})
				inAppUsers = append(inAppUsers, uid)
			}
			if email {
				emailUsers = append(emailUsers, uid)
			}
		}

		if len(toCreate) > 0 {
			saved, createErr := s.store.CreateBatch(ctx, toCreate)
			if createErr != nil {
				return fmt.Errorf("notification.Dispatch: create batch: %w", createErr)
			}
			if s.broadcaster != nil {
				unreadMap, countErr := s.store.CountUnreadByUsers(ctx, inAppUsers)
				if countErr != nil {
					s.logger.WarnContext(ctx, "count unread after dispatch", slog.Any("error", countErr))
				}
				for _, item := range saved {
					s.publishToUser(ctx, item.UserID, realtime.TypeNotificationCreated, CreatedPayload{
						Notification: toWireNotification(item),
						UnreadCount:  unreadMap[item.UserID],
					})
				}
			}
		}

		if len(emailUsers) > 0 && s.enqueuer != nil {
			for _, uid := range emailUsers {
				_, enqErr := s.enqueuer.Enqueue(ctx, worker.EnqueueOptions{
					JobType:     JobTypeSendEmail,
					MaxAttempts: worker.DefaultMaxAttempts,
					Payload: EmailJobPayload{
						UserID:   uid,
						Category: in.Category,
						Title:    title,
						Body:     body,
						LinkURL:  linkURL,
					},
				})
				if enqErr != nil {
					s.logger.WarnContext(ctx, "enqueue notification email job failed",
						slog.String("user_id", uid.String()),
						slog.String("event_type", eventType),
						slog.Any("error", enqErr))
				}
			}
		}
	}
	return nil
}

func (s *Service) publishToUser(ctx context.Context, userID uuid.UUID, msgType realtime.MessageType, payload any) {
	if s.broadcaster == nil {
		return
	}
	room := realtime.UserRoom(userID)
	msg, err := realtime.NewMessage(msgType, room, payload)
	if err != nil {
		s.logger.WarnContext(ctx, "build notification realtime frame", slog.Any("error", err))
		return
	}
	pubCtx, cancel := context.WithTimeout(ctx, broadcastTimeout)
	defer cancel()
	if err := s.broadcaster.Publish(pubCtx, room, msg); err != nil {
		s.logger.WarnContext(ctx, "publish notification realtime frame",
			slog.String("room", room), slog.String("type", string(msgType)), slog.Any("error", err))
	}
}

func mergeDefaultPreferences(stored []Preference) []Preference {
	byCat := make(map[Category]Preference, len(stored))
	for _, p := range stored {
		byCat[p.Category] = p
	}
	out := make([]Preference, len(allCategories))
	for i, cat := range allCategories {
		if existing, ok := byCat[cat]; ok {
			out[i] = existing
			continue
		}
		out[i] = Preference{
			Category:     cat,
			InAppEnabled: true,
			EmailEnabled: true,
		}
	}
	return out
}

func deduplicateRecipients(ids []uuid.UUID, exclude *uuid.UUID, capMax int) []uuid.UUID {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[uuid.UUID]struct{}, min(len(ids), capMax))
	out := make([]uuid.UUID, 0, min(len(ids), capMax))
	for _, id := range ids {
		if id == uuid.Nil {
			continue
		}
		if exclude != nil && id == *exclude {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
		if capMax > 0 && len(out) >= capMax {
			break
		}
	}
	return out
}
