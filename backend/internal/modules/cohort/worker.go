package cohort

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/worker"
)

// DefaultAsyncSyncThreshold is the fan-out user count at or above which cohort
// sync operations are offloaded to the Redis background worker. Smaller syncs
// execute inline so tests and interactive single-member operations stay instant.
const DefaultAsyncSyncThreshold = 50

// SyncEnqueuer enqueues durable cohort.sync jobs (satisfied by *worker.Engine).
type SyncEnqueuer interface {
	EnqueueAfterCommit(ctx context.Context, opts worker.EnqueueOptions) (worker.Job, error)
}

type cohortSyncJobPayload struct {
	Action    string      `json:"action"` // enrol | unenrol
	CourseID  uuid.UUID   `json:"course_id"`
	SyncID    uuid.UUID   `json:"sync_id"`
	RoleSlug  string      `json:"role_slug,omitempty"`
	ActorID   uuid.UUID   `json:"actor_id"`
	UserIDs   []uuid.UUID `json:"user_ids,omitempty"`
	MemberIDs []uuid.UUID `json:"member_ids,omitempty"`
}

// SetAsyncSync enables offloading large cohort sync fan-outs to the Redis
// background worker once affected user count reaches threshold.
func (s *Service) SetAsyncSync(enqueuer SyncEnqueuer, threshold int) {
	s.syncEnqueuer = enqueuer
	if threshold <= 0 {
		threshold = DefaultAsyncSyncThreshold
	}
	s.asyncThreshold = threshold
}

func (s *Service) shouldAsyncSync(count int) bool {
	return s.syncEnqueuer != nil && s.asyncThreshold > 0 && count >= s.asyncThreshold
}

// HandleCohortSyncJob executes one idempotent cohort.sync job from the worker.
func (s *Service) HandleCohortSyncJob(ctx context.Context, job worker.Job) (json.RawMessage, error) {
	var p cohortSyncJobPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return nil, fmt.Errorf("cohort.HandleCohortSyncJob: decode payload: %w", err)
	}
	switch p.Action {
	case "enrol":
		if err := s.courses.SyncEnrolUsers(ctx, p.CourseID, p.SyncID, p.RoleSlug, p.ActorID, p.UserIDs); err != nil {
			return nil, fmt.Errorf("cohort.HandleCohortSyncJob: enrol course %s: %w", p.CourseID, err)
		}
	case "unenrol":
		lookupUsers := p.MemberIDs
		if len(lookupUsers) == 0 {
			lookupUsers = p.UserIDs
		}
		reassignments, err := s.alternativeReassignments(ctx, p.CourseID, p.SyncID, lookupUsers)
		if err != nil {
			return nil, fmt.Errorf("cohort.HandleCohortSyncJob: reassignments: %w", err)
		}
		if err = s.courses.SyncUnenrolUsers(ctx, p.CourseID, p.SyncID, p.ActorID, p.UserIDs, reassignments); err != nil {
			return nil, fmt.Errorf("cohort.HandleCohortSyncJob: unenrol course %s: %w", p.CourseID, err)
		}
	default:
		return nil, fmt.Errorf("cohort.HandleCohortSyncJob: unknown action %q", p.Action)
	}
	res, err := json.Marshal(map[string]any{
		"action":    p.Action,
		"course_id": p.CourseID,
		"sync_id":   p.SyncID,
		"count":     len(p.UserIDs) + len(p.MemberIDs),
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}
