package quiz

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
)

// sweepStore implements what sweeping uses of a Store. Any other method panics
// on the nil embedded Querier. Attempts are closed one at a time, like the
// transactions of CloseExpiredAttempts.
type sweepStore struct {
	Querier

	open     map[uuid.UUID]Attempt
	broken   map[uuid.UUID]bool // attempts whose responses cannot be written
	claimErr error              // the claim itself fails
	claims   map[uuid.UUID]int  // how often each attempt was claimed
	closed   []uuid.UUID
	excluded [][]uuid.UUID // the exclude argument of every claim
}

func newSweepStore(attempts ...Attempt) *sweepStore {
	store := &sweepStore{open: map[uuid.UUID]Attempt{}, broken: map[uuid.UUID]bool{}, claims: map[uuid.UUID]int{}}
	for _, attempt := range attempts {
		store.open[attempt.ID] = attempt
	}
	return store
}

func (s *sweepStore) InTx(_ context.Context, fn func(Querier) error) error {
	return fn(s)
}

func (s *sweepStore) ClaimExpiredAttempt(_ context.Context, cutoff time.Time, exclude []uuid.UUID) (Attempt, error) {
	s.excluded = append(s.excluded, slices.Clone(exclude))
	if s.claimErr != nil {
		return Attempt{}, s.claimErr
	}
	var oldest *Attempt
	for _, attempt := range s.open {
		if !attempt.DeadlineAt.Before(cutoff) || slices.Contains(exclude, attempt.ID) {
			continue
		}
		if oldest == nil || attempt.DeadlineAt.Before(*oldest.DeadlineAt) {
			oldest = &attempt
		}
	}
	if oldest == nil {
		return Attempt{}, fmt.Errorf("claim: %w", apperr.ErrNotFound)
	}
	s.claims[oldest.ID]++
	return *oldest, nil
}

func (s *sweepStore) AddBlankResponses(_ context.Context, attemptID uuid.UUID, _ []uuid.UUID) error {
	if s.broken[attemptID] {
		return errors.New("insert responses: violates check constraint")
	}
	return nil
}

func (s *sweepStore) ListResponses(context.Context, uuid.UUID) ([]Response, error) {
	return nil, nil
}

func (s *sweepStore) QuestionsByID(context.Context, []uuid.UUID) (map[uuid.UUID]Question, error) {
	return map[uuid.UUID]Question{}, nil
}

func (s *sweepStore) AutoGrade(context.Context, uuid.UUID, time.Time, []AutoGrade) error {
	return nil
}

func (s *sweepStore) CloseAttempt(_ context.Context, attempt Attempt) (Attempt, error) {
	delete(s.open, attempt.ID)
	s.closed = append(s.closed, attempt.ID)
	return attempt, nil
}

// goneQuizzes answers that the quiz was deleted, so graded attempts publish no
// event.
type goneQuizzes struct{ Activities }

func (goneQuizzes) Find(context.Context, uuid.UUID) (Activity, error) {
	return Activity{}, apperr.ErrNotFound
}

type quietSignals struct{}

func (quietSignals) ForceSubmit(context.Context, string, uuid.UUID, string) error         { return nil }
func (quietSignals) TerminateAttempt(context.Context, uuid.UUID, uuid.UUID, string) error { return nil }
func (quietSignals) TimerSync(context.Context, string, time.Time) error                   { return nil }
func (quietSignals) Publish(context.Context, string, realtime.Message) error              { return nil }

func expiredAttempt(deadline time.Time) Attempt {
	return Attempt{
		ID: uuid.New(), QuizID: uuid.New(), UserID: uuid.New(), Status: StatusInProgress,
		StartedAt: deadline.Add(-time.Hour), DeadlineAt: &deadline, MaxScore: 100,
	}
}

func newSweepFixture(store *sweepStore) (*Sweeper, *bytes.Buffer, *time.Time) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelError}))
	service := NewService(Dependencies{Store: store, Activities: goneQuizzes{}, Signals: quietSignals{}, Logger: logger})
	sweeper := NewSweeper(service, time.Second, logger)
	clock := time.Now()
	sweeper.now = func() time.Time { return clock }
	return sweeper, &logs, &clock
}

// An attempt that cannot be closed is the oldest, so the claim returned it
// first in every sweep, and the attempts behind it were never closed.
func TestSweeperSkipsPoisonPill(t *testing.T) {
	t.Parallel()
	past := time.Now().Add(-time.Hour)
	poison := expiredAttempt(past)
	second, third := expiredAttempt(past.Add(time.Minute)), expiredAttempt(past.Add(2*time.Minute))
	store := newSweepStore(poison, second, third)
	store.broken[poison.ID] = true
	sweeper, logs, clock := newSweepFixture(store)

	if full := sweeper.sweep(t.Context()); full {
		t.Error("sweep reports a full batch")
	}
	if !slices.Equal(store.closed, []uuid.UUID{second.ID, third.ID}) {
		t.Fatalf("closed = %v, want the attempts behind the broken one", store.closed)
	}
	if store.claims[poison.ID] != 1 {
		t.Errorf("broken attempt claimed %d times in one sweep, want 1", store.claims[poison.ID])
	}
	if _, open := store.open[poison.ID]; !open {
		t.Error("the broken attempt was closed")
	}
	if !strings.Contains(logs.String(), `"level":"ERROR"`) || !strings.Contains(logs.String(), poison.ID.String()) {
		t.Errorf("no error naming the attempt was logged: %s", logs)
	}

	// While it cools down, the claim leaves it out.
	*clock = clock.Add(FailureCooldown / 2)
	sweeper.sweep(t.Context())
	if store.claims[poison.ID] != 1 {
		t.Errorf("broken attempt claimed %d times during its cooldown, want 1", store.claims[poison.ID])
	}
	if last := store.excluded[len(store.excluded)-1]; !slices.Equal(last, []uuid.UUID{poison.ID}) {
		t.Errorf("exclude = %v, want the broken attempt", last)
	}

	// Afterwards it is tried again, and closed once it can be.
	store.broken[poison.ID] = false
	*clock = clock.Add(FailureCooldown)
	sweeper.sweep(t.Context())
	if store.claims[poison.ID] != 2 || !slices.Contains(store.closed, poison.ID) {
		t.Errorf("after the cooldown: claims = %d, closed = %v", store.claims[poison.ID], store.closed)
	}
	if len(sweeper.skipped) != 0 {
		t.Errorf("skipped = %v, want none", sweeper.skipped)
	}
}

func TestCloseExpiredAttemptsBoundsFailures(t *testing.T) {
	t.Parallel()
	past := time.Now().Add(-time.Hour)
	store := newSweepStore()
	for i := range sweepBatch + 20 {
		attempt := expiredAttempt(past.Add(time.Duration(i) * time.Second))
		store.open[attempt.ID] = attempt
		store.broken[attempt.ID] = true
	}
	sweeper, _, _ := newSweepFixture(store)
	skip := make([]uuid.UUID, 0, 8)

	result, err := sweeper.service.CloseExpiredAttempts(t.Context(), skip)
	if err != nil {
		t.Fatalf("CloseExpiredAttempts: %v", err)
	}
	if result.Closed != 0 || len(result.Failed) != sweepBatch {
		t.Errorf("result = %d closed, %d failed, want 0 and %d", result.Closed, len(result.Failed), sweepBatch)
	}
	if skip = skip[:cap(skip)]; slices.ContainsFunc(skip, func(id uuid.UUID) bool { return id != uuid.Nil }) {
		t.Errorf("the caller's skip was written to: %v", skip)
	}
	// A sweep of nothing but failures still reports a full batch, so that Run
	// moves on to the attempts behind them at once.
	if full := sweeper.sweep(t.Context()); !full {
		t.Error("sweep of a full batch of failures is not reported as full")
	}
}

func TestCloseExpiredAttemptsClaimFailure(t *testing.T) {
	t.Parallel()
	store := newSweepStore(expiredAttempt(time.Now().Add(-time.Hour)))
	store.claimErr = errors.New("connection refused")
	sweeper, _, _ := newSweepFixture(store)

	result, err := sweeper.service.CloseExpiredAttempts(t.Context(), nil)
	if err == nil || result.Closed != 0 || len(result.Failed) != 0 {
		t.Errorf("CloseExpiredAttempts = %+v, %v; want an error and no attempt to blame", result, err)
	}
	sweeper.sweep(t.Context())
	if len(sweeper.skipped) != 0 {
		t.Errorf("skipped = %v after a failed claim, want none", sweeper.skipped)
	}
}
