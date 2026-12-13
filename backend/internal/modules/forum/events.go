package forum

import (
	"time"

	"github.com/google/uuid"
)

// Names of the events published by this module, each after its commit. They are
// also the types of the realtime messages of a forum room.
const (
	EventThreadCreated = "forum.thread_created"
	EventThreadUpdated = "forum.thread_updated"
	EventThreadDeleted = "forum.thread_deleted"
	EventPostCreated   = "forum.post_created"
	EventPostUpdated   = "forum.post_updated"
	EventPostDeleted   = "forum.post_deleted"
)

// Change says what happened where. It carries ids only: readers fetch the
// content through the API, which applies their permissions.
type Change struct {
	ForumID  uuid.UUID
	ThreadID uuid.UUID
	// PostID is nil for thread events.
	PostID     *uuid.UUID
	ActorID    uuid.UUID
	OccurredAt time.Time
}

// ThreadCreated is published after a discussion was started.
type ThreadCreated struct{ Change }

// EventName implements eventbus.Event.
func (ThreadCreated) EventName() string { return EventThreadCreated }

// ThreadUpdated is published after a discussion was edited, pinned or locked.
type ThreadUpdated struct{ Change }

// EventName implements eventbus.Event.
func (ThreadUpdated) EventName() string { return EventThreadUpdated }

// ThreadDeleted is published after a discussion was deleted.
type ThreadDeleted struct{ Change }

// EventName implements eventbus.Event.
func (ThreadDeleted) EventName() string { return EventThreadDeleted }

// PostCreated is published after a reply was added.
type PostCreated struct{ Change }

// EventName implements eventbus.Event.
func (PostCreated) EventName() string { return EventPostCreated }

// PostUpdated is published after a reply was edited.
type PostUpdated struct{ Change }

// EventName implements eventbus.Event.
func (PostUpdated) EventName() string { return EventPostUpdated }

// PostDeleted is published after a reply was deleted.
type PostDeleted struct{ Change }

// EventName implements eventbus.Event.
func (PostDeleted) EventName() string { return EventPostDeleted }
