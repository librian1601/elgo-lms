package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// Store persists background_jobs rows.
type Store interface {
	CreateJob(ctx context.Context, job Job) (Job, error)
	GetJob(ctx context.Context, id uuid.UUID) (Job, error)
	MarkRunning(ctx context.Context, id uuid.UUID) (Job, error)
	MarkCompleted(ctx context.Context, id uuid.UUID, attempt int32, result json.RawMessage) (Job, error)
	MarkRetry(ctx context.Context, id uuid.UUID, attempt int32, errMsg string) (Job, error)
	MarkFailed(ctx context.Context, id uuid.UUID, attempt int32, errMsg string) (Job, error)
	ListJobs(ctx context.Context, status, jobType string, limit, offset int32) (JobList, error)
}

// Repository implements Store on PostgreSQL via sqlc.
type Repository struct {
	q *sqlcdb.Queries
}

var _ Store = (*Repository)(nil)

// NewRepository creates a Repository on pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{q: sqlcdb.New(pool)}
}

type jobRow = struct {
	ID           uuid.UUID  `json:"id"`
	JobType      string     `json:"job_type"`
	Status       string     `json:"status"`
	Payload      []byte     `json:"payload"`
	Result       []byte     `json:"result"`
	ErrorMessage *string    `json:"error_message"`
	Attempts     int32      `json:"attempts"`
	MaxAttempts  int32      `json:"max_attempts"`
	CreatedBy    *uuid.UUID `json:"created_by"`
	StartedAt    *time.Time `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
	Metadata     []byte     `json:"metadata"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

func jobFrom[T ~jobRow](raw T) Job {
	r := jobRow(raw)
	return Job{
		ID:           r.ID,
		JobType:      r.JobType,
		Status:       r.Status,
		Payload:      r.Payload,
		Result:       r.Result,
		ErrorMessage: r.ErrorMessage,
		Attempts:     r.Attempts,
		MaxAttempts:  r.MaxAttempts,
		CreatedBy:    r.CreatedBy,
		StartedAt:    r.StartedAt,
		FinishedAt:   r.FinishedAt,
		Metadata:     r.Metadata,
		CreatedAt:    r.CreatedAt,
		UpdatedAt:    r.UpdatedAt,
	}
}

func translateErr(op string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("worker.%s: %w", op, apperr.ErrNotFound)
	}
	return fmt.Errorf("worker.%s: %w", op, err)
}

func (r *Repository) CreateJob(ctx context.Context, job Job) (Job, error) {
	payload := job.Payload
	if len(payload) == 0 {
		payload = []byte("{}")
	}
	meta := job.Metadata
	if len(meta) == 0 {
		meta = []byte("{}")
	}
	row, err := r.q.CreateBackgroundJob(ctx, sqlcdb.CreateBackgroundJobParams{
		ID:          job.ID,
		JobType:     job.JobType,
		Payload:     payload,
		MaxAttempts: job.MaxAttempts,
		CreatedBy:   job.CreatedBy,
		Metadata:    meta,
	})
	if err != nil {
		return Job{}, translateErr("CreateJob", err)
	}
	return jobFrom(row), nil
}

func (r *Repository) GetJob(ctx context.Context, id uuid.UUID) (Job, error) {
	row, err := r.q.GetBackgroundJob(ctx, id)
	if err != nil {
		return Job{}, translateErr("GetJob", err)
	}
	return jobFrom(row), nil
}

func (r *Repository) MarkRunning(ctx context.Context, id uuid.UUID) (Job, error) {
	row, err := r.q.MarkBackgroundJobRunning(ctx, id)
	if err != nil {
		return Job{}, translateErr("MarkRunning", err)
	}
	return jobFrom(row), nil
}

func (r *Repository) MarkCompleted(ctx context.Context, id uuid.UUID, attempt int32, result json.RawMessage) (Job, error) {
	var resBytes []byte
	if len(result) > 0 {
		resBytes = result
	}
	row, err := r.q.MarkBackgroundJobCompleted(ctx, sqlcdb.MarkBackgroundJobCompletedParams{
		ID:       id,
		Attempts: attempt,
		Result:   resBytes,
	})
	if err != nil {
		return Job{}, translateErr("MarkCompleted", err)
	}
	return jobFrom(row), nil
}

func (r *Repository) MarkRetry(ctx context.Context, id uuid.UUID, attempt int32, errMsg string) (Job, error) {
	row, err := r.q.MarkBackgroundJobRetry(ctx, sqlcdb.MarkBackgroundJobRetryParams{
		ID:           id,
		Attempts:     attempt,
		ErrorMessage: &errMsg,
	})
	if err != nil {
		return Job{}, translateErr("MarkRetry", err)
	}
	return jobFrom(row), nil
}

func (r *Repository) MarkFailed(ctx context.Context, id uuid.UUID, attempt int32, errMsg string) (Job, error) {
	row, err := r.q.MarkBackgroundJobFailed(ctx, sqlcdb.MarkBackgroundJobFailedParams{
		ID:           id,
		Attempts:     attempt,
		ErrorMessage: &errMsg,
	})
	if err != nil {
		return Job{}, translateErr("MarkFailed", err)
	}
	return jobFrom(row), nil
}

func (r *Repository) ListJobs(ctx context.Context, status, jobType string, limit, offset int32) (JobList, error) {
	rows, err := r.q.ListBackgroundJobs(ctx, sqlcdb.ListBackgroundJobsParams{
		Status:     status,
		JobType:    jobType,
		PageLimit:  limit,
		PageOffset: offset,
	})
	if err != nil {
		return JobList{}, translateErr("ListJobs", err)
	}
	total, err := r.q.CountBackgroundJobs(ctx, sqlcdb.CountBackgroundJobsParams{
		Status:  status,
		JobType: jobType,
	})
	if err != nil {
		return JobList{}, translateErr("ListJobs", err)
	}
	countRows, err := r.q.CountBackgroundJobsByStatus(ctx)
	if err != nil {
		return JobList{}, translateErr("ListJobs", err)
	}
	var counts StatusCounts
	for _, c := range countRows {
		switch c.Status {
		case StatusQueued:
			counts.Queued = c.Count
		case StatusRunning:
			counts.Running = c.Count
		case StatusCompleted:
			counts.Completed = c.Count
		case StatusFailed:
			counts.Failed = c.Count
		}
	}
	items := make([]Job, len(rows))
	for i, row := range rows {
		items[i] = jobFrom(row)
	}
	return JobList{
		Items:  items,
		Total:  total,
		Limit:  limit,
		Offset: offset,
		Counts: counts,
	}, nil
}
