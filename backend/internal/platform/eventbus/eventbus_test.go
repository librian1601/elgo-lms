package eventbus

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const waitTimeout = 5 * time.Second

type testEvent struct{ name string }

func (e testEvent) EventName() string { return e.name }

func newTestBus(t *testing.T) *Bus {
	t.Helper()
	return New(slog.New(slog.DiscardHandler))
}

func closeBus(t *testing.T, bus *Bus) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()
	if err := bus.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func wait(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(waitTimeout):
		t.Fatal("timed out")
	}
}

func TestPublishDeliversInOrderToMatchingSubscribers(t *testing.T) {
	t.Parallel()
	bus := newTestBus(t)

	var got []string
	record := func(label string) Handler {
		return func(context.Context, Event) error {
			got = append(got, label)
			return nil
		}
	}
	bus.Subscribe("a", record("first"))
	unsubscribe := bus.Subscribe("a", record("second"))
	bus.Subscribe("a", record("third"))
	bus.Subscribe("b", record("other"))

	if err := bus.Publish(context.Background(), testEvent{"a"}); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	unsubscribe()
	unsubscribe()
	if err := bus.Publish(context.Background(), testEvent{"a"}); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	want := []string{"first", "second", "third", "first", "third"}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestPublishIsolatesFailingHandlers(t *testing.T) {
	t.Parallel()
	bus := newTestBus(t)

	errBoom := errors.New("boom")
	var reached bool
	bus.Subscribe("a", func(context.Context, Event) error { return errBoom })
	bus.Subscribe("a", func(context.Context, Event) error { panic("kaboom") })
	bus.Subscribe("a", func(context.Context, Event) error {
		reached = true
		return nil
	})

	if err := bus.Publish(context.Background(), testEvent{"a"}); !errors.Is(err, errBoom) {
		t.Errorf("err = %v, want it to wrap %v", err, errBoom)
	}
	if !reached {
		t.Error("last handler did not run")
	}
}

func TestPublishStopsWhenContextCancelled(t *testing.T) {
	t.Parallel()
	bus := newTestBus(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var second bool
	bus.Subscribe("a", func(context.Context, Event) error {
		cancel()
		return nil
	})
	bus.Subscribe("a", func(context.Context, Event) error {
		second = true
		return nil
	})

	if err := bus.Publish(ctx, testEvent{"a"}); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	if second {
		t.Error("handler ran after cancellation")
	}
}

// Run with -race: publishers, subscribers and unsubscribers work concurrently.
func TestConcurrentUse(t *testing.T) {
	t.Parallel()
	bus := newTestBus(t)

	const workers, rounds = 16, 100
	var delivered atomic.Int64
	bus.Subscribe("a", func(context.Context, Event) error {
		delivered.Add(1)
		return nil
	})

	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range rounds {
				unsubscribe := bus.Subscribe("a", func(context.Context, Event) error { return nil })
				if err := bus.Publish(context.Background(), testEvent{"a"}); err != nil {
					t.Errorf("Publish: %v", err)
				}
				if err := bus.PublishAsync(context.Background(), testEvent{"a"}); err != nil {
					t.Errorf("PublishAsync: %v", err)
				}
				unsubscribe()
			}
		})
	}
	wg.Wait()
	closeBus(t, bus)

	if got, want := delivered.Load(), int64(workers*rounds*2); got != want {
		t.Errorf("delivered = %d, want %d", got, want)
	}
}

// Publishing while Close runs must either deliver the event or report ErrClosed.
func TestCloseRacesWithPublishAsync(t *testing.T) {
	t.Parallel()
	bus := newTestBus(t)

	var accepted, delivered atomic.Int64
	bus.Subscribe("a", func(context.Context, Event) error {
		delivered.Add(1)
		return nil
	})

	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			err := bus.PublishAsync(context.Background(), testEvent{"a"})
			switch {
			case err == nil:
				accepted.Add(1)
			case !errors.Is(err, ErrClosed):
				t.Errorf("PublishAsync: %v", err)
			}
		})
	}
	closeBus(t, bus)
	wg.Wait()
	closeBus(t, bus) // idempotent; also waits for anything accepted late

	if accepted.Load() != delivered.Load() {
		t.Errorf("accepted = %d, delivered = %d", accepted.Load(), delivered.Load())
	}
}

func TestPublishAsyncOutlivesPublisherContext(t *testing.T) {
	t.Parallel()
	bus := newTestBus(t)

	type key struct{}
	release := make(chan struct{})
	var ctxErr error
	var value any
	bus.Subscribe("a", func(ctx context.Context, _ Event) error {
		<-release
		ctxErr, value = ctx.Err(), ctx.Value(key{})
		return nil
	})

	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), key{}, "req-1"))
	if err := bus.PublishAsync(ctx, testEvent{"a"}); err != nil {
		t.Fatalf("PublishAsync: %v", err)
	}
	cancel()
	close(release)
	closeBus(t, bus)

	if ctxErr != nil || value != "req-1" {
		t.Errorf("ctx error = %v, value = %v", ctxErr, value)
	}
}

func TestCloseDrainsChainedEvents(t *testing.T) {
	t.Parallel()
	bus := newTestBus(t)

	release := make(chan struct{})
	var chained atomic.Bool
	bus.Subscribe("first", func(ctx context.Context, _ Event) error {
		<-release
		return bus.PublishAsync(ctx, testEvent{"second"})
	})
	bus.Subscribe("second", func(context.Context, Event) error {
		chained.Store(true)
		return nil
	})
	if err := bus.PublishAsync(context.Background(), testEvent{"first"}); err != nil {
		t.Fatalf("PublishAsync: %v", err)
	}

	closed := make(chan struct{})
	go func() {
		defer close(closed)
		if err := bus.Close(context.Background()); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()
	close(release)
	wait(t, closed)

	if !chained.Load() {
		t.Error("chained event was lost during Close")
	}
	if err := bus.Publish(context.Background(), testEvent{"second"}); !errors.Is(err, ErrClosed) {
		t.Errorf("Publish after Close = %v, want ErrClosed", err)
	}
	if err := bus.PublishAsync(context.Background(), testEvent{"second"}); !errors.Is(err, ErrClosed) {
		t.Errorf("PublishAsync after Close = %v, want ErrClosed", err)
	}
}

func TestCloseCancelsHandlersOnDeadline(t *testing.T) {
	t.Parallel()
	bus := newTestBus(t)

	started, cancelled := make(chan struct{}), make(chan struct{})
	bus.Subscribe("a", func(ctx context.Context, _ Event) error {
		close(started)
		<-ctx.Done()
		close(cancelled)
		return ctx.Err()
	})
	if err := bus.PublishAsync(context.Background(), testEvent{"a"}); err != nil {
		t.Fatalf("PublishAsync: %v", err)
	}
	wait(t, started)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := bus.Close(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Close = %v, want DeadlineExceeded", err)
	}
	wait(t, cancelled)
}
