package realtime

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Deadline is the exam timer of a room.
type Deadline struct {
	AttemptID uuid.UUID
	At        time.Time
	// Reason goes with exam.force_submit once At has passed. Empty means
	// ReasonTimeExpired; an attempt closed early reports who closed it.
	Reason string
}

// DeadlineSource is the authority on exam timers.
type DeadlineSource interface {
	// Deadlines returns the timers of those rooms that have a running one; other
	// rooms are left out. It receives every local room at once so that it can
	// answer with a single query.
	Deadlines(ctx context.Context, rooms []string) (map[string]Deadline, error)
}

// heartbeat collects the connections that joined since its last pass.
type heartbeat struct {
	mu     sync.Mutex
	joined []*client
	wake   chan struct{}
}

func (b *heartbeat) add(c *client) {
	b.mu.Lock()
	b.joined = append(b.joined, c)
	b.mu.Unlock()
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

func (b *heartbeat) takeJoined() []*client {
	b.mu.Lock()
	defer b.mu.Unlock()
	joined := b.joined
	b.joined = nil
	return joined
}

// StartTimerHeartbeat sends timer.sync to the local connections of every room
// with a deadline: when they join, then every interval, and at the deadline
// itself. From the deadline on, each connection is also sent exam.force_submit,
// once. It runs until ctx is cancelled or the hub closes.
//
// Every instance runs its own heartbeat, so nothing goes through the broker.
// Only connected clients are told: closing the attempts of absent students is the
// domain's job.
func (h *Hub) StartTimerHeartbeat(ctx context.Context, interval time.Duration, source DeadlineSource) error {
	if interval <= 0 {
		return fmt.Errorf("realtime.StartTimerHeartbeat: interval must be positive, got %s", interval)
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closing {
		return ErrClosed
	}
	beat := &heartbeat{wake: make(chan struct{}, 1)}
	// Connections that are already open count as just joined.
	for c := range h.clients {
		beat.add(c)
	}
	h.timers[beat] = struct{}{}
	h.wg.Add(1)

	ctx, cancel := context.WithCancel(ctx)
	stopWithHub := context.AfterFunc(h.stop, cancel) //nolint:contextcheck // the hub outlives ctx
	go func() {
		defer h.wg.Done()
		defer cancel()
		defer stopWithHub()
		defer func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			delete(h.timers, beat)
		}()
		h.runHeartbeat(ctx, interval, source, beat)
	}()
	return nil
}

func (h *Hub) runHeartbeat(ctx context.Context, interval time.Duration, source DeadlineSource, beat *heartbeat) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	// expiry fires at the earliest upcoming deadline seen so far.
	expiry := time.NewTimer(interval)
	expiry.Stop()
	defer expiry.Stop()
	var next time.Time

	for {
		var only []*client
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			beat.takeJoined()
		case <-expiry.C:
			next = time.Time{}
		case <-beat.wake:
			// Only the newcomers, so that a crowd joining at the start of an
			// exam does not resynchronize everybody over and over.
			if only = beat.takeJoined(); len(only) == 0 {
				continue
			}
		}

		if earliest := h.syncTimers(ctx, source, only); !earliest.IsZero() &&
			(next.IsZero() || earliest.Before(next)) {
			next = earliest
			expiry.Reset(max(time.Until(next), time.Millisecond))
		}
	}
}

// syncTimers updates the connections in only, or all of them when only is nil,
// and returns the earliest deadline still ahead.
func (h *Hub) syncTimers(ctx context.Context, source DeadlineSource, only []*client) (earliest time.Time) {
	targets := h.roomMembers(only)
	if len(targets) == 0 {
		return time.Time{}
	}

	var deadlines map[string]Deadline
	err := h.guard(ctx, func(ctx context.Context) (err error) {
		deadlines, err = source.Deadlines(ctx, slices.Collect(maps.Keys(targets)))
		return err
	})
	if err != nil {
		if ctx.Err() == nil {
			h.logger.WarnContext(ctx, "realtime: load deadlines", slog.Any("error", err))
		}
		return time.Time{}
	}

	for room, deadline := range deadlines {
		at := now()
		remaining := max(deadline.At.Sub(at), 0)
		tick, err := encodeAt(TypeTimerSync, room, at, TimerSyncPayload{
			// Rounded up, so that zero always means expired.
			DeadlineAt: deadline.At.UTC(), RemainingMS: int64((remaining + time.Millisecond - 1) / time.Millisecond),
		})
		if err != nil {
			h.logger.ErrorContext(ctx, "realtime: encode timer", slog.Any("error", err))
			continue
		}
		var force []byte
		if remaining == 0 {
			reason := deadline.Reason
			if reason == "" {
				reason = ReasonTimeExpired
			}
			force, err = encodeAt(TypeForceSubmit, room, at,
				ForceSubmitPayload{Reason: reason, AttemptID: deadline.AttemptID})
			if err != nil {
				h.logger.ErrorContext(ctx, "realtime: encode force submit", slog.Any("error", err))
				continue
			}
		} else if earliest.IsZero() || deadline.At.Before(earliest) {
			earliest = deadline.At
		}

		for _, c := range targets[room] {
			c.enqueue(tick)
			if force != nil && c.markExpired(room, deadline.At) {
				c.enqueue(force)
			}
		}
	}
	return earliest
}

// roomMembers groups the connections in only, or all of them, by room.
func (h *Hub) roomMembers(only []*client) map[string][]*client {
	h.mu.RLock()
	defer h.mu.RUnlock()
	members := make(map[string][]*client)
	if only == nil {
		for room, clients := range h.rooms {
			members[room] = slices.Collect(maps.Keys(clients))
		}
		return members
	}
	for _, c := range only {
		if _, open := h.clients[c]; !open {
			continue
		}
		for _, room := range c.info.Rooms {
			members[room] = append(members[room], c)
		}
	}
	return members
}

// markExpired reports whether this connection has yet to be told that deadline
// passed. An extended deadline counts as a new one.
func (c *client) markExpired(room string, deadline time.Time) bool {
	c.expiredMu.Lock()
	defer c.expiredMu.Unlock()
	if told, ok := c.expired[room]; ok && told.Equal(deadline) {
		return false
	}
	c.expired[room] = deadline
	return true
}

func encodeAt(typ MessageType, room string, at time.Time, payload any) ([]byte, error) {
	msg, err := NewMessage(typ, room, payload)
	if err != nil {
		return nil, err
	}
	msg.ServerTime = at
	data, err := json.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("realtime: encode %s: %w", typ, err)
	}
	return data, nil
}
