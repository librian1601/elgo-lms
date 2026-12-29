// Package notification implements the per-user Notification Center, category
// delivery preferences, live WebSocket push over platform/realtime, eventbus
// domain subscribers, and asynchronous SMTP delivery jobs registered on
// platform/worker — with zero cross-module SQL joins.
package notification

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// Category groups notifications for filtering and delivery preferences.
type Category string

const (
	CategoryAssignment   Category = "assignment"
	CategoryQuiz         Category = "quiz"
	CategoryGrade        Category = "grade"
	CategoryAnnouncement Category = "announcement"
	CategoryEnrollment   Category = "enrollment"
	CategorySystem       Category = "system"
)

const (
	defaultListLimit = 20
	maxListLimit     = 100
	dispatchBatch    = 200
	maxFanOutUsers   = 5000
	broadcastTimeout = 5 * time.Second
)

var allCategories = []Category{
	CategoryAssignment,
	CategoryQuiz,
	CategoryGrade,
	CategoryAnnouncement,
	CategoryEnrollment,
	CategorySystem,
}

// AllCategories returns the canonical ordered list of notification categories.
func AllCategories() []Category {
	out := make([]Category, len(allCategories))
	copy(out, allCategories)
	return out
}

// ValidCategory reports whether c is one of the 6 supported categories.
func ValidCategory(c Category) bool {
	switch c {
	case CategoryAssignment, CategoryQuiz, CategoryGrade, CategoryAnnouncement, CategoryEnrollment, CategorySystem:
		return true
	default:
		return false
	}
}

// Notification is a single persisted in-app notification row.
type Notification struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Category  Category
	EventType string
	Title     string
	Body      string
	LinkURL   string
	Metadata  map[string]any
	ReadAt    *time.Time
	CreatedAt time.Time
}

// ListQuery selects one keyset-paginated page of notifications.
type ListQuery struct {
	UnreadOnly bool
	Category   Category
	Limit      int
	Cursor     string
}

// NotificationPage is a paginated notification response with live unread count.
type NotificationPage struct {
	Items       []Notification
	UnreadCount int64
	NextCursor  *string
}

// Preference stores in-app and email opt-in flags for one category.
type Preference struct {
	Category     Category
	InAppEnabled bool
	EmailEnabled bool
	UpdatedAt    *time.Time
}

// PreferenceInput is one entry submitted to UpdatePreferences.
type PreferenceInput struct {
	Category     Category
	InAppEnabled bool
	EmailEnabled bool
}

// PreferencesResult returns all 6 categories plus current SMTP availability.
type PreferencesResult struct {
	Items       []Preference
	SMTPEnabled bool
}

// RealtimeTicket is a single-use WebSocket handshake ticket for /api/v1/ws/notifications.
type RealtimeTicket struct {
	Ticket       string
	ExpiresAt    time.Time
	Path         string
	Subprotocols []string
}

// DispatchInput describes one domain event to fan out to recipients.
type DispatchInput struct {
	RecipientIDs []uuid.UUID
	ActorID      *uuid.UUID
	Category     Category
	EventType    string
	Title        string
	Body         string
	LinkURL      string
	Metadata     map[string]any
}

type listCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

func encodeCursor(createdAt time.Time, id uuid.UUID) string {
	raw := createdAt.UTC().Format(time.RFC3339Nano) + "|" + id.String()
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeCursor(raw string) (listCursor, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil {
		return listCursor{}, apperr.Invalid("cursor", "is malformed")
	}
	tsStr, idStr, ok := strings.Cut(string(decoded), "|")
	if !ok {
		return listCursor{}, apperr.Invalid("cursor", "is malformed")
	}
	ts, err := time.Parse(time.RFC3339Nano, tsStr)
	if err != nil {
		return listCursor{}, apperr.Invalid("cursor", "is malformed")
	}
	id, err := uuid.Parse(idStr)
	if err != nil {
		return listCursor{}, apperr.Invalid("cursor", "is malformed")
	}
	return listCursor{CreatedAt: ts.UTC(), ID: id}, nil
}

// sanitizeInternalLink allows only relative in-app paths starting with a single
// slash ("/") so untrusted input can never introduce open-redirect targets.
func sanitizeInternalLink(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "//") {
		return ""
	}
	if strings.ContainsAny(trimmed, "\r\n\x00\\") {
		return ""
	}
	return trimmed
}

func marshalMetadata(meta map[string]any) ([]byte, error) {
	if len(meta) == 0 {
		return []byte(`{}`), nil
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		return nil, fmt.Errorf("marshal notification metadata: %w", err)
	}
	return raw, nil
}

func unmarshalMetadata(raw []byte) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}
