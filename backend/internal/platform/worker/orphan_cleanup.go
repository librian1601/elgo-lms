package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// OrphanCleanupResult summarizes one orphan storage sweep.
type OrphanCleanupResult struct {
	ScannedCount       int `json:"scanned_count"`
	ReferencedCount    int `json:"referenced_count"`
	SkippedRecentCount int `json:"skipped_recent_count"`
	DeletedCount       int `json:"deleted_count"`
	FailedDeleteCount  int `json:"failed_delete_count"`
	// DeletedBytes adds up the sizes the storage reported of what was deleted.
	DeletedBytes int64 `json:"deleted_bytes"`
}

// MinManualCleanupGrace is the shortest grace period of a cleanup started by
// hand (POST /api/v1/admin/storage/cleanup), whatever ORPHAN_CLEANUP_GRACE
// says: an upload stored a moment ago may not have its row committed yet.
const MinManualCleanupGrace = 15 * time.Minute

// OrphanCleaner scans a storage backend for unreferenced objects older than
// GracePeriod and removes them safely. If ANY module KeyReporter fails, the
// sweep aborts before deleting a single object so transient DB failures can
// never cause false-positive data loss.
type OrphanCleaner struct {
	lister      storage.Lister
	store       storage.Store
	reporters   []KeyReporter
	gracePeriod time.Duration
	now         func() time.Time
	logger      *slog.Logger
}

// NewOrphanCleaner builds an OrphanCleaner.
func NewOrphanCleaner(
	lister storage.Lister,
	store storage.Store,
	reporters []KeyReporter,
	gracePeriod time.Duration,
	logger *slog.Logger,
) *OrphanCleaner {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &OrphanCleaner{
		lister:      lister,
		store:       store,
		reporters:   reporters,
		gracePeriod: gracePeriod,
		now:         time.Now,
		logger:      logger,
	}
}

// SetClock overrides the clock for deterministic grace-period tests.
func (c *OrphanCleaner) SetClock(now func() time.Time) {
	if now != nil {
		c.now = now
	}
}

// Run executes one orphan cleanup pass and returns its summary.
func (c *OrphanCleaner) Run(ctx context.Context) (OrphanCleanupResult, error) {
	if c.lister == nil || c.store == nil {
		return OrphanCleanupResult{}, fmt.Errorf("worker.OrphanCleaner: storage lister/store is not configured")
	}

	referenced := make(map[string]struct{})
	for i, reporter := range c.reporters {
		keys, err := reporter.ReferencedStorageKeys(ctx)
		if err != nil {
			// Abort immediately: deleting without a complete reference set is unsafe.
			return OrphanCleanupResult{}, fmt.Errorf("worker.OrphanCleaner: reporter %d failed: %w", i, err)
		}
		for _, k := range keys {
			if k != "" {
				referenced[k] = struct{}{}
			}
		}
	}

	objects, err := c.lister.ListObjects(ctx)
	if err != nil {
		return OrphanCleanupResult{}, fmt.Errorf("worker.OrphanCleaner: list objects: %w", err)
	}

	cutoff := c.now().UTC().Add(-c.gracePeriod)
	res := OrphanCleanupResult{
		ScannedCount:    len(objects),
		ReferencedCount: len(referenced),
	}

	for _, obj := range objects {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		if _, live := referenced[obj.Key]; live {
			continue
		}
		if !obj.ModifiedAt.IsZero() && obj.ModifiedAt.After(cutoff) {
			res.SkippedRecentCount++
			continue
		}
		if delErr := c.store.Delete(ctx, obj.Key); delErr != nil {
			res.FailedDeleteCount++
			c.logger.WarnContext(ctx, "orphan cleanup failed to delete object",
				slog.String("key", obj.Key), slog.Any("error", delErr))
			continue
		}
		res.DeletedCount++
		res.DeletedBytes += max(obj.Size, 0)
	}

	c.logger.InfoContext(ctx, "orphan storage cleanup finished",
		slog.Int("scanned", res.ScannedCount),
		slog.Int("referenced", res.ReferencedCount),
		slog.Int("skipped_recent", res.SkippedRecentCount),
		slog.Int("deleted", res.DeletedCount),
		slog.Int64("deleted_bytes", res.DeletedBytes),
		slog.Int("failed", res.FailedDeleteCount))
	return res, nil
}

// Handler adapts Run to a worker.HandlerFunc for durable job execution.
func (c *OrphanCleaner) Handler() HandlerFunc {
	return func(ctx context.Context, _ Job) (json.RawMessage, error) {
		res, err := c.Run(ctx)
		if err != nil {
			return nil, err
		}
		raw, err := json.Marshal(res)
		if err != nil {
			return nil, fmt.Errorf("worker.OrphanCleaner: marshal result: %w", err)
		}
		return raw, nil
	}
}
