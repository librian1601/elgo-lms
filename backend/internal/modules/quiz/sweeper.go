package quiz

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	// SweepInterval is how often expired attempts are looked for.
	SweepInterval = 5 * time.Second
	// sweepBatch bounds the attempts closed in one sweep, so that a backlog
	// cannot hold up shutdown.
	sweepBatch = 100
)

// CloseExpiredAttempts closes and grades open attempts whose deadline and grace
// have passed, whether or not their student is connected, and returns how many
// it closed. Every attempt is claimed with SKIP LOCKED in a transaction of its
// own, so that any number of instances can sweep at once.
func (s *Service) CloseExpiredAttempts(ctx context.Context) (int, error) {
	count := 0
	for count < sweepBatch {
		if err := ctx.Err(); err != nil {
			return count, err
		}
		now := s.clock()
		var ended *closed
		err := s.store.InTx(ctx, func(q Querier) error {
			ended = nil
			attempt, txErr := q.ClaimExpiredAttempt(ctx, now.Add(-Grace))
			if txErr != nil {
				return txErr
			}
			if attempt, txErr = s.finalize(ctx, q, attempt, ReasonTimeExpired, now); txErr != nil {
				return txErr
			}
			ended = &closed{Attempt: attempt, Reason: ReasonTimeExpired}
			return nil
		})
		if errors.Is(err, apperr.ErrNotFound) {
			return count, nil
		}
		if err != nil {
			return count, fmt.Errorf("quiz.CloseExpiredAttempts: %w", err)
		}
		s.announce(ctx, *ended, nil)
		count++
	}
	return count, nil
}

// Sweeper closes expired attempts periodically.
type Sweeper struct {
	service  *Service
	interval time.Duration
	logger   *slog.Logger
}

// NewSweeper creates a Sweeper; a zero interval means SweepInterval.
func NewSweeper(service *Service, interval time.Duration, logger *slog.Logger) *Sweeper {
	if interval <= 0 {
		interval = SweepInterval
	}
	return &Sweeper{service: service, interval: interval, logger: logger}
}

// Run sweeps until ctx is cancelled, then returns once the sweep in progress
// has stopped. Failures are logged and retried at the next tick.
func (w *Sweeper) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		closedCount, err := w.service.CloseExpiredAttempts(ctx)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			w.logger.ErrorContext(ctx, "close expired quiz attempts", slog.Any("error", err))
		case closedCount > 0:
			w.logger.InfoContext(ctx, "closed expired quiz attempts", slog.Int("count", closedCount))
		}
		// A full batch leaves more to do at once.
		if closedCount == sweepBatch {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
