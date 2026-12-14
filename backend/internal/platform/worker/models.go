// Package worker runs durable asynchronous background jobs backed by
// PostgreSQL (`background_jobs`) and Redis Streams (`XADD`/`XREADGROUP`/`XACK`
// with `XAUTOCLAIM` crash redelivery, dead-letter stream, exponential retry
// backoff, graceful drain, and Redis distributed locking for periodic tasks).
package worker

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Job lifecycle statuses persisted in background_jobs.
const (
	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusCompleted = "completed"
	StatusFailed    = "failed"
)

// Built-in job type identifiers.
const (
	JobTypeIAMUserImport        = "iam.user_import"
	JobTypeCohortSync           = "cohort.sync"
	JobTypeStorageOrphanCleanup = "storage.orphan_cleanup"
)

// CapSystemManage is checked for admin job inspection and viewing jobs owned by
// other users.
const CapSystemManage = "system:manage"

// DefaultMaxAttempts is used when EnqueueOptions.MaxAttempts is unset.
const DefaultMaxAttempts = 3

// Job is one durable background task row.
type Job struct {
	ID           uuid.UUID
	JobType      string
	Status       string
	Payload      json.RawMessage
	Result       json.RawMessage
	ErrorMessage *string
	Attempts     int32
	MaxAttempts  int32
	CreatedBy    *uuid.UUID
	StartedAt    *time.Time
	FinishedAt   *time.Time
	Metadata     json.RawMessage
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// StatusCounts summarizes jobs across all lifecycle states.
type StatusCounts struct {
	Queued    int64
	Running   int64
	Completed int64
	Failed    int64
}

// JobList is a paginated slice of jobs with aggregate counts.
type JobList struct {
	Items  []Job
	Total  int64
	Limit  int32
	Offset int32
	Counts StatusCounts
}

// EnqueueOptions specifies a job to enqueue on the worker.
type EnqueueOptions struct {
	JobType     string
	Payload     any
	MaxAttempts int32
	CreatedBy   *uuid.UUID
	Metadata    any
}

// HandlerFunc executes one job delivery and returns an optional JSON result.
// Returning a non-nil error triggers retry with backoff until MaxAttempts.
type HandlerFunc func(ctx context.Context, job Job) (json.RawMessage, error)

// KeyReporter reports storage object keys currently referenced by one module's
// database tables (so orphan cleanup never joins across module tables).
type KeyReporter interface {
	ReferencedStorageKeys(ctx context.Context) ([]string, error)
}

// KeyReporterFunc adapts a function to KeyReporter.
type KeyReporterFunc func(ctx context.Context) ([]string, error)

// ReferencedStorageKeys implements KeyReporter.
func (fn KeyReporterFunc) ReferencedStorageKeys(ctx context.Context) ([]string, error) {
	return fn(ctx)
}
