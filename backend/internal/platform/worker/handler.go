package worker

import (
	"context"
	"encoding/json"
	"math"
	"strings"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

const (
	defaultJobsPageSize = 20
	maxJobsPageSize     = 100
)

// Authorizer is satisfied by *rbac.Checker.
type Authorizer interface {
	Can(ctx context.Context, userID uuid.UUID, capability string, contextType rbac.ContextType, contextID *uuid.UUID) (bool, error)
}

// Handler serves background job polling and admin queue listing endpoints.
type Handler struct {
	engine     *Engine
	authorizer Authorizer
}

// NewHandler creates a Handler.
func NewHandler(engine *Engine, authorizer Authorizer) *Handler {
	return &Handler{engine: engine, authorizer: authorizer}
}

func callerID(ctx context.Context) (uuid.UUID, error) {
	id, ok := authctx.UserID(ctx)
	if !ok {
		return uuid.Nil, apperr.ErrUnauthorized
	}
	return id, nil
}

// GetBackgroundJob implements generated.StrictServerInterface.
// Accessible only to the job's creator or a system_admin holding system:manage.
func (h *Handler) GetBackgroundJob(ctx context.Context, request generated.GetBackgroundJobRequestObject) (generated.GetBackgroundJobResponseObject, error) {
	actorID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	job, err := h.engine.GetJob(ctx, request.JobId)
	if err != nil {
		return nil, err
	}
	isOwner := job.CreatedBy != nil && *job.CreatedBy == actorID
	if !isOwner {
		allowed, canErr := h.authorizer.Can(ctx, actorID, CapSystemManage, rbac.ContextSystem, nil)
		if canErr != nil {
			return nil, canErr
		}
		if !allowed {
			return nil, apperr.ErrForbidden
		}
	}
	return generated.GetBackgroundJob200JSONResponse(jobResponse(job)), nil
}

// ListBackgroundJobs implements generated.StrictServerInterface.
func (h *Handler) ListBackgroundJobs(ctx context.Context, request generated.ListBackgroundJobsRequestObject) (generated.ListBackgroundJobsResponseObject, error) {
	actorID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	allowed, err := h.authorizer.Can(ctx, actorID, CapSystemManage, rbac.ContextSystem, nil)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, apperr.ErrForbidden
	}

	limit := defaultJobsPageSize
	if request.Params.Limit != nil {
		limit = *request.Params.Limit
	}
	offset := 0
	if request.Params.Offset != nil {
		offset = *request.Params.Offset
	}
	if limit < 1 || limit > maxJobsPageSize {
		return nil, apperr.Invalid("limit", "must be between 1 and 100")
	}
	if offset < 0 || offset > math.MaxInt32 {
		return nil, apperr.Invalid("offset", "is out of range")
	}

	status := ""
	if request.Params.Status != nil {
		status = string(*request.Params.Status)
		switch status {
		case StatusQueued, StatusRunning, StatusCompleted, StatusFailed:
		default:
			return nil, apperr.Invalid("status", "must be queued, running, completed or failed")
		}
	}
	jobType := ""
	if request.Params.JobType != nil {
		jobType = strings.TrimSpace(*request.Params.JobType)
	}

	listed, err := h.engine.ListJobs(ctx, status, jobType, int32(limit), int32(offset)) // #nosec G115 -- range checked above
	if err != nil {
		return nil, err
	}
	items := make([]generated.BackgroundJob, len(listed.Items))
	for i, job := range listed.Items {
		items[i] = jobResponse(job)
	}
	return generated.ListBackgroundJobs200JSONResponse{
		Items:  items,
		Total:  listed.Total,
		Limit:  int(listed.Limit),
		Offset: int(listed.Offset),
		Counts: generated.BackgroundJobCounts{
			Queued:    listed.Counts.Queued,
			Running:   listed.Counts.Running,
			Completed: listed.Counts.Completed,
			Failed:    listed.Counts.Failed,
		},
	}, nil
}

// CodeStorageCleanupUnavailable is the conflict of starting a cleanup on a
// storage driver that cannot list its objects.
const CodeStorageCleanupUnavailable = "storage_cleanup_unavailable"

// StartStorageCleanup implements generated.StrictServerInterface. It queues an
// orphan storage cleanup, or returns the one still queued or running.
func (h *Handler) StartStorageCleanup(ctx context.Context, _ generated.StartStorageCleanupRequestObject) (generated.StartStorageCleanupResponseObject, error) {
	actorID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	allowed, err := h.authorizer.Can(ctx, actorID, CapSystemManage, rbac.ContextSystem, nil)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, apperr.ErrForbidden
	}
	if !h.engine.HasHandler(JobTypeStorageOrphanCleanup) {
		return nil, apperr.Conflict(CodeStorageCleanupUnavailable, "the storage driver cannot list its objects")
	}
	// One sweep at a time is enough: return the one that will run anyway.
	for _, status := range []string{StatusRunning, StatusQueued} {
		pending, listErr := h.engine.ListJobs(ctx, status, JobTypeStorageOrphanCleanup, 1, 0)
		if listErr != nil {
			return nil, listErr
		}
		if len(pending.Items) > 0 {
			return generated.StartStorageCleanup202JSONResponse(jobResponse(pending.Items[0])), nil
		}
	}
	job, err := h.engine.Enqueue(ctx, EnqueueOptions{
		JobType:     JobTypeStorageOrphanCleanup,
		CreatedBy:   &actorID,
		MaxAttempts: 1,
	})
	if err != nil {
		return nil, err
	}
	return generated.StartStorageCleanup202JSONResponse(jobResponse(job)), nil
}

func jobResponse(job Job) generated.BackgroundJob {
	out := generated.BackgroundJob{
		Id:           job.ID,
		JobType:      job.JobType,
		Status:       generated.BackgroundJobStatus(job.Status),
		ErrorMessage: job.ErrorMessage,
		Attempts:     int(job.Attempts),
		MaxAttempts:  int(job.MaxAttempts),
		CreatedBy:    job.CreatedBy,
		StartedAt:    job.StartedAt,
		FinishedAt:   job.FinishedAt,
		CreatedAt:    job.CreatedAt,
		UpdatedAt:    job.UpdatedAt,
	}
	if len(job.Result) > 0 {
		var decoded map[string]any
		if err := json.Unmarshal(job.Result, &decoded); err == nil {
			out.Result = &decoded
		}
	}
	return out
}
