// Package eventbus is the in-memory publish/subscribe dispatcher that modules use
// to communicate. Delivery is best effort and does not survive a restart.
//
// Publish only after the database transaction that caused the event committed.
package eventbus

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"slices"
	"sync"
)

// ErrClosed is returned when publishing on a bus that has finished closing.
var ErrClosed = errors.New("eventbus: closed")

// Event is a typed domain event. EventName identifies its subscribers, for
// example "quiz.graded". Payloads are shared between handlers: treat them as
// read-only.
type Event interface {
	EventName() string
}

// Handler reacts to an event. It should return promptly once ctx is cancelled.
type Handler func(ctx context.Context, event Event) error

type subscription struct {
	handler Handler
}

// Bus dispatches events to subscribers. It is safe for concurrent use.
type Bus struct {
	logger *slog.Logger

	// abort is cancelled when Close gives up waiting for async handlers.
	abort       context.Context
	cancelAbort context.CancelFunc

	mu       sync.Mutex
	subs     map[string][]*subscription
	inflight int // async dispatches still running
	closing  bool
	drained  chan struct{} // closed once closing and inflight == 0
}

// New creates an empty bus. Call Close to stop it.
func New(logger *slog.Logger) *Bus {
	abort, cancel := context.WithCancel(context.Background())
	return &Bus{
		logger:      logger,
		abort:       abort,
		cancelAbort: cancel,
		subs:        make(map[string][]*subscription),
		drained:     make(chan struct{}),
	}
}

// Subscribe registers handler for events named name. The returned function
// removes the subscription and may be called more than once.
func (b *Bus) Subscribe(name string, handler Handler) (unsubscribe func()) {
	sub := &subscription{handler: handler}

	b.mu.Lock()
	defer b.mu.Unlock()
	b.subs[name] = append(b.subs[name], sub)

	return func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		// Clone so that snapshots held by running dispatches stay intact.
		b.subs[name] = slices.DeleteFunc(slices.Clone(b.subs[name]), func(s *subscription) bool {
			return s == sub
		})
	}
}

// Publish runs the subscribers of event one after another on the calling
// goroutine, in subscription order. A failing or panicking handler does not stop
// the others; their errors are joined. Cancelling ctx skips the handlers that
// have not started yet.
func (b *Bus) Publish(ctx context.Context, event Event) error {
	b.mu.Lock()
	if b.closedLocked() {
		b.mu.Unlock()
		return ErrClosed
	}
	subs := b.subs[event.EventName()]
	b.mu.Unlock()

	// Handlers run without the lock, so they may publish or subscribe.
	return dispatch(ctx, subs, event)
}

// PublishAsync runs the subscribers of event on a new goroutine and logs their
// errors. Handlers keep the values of ctx but not its cancellation, so work
// triggered by an HTTP request outlives the request. Their context is cancelled
// only if Close runs out of time.
func (b *Bus) PublishAsync(ctx context.Context, event Event) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closedLocked() {
		return ErrClosed
	}
	subs := b.subs[event.EventName()]
	if len(subs) == 0 {
		return nil
	}
	b.inflight++

	handlerCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	// b.abort carries the bus lifetime, which no request context can provide.
	stopAbort := context.AfterFunc(b.abort, cancel) //nolint:contextcheck // intentional, see above

	go func() {
		defer b.done()
		defer cancel()
		defer stopAbort()

		if err := dispatch(handlerCtx, subs, event); err != nil {
			b.logger.ErrorContext(handlerCtx, "async event handling failed",
				slog.String("event", event.EventName()), slog.Any("error", err))
		}
	}()
	return nil
}

// Close waits for async handlers, including events they publish while draining,
// and then rejects further publishing. If ctx ends first, Close cancels the
// context of the running handlers and returns the ctx error without waiting.
func (b *Bus) Close(ctx context.Context) error {
	b.mu.Lock()
	if !b.closing {
		b.closing = true
		if b.inflight == 0 {
			close(b.drained)
		}
	}
	b.mu.Unlock()

	select {
	case <-b.drained:
		b.cancelAbort()
		return nil
	case <-ctx.Done():
		b.cancelAbort()
		return fmt.Errorf("eventbus.Close: %w", ctx.Err())
	}
}

func (b *Bus) closedLocked() bool {
	return b.closing && b.inflight == 0
}

func (b *Bus) done() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.inflight--
	if b.closedLocked() {
		close(b.drained)
	}
}

func dispatch(ctx context.Context, subs []*subscription, event Event) error {
	var errs []error
	for _, sub := range subs {
		if err := ctx.Err(); err != nil {
			errs = append(errs, err)
			break
		}
		if err := invoke(ctx, sub.handler, event); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("eventbus: %s: %w", event.EventName(), errors.Join(errs...))
	}
	return nil
}

func invoke(ctx context.Context, handler Handler, event Event) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("handler panic: %v\n%s", r, debug.Stack())
		}
	}()
	return handler(ctx, event)
}
