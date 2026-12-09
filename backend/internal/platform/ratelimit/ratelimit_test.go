package ratelimit

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// fakeCounter counts in memory; its windows never end.
type fakeCounter struct {
	mu     sync.Mutex
	counts map[string]int64
	left   time.Duration
	err    error
	block  bool // waits for the context, like an unreachable Redis
}

func (f *fakeCounter) Hit(ctx context.Context, key string, _ time.Duration) (int64, time.Duration, error) {
	if f.block {
		<-ctx.Done()
		return 0, 0, ctx.Err()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return 0, 0, f.err
	}
	if f.counts == nil {
		f.counts = map[string]int64{}
	}
	f.counts[key]++
	return f.counts[key], f.left, nil
}

func newLimiter(counter Counter) (*Limiter, *bytes.Buffer) {
	var logs bytes.Buffer
	return New(counter, slog.New(slog.NewTextHandler(&logs, nil))), &logs
}

func TestAllowLimitsAttempts(t *testing.T) {
	t.Parallel()
	counter := &fakeCounter{left: 42 * time.Second}
	limiter, _ := newLimiter(counter)
	rule := PerMinute("login", 3)

	for i := range 3 {
		if err := limiter.Allow(t.Context(), rule, "a"); err != nil {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
	}
	err := limiter.Allow(t.Context(), rule, "a")
	var limited *apperr.RateLimitedError
	if !errors.As(err, &limited) || !errors.Is(err, apperr.ErrRateLimited) || limited.RetryAfter != 42*time.Second {
		t.Fatalf("attempt 4 = %v, want rate limited for 42s", err)
	}

	// Other keys and other rules count on their own.
	if err = limiter.Allow(t.Context(), rule, "b"); err != nil {
		t.Errorf("another key: %v", err)
	}
	if err = limiter.Allow(t.Context(), PerMinute("enrol", 3), "a"); err != nil {
		t.Errorf("another rule: %v", err)
	}
	if got := counter.counts[KeyPrefix+"login:a"]; got != 4 {
		t.Errorf("count of login:a = %d, want 4", got)
	}
}

func TestAllowWaitIsWithinTheWindow(t *testing.T) {
	t.Parallel()
	for _, left := range []time.Duration{0, -time.Second, 2 * time.Minute} {
		limiter, _ := newLimiter(&fakeCounter{left: left})
		rule := PerMinute("login", 1)
		if err := limiter.Allow(t.Context(), rule, "a"); err != nil {
			t.Fatalf("first attempt: %v", err)
		}
		var limited *apperr.RateLimitedError
		if err := limiter.Allow(t.Context(), rule, "a"); !errors.As(err, &limited) || limited.RetryAfter != time.Minute {
			t.Errorf("left %s: err = %v, want a wait of the window", left, err)
		}
	}
}

func TestAllowDisabledRule(t *testing.T) {
	t.Parallel()
	counter := &fakeCounter{err: errors.New("must not be called")}
	limiter, logs := newLimiter(counter)
	for _, rule := range []Rule{PerMinute("login", 0), {Name: "login", Limit: 5}} {
		if err := limiter.Allow(t.Context(), rule, "a"); err != nil {
			t.Errorf("rule %+v: %v", rule, err)
		}
	}
	if logs.Len() != 0 {
		t.Errorf("a disabled rule asked the counter: %s", logs)
	}
}

func TestAllowFailsOpen(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		counter *fakeCounter
	}{
		{"error", &fakeCounter{err: errors.New("dial tcp 127.0.0.1:6379: connection refused")}},
		{"timeout", &fakeCounter{block: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			limiter, logs := newLimiter(tt.counter)
			rule := PerMinute("login", 1)
			started := time.Now()
			for range 3 {
				if err := limiter.Allow(t.Context(), rule, "a"); err != nil {
					t.Fatalf("Allow = %v, want the attempt allowed", err)
				}
			}
			if elapsed := time.Since(started); elapsed > 3*counterTimeout+time.Second {
				t.Errorf("three attempts took %s", elapsed)
			}
			if !strings.Contains(logs.String(), "level=WARN") || !strings.Contains(logs.String(), "rule=login") {
				t.Errorf("no warning logged: %s", logs)
			}
		})
	}
}

func TestAllowCountsAfterTheCallerLeft(t *testing.T) {
	t.Parallel()
	counter := &fakeCounter{}
	limiter, _ := newLimiter(counter)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := limiter.Allow(ctx, PerMinute("login", 5), "a"); err != nil {
		t.Fatalf("Allow: %v", err)
	}
	if counter.counts[KeyPrefix+"login:a"] != 1 {
		t.Error("the attempt of a caller who hung up was not counted")
	}
}
