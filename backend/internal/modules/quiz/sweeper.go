package quiz

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	// SweepInterval is how often expired attempts are looked for.
	SweepInterval = 5 * time.Second
	// FailureCooldown is how long the sweeper leaves an attempt alone after
	// failing to close it, before it tries again.
	FailureCooldown = time.Minute
	// sweepBatch bounds the attempts tried in one sweep, so that a backlog
	// cannot hold up shutdown.
	sweepBatch = 100
)

// SweepFailure is an expired attempt that could not be closed.
type SweepFailure struct {
	AttemptID uuid.UUID
	Err       error
}

// SweepResult is the outcome of one CloseExpiredAttempts.
type SweepResult struct {
	Closed int
	Failed []SweepFailure
}

// tried counts the attempts the sweep claimed.
func (r SweepResult) tried() int {
	return r.Closed + len(r.Failed)
}

// CloseExpiredAttempts closes and grades open attempts whose deadline and grace
// have passed, whether or not their student is connected. Every attempt is
// claimed with SKIP LOCKED in a transaction of its own, so that any number of
// instances can sweep at once.
//
// The attempts in skip are not claimed. An attempt that cannot be closed, for
// broken data or a failing query, is reported in Failed and skipped for the
// rest of the call, so that it cannot hold up the attempts behind it, which the
// claim would otherwise return it before again and again. An error means that
// no attempt could be claimed at all.
func (s *Service) CloseExpiredAttempts(ctx context.Context, skip []uuid.UUID) (SweepResult, error) {
	exclude := slices.Clip(skip)
	var result SweepResult
	for result.tried() < sweepBatch {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		now := s.clock()
		var claimed uuid.UUID
		var ended closed
		err := s.store.InTx(ctx, func(q Querier) error {
			claimed = uuid.Nil
			attempt, txErr := q.ClaimExpiredAttempt(ctx, now.Add(-Grace), exclude)
			if txErr != nil {
				return txErr
			}
			claimed = attempt.ID
			if attempt, txErr = s.finalize(ctx, q, attempt, ReasonTimeExpired, now); txErr != nil {
				return txErr
			}
			ended = closed{Attempt: attempt, Reason: ReasonTimeExpired}
			return nil
		})
		switch {
		case err == nil:
			s.announce(ctx, ended, nil)
			result.Closed++
		case claimed == uuid.Nil && errors.Is(err, apperr.ErrNotFound):
			return result, nil
		case claimed == uuid.Nil || ctx.Err() != nil:
			// Nothing to blame the attempt for: the claim itself failed, or
			// the sweep was stopped.
			return result, fmt.Errorf("quiz.CloseExpiredAttempts: %w", err)
		default:
			result.Failed = append(result.Failed, SweepFailure{AttemptID: claimed, Err: err})
			// Appending to the clipped skip never writes into the caller's array.
			exclude = append(exclude, claimed)
		}
	}
	return result, nil
}

// Sweeper closes expired attempts periodically.
type Sweeper struct {
	service  *Service
	interval time.Duration
	cooldown time.Duration
	logger   *slog.Logger
	now      func() time.Time
	// skipped holds the attempts that failed to close until they may be tried
	// again. Only the goroutine of Run uses it.
	skipped map[uuid.UUID]time.Time
}

// NewSweeper creates a Sweeper; a zero interval means SweepInterval.
func NewSweeper(service *Service, interval time.Duration, logger *slog.Logger) *Sweeper {
	if interval <= 0 {
		interval = SweepInterval
	}
	return &Sweeper{
		service: service, interval: interval, cooldown: FailureCooldown, logger: logger,
		now: time.Now, skipped: map[uuid.UUID]time.Time{},
	}
}

// Run sweeps until ctx is cancelled, then returns once the sweep in progress
// has stopped. Failures are logged and retried at the next tick; an attempt
// that failed is retried once FailureCooldown has passed.
func (w *Sweeper) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		full := w.sweep(ctx)
		if ctx.Err() != nil {
			return
		}
		// A full batch leaves more to do at once.
		if full {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// sweep runs one CloseExpiredAttempts, leaving out the attempts still cooling
// down, and reports whether it tried a full batch.
func (w *Sweeper) sweep(ctx context.Context) bool {
	now := w.now()
	skip := make([]uuid.UUID, 0, len(w.skipped))
	for id, retryAt := range w.skipped {
		if now.Before(retryAt) {
			skip = append(skip, id)
		} else {
			delete(w.skipped, id)
		}
	}

	result, err := w.service.CloseExpiredAttempts(ctx, skip)
	for _, failure := range result.Failed {
		retryAt := now.Add(w.cooldown)
		w.skipped[failure.AttemptID] = retryAt
		w.logger.ErrorContext(ctx, "close expired quiz attempt; skipping it until the cooldown ends",
			slog.String("attempt_id", failure.AttemptID.String()),
			slog.Time("retry_at", retryAt), slog.Any("error", failure.Err))
	}
	switch {
	case ctx.Err() != nil:
	case err != nil:
		w.logger.ErrorContext(ctx, "close expired quiz attempts", slog.Any("error", err))
	case result.Closed > 0:
		w.logger.InfoContext(ctx, "closed expired quiz attempts", slog.Int("count", result.Closed))
	}
	return result.tried() == sweepBatch
}
