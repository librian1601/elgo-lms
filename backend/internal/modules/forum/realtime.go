package forum

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
)

// SocketRoute is the WebSocket of one forum.
const SocketRoute = "/api/v1/ws/forums/{id}"

// socketPath is the SocketRoute of a forum.
func socketPath(forumID uuid.UUID) string { return "/api/v1/ws/forums/" + forumID.String() }

// Broadcaster reaches the clients connected to a room; *realtime.Hub satisfies
// it. Delivery is best effort: whatever it announces is already stored.
type Broadcaster interface {
	Publish(ctx context.Context, room string, msg realtime.Message) error
}

// SocketPayload is the payload of every forum message.
type SocketPayload struct {
	ForumID  uuid.UUID  `json:"forum_id"`
	ThreadID uuid.UUID  `json:"thread_id"`
	PostID   *uuid.UUID `json:"post_id,omitempty"`
}

// Live connects the forum module to the realtime hub.
type Live struct {
	service *Service
}

var _ realtime.RoomResolver = Live{}

// NewLive creates a Live.
func NewLive(service *Service) Live {
	return Live{service: service}
}

// ResolveRooms implements realtime.RoomResolver for SocketRoute: a connection
// follows the forum of its URL, if its user may read it.
func (l Live) ResolveRooms(ctx context.Context, userID uuid.UUID, r *http.Request) ([]string, error) {
	forumID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return nil, fmt.Errorf("forum.ResolveRooms: %w", apperr.ErrNotFound)
	}
	if _, err = l.service.read(ctx, userID, forumID); err != nil {
		return nil, fmt.Errorf("forum.ResolveRooms: %w", err)
	}
	return []string{realtime.ForumRoom(forumID)}, nil
}

// Subscribe forwards the events of this module to the room of their forum. It
// returns a function that removes the subscriptions.
func Subscribe(bus *eventbus.Bus, hub Broadcaster) (unsubscribe func()) {
	forward := func(ctx context.Context, event eventbus.Event) error {
		change, ok := changeOf(event)
		if !ok {
			return fmt.Errorf("forum: unexpected event %T", event)
		}
		room := realtime.ForumRoom(change.ForumID)
		msg, err := realtime.NewMessage(realtime.MessageType(event.EventName()), room, SocketPayload{
			ForumID: change.ForumID, ThreadID: change.ThreadID, PostID: change.PostID,
		})
		if err != nil {
			return fmt.Errorf("forum: %w", err)
		}
		ctx, cancel := context.WithTimeout(ctx, broadcastTimeout)
		defer cancel()
		if err = hub.Publish(ctx, room, msg); err != nil {
			return fmt.Errorf("forum: broadcast %s: %w", event.EventName(), err)
		}
		return nil
	}
	names := []string{
		EventThreadCreated, EventThreadUpdated, EventThreadDeleted,
		EventPostCreated, EventPostUpdated, EventPostDeleted,
	}
	removers := make([]func(), len(names))
	for i, name := range names {
		removers[i] = bus.Subscribe(name, forward)
	}
	return func() {
		for _, remove := range removers {
			remove()
		}
	}
}

// broadcastTimeout bounds one publication to the broker.
const broadcastTimeout = 5 * time.Second

func changeOf(event eventbus.Event) (Change, bool) {
	switch e := event.(type) {
	case ThreadCreated:
		return e.Change, true
	case ThreadUpdated:
		return e.Change, true
	case ThreadDeleted:
		return e.Change, true
	case PostCreated:
		return e.Change, true
	case PostUpdated:
		return e.Change, true
	case PostDeleted:
		return e.Change, true
	}
	return Change{}, false
}
