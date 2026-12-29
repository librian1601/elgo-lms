package notification

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
)

// SocketRoute is the personal WebSocket route for live notification delivery.
const SocketRoute = "/api/v1/ws/notifications"

// Live implements realtime.RoomResolver for SocketRoute. Every authenticated
// connection is bound strictly to the caller's own user:<userID> room so no
// client can ever subscribe to another user's notifications.
type Live struct{}

var _ realtime.RoomResolver = Live{}

// NewLive constructs the notification WebSocket room resolver.
func NewLive() Live {
	return Live{}
}

// ResolveRooms implements realtime.RoomResolver.
func (Live) ResolveRooms(_ context.Context, userID uuid.UUID, _ *http.Request) ([]string, error) {
	return []string{realtime.UserRoom(userID)}, nil
}

// WireNotification is the JSON representation pushed over WebSocket frames.
type WireNotification struct {
	ID        uuid.UUID      `json:"id"`
	Category  Category       `json:"category"`
	EventType string         `json:"event_type"`
	Title     string         `json:"title"`
	Body      string         `json:"body"`
	LinkURL   string         `json:"link_url"`
	Metadata  map[string]any `json:"metadata"`
	ReadAt    *time.Time     `json:"read_at,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
}

// CreatedPayload is pushed with realtime.TypeNotificationCreated.
type CreatedPayload struct {
	Notification WireNotification `json:"notification"`
	UnreadCount  int64            `json:"unread_count"`
}

// ReadPayload is pushed with realtime.TypeNotificationRead.
type ReadPayload struct {
	NotificationID uuid.UUID `json:"notification_id"`
	UnreadCount    int64     `json:"unread_count"`
}

// ReadAllPayload is pushed with realtime.TypeNotificationReadAll.
type ReadAllPayload struct {
	UnreadCount int64 `json:"unread_count"`
}

func toWireNotification(n Notification) WireNotification {
	meta := n.Metadata
	if meta == nil {
		meta = map[string]any{}
	}
	return WireNotification{
		ID:        n.ID,
		Category:  n.Category,
		EventType: n.EventType,
		Title:     n.Title,
		Body:      n.Body,
		LinkURL:   n.LinkURL,
		Metadata:  meta,
		ReadAt:    n.ReadAt,
		CreatedAt: n.CreatedAt.UTC(),
	}
}
