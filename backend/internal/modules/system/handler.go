// Package system serves operational endpoints such as health checks,
// Kubernetes liveness/readiness probes, Prometheus metrics, and read-only
// multi-node cluster status.
package system

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

const (
	checkTimeout = 2 * time.Second
	// CapSystemManage gates admin cluster visibility.
	CapSystemManage = "system:manage"
)

// Database runs the health query. The sqlc-generated *db.Queries satisfies it.
type Database interface {
	HealthCheck(ctx context.Context) (int32, error)
}

// Redis reports whether Redis is reachable.
type Redis interface {
	HealthCheck(ctx context.Context) error
}

// Authorizer is satisfied by *rbac.Checker.
type Authorizer interface {
	Can(ctx context.Context, userID uuid.UUID, capability string, contextType rbac.ContextType, contextID *uuid.UUID) (bool, error)
}

// ClusterInspector produces the live cluster topology and HA readiness report.
type ClusterInspector interface {
	Status(ctx context.Context) (generated.ClusterStatusResponse, error)
}

// Handler implements the system operations of the strict server interface, which
// internal/api composes.
type Handler struct {
	database   Database
	redis      Redis
	authorizer Authorizer
	cluster    ClusterInspector
	logger     *slog.Logger
	timeout    time.Duration
	now        func() time.Time
}

// NewHandler creates a Handler.
func NewHandler(database Database, redis Redis, logger *slog.Logger) *Handler {
	return &Handler{database: database, redis: redis, logger: logger, timeout: checkTimeout, now: time.Now}
}

// WithCluster attaches RBAC authorization and the cluster status inspector
// required by GET /api/v1/admin/cluster.
func (h *Handler) WithCluster(authorizer Authorizer, cluster ClusterInspector) *Handler {
	h.authorizer = authorizer
	h.cluster = cluster
	return h
}

// GetHealth checks both dependencies concurrently and answers 503 if either fails.
func (h *Handler) GetHealth(ctx context.Context, _ generated.GetHealthRequestObject) (generated.GetHealthResponseObject, error) {
	checkCtx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()

	var databaseStatus, redisStatus generated.DependencyStatus
	var wg sync.WaitGroup
	wg.Go(func() {
		_, err := h.database.HealthCheck(checkCtx)
		databaseStatus = h.status(ctx, "database", err)
	})
	wg.Go(func() {
		redisStatus = h.status(ctx, "redis", h.redis.HealthCheck(checkCtx))
	})
	wg.Wait()

	response := generated.HealthResponse{
		Status:    generated.Ok,
		Database:  databaseStatus,
		Redis:     redisStatus,
		Timestamp: h.now().UTC(),
	}
	if databaseStatus != generated.Up || redisStatus != generated.Up {
		response.Status = generated.Degraded
		return generated.GetHealth503JSONResponse(response), nil
	}
	return generated.GetHealth200JSONResponse(response), nil
}

// GetClusterStatus returns read-only multi-node cluster topology and HA
// readiness checks for administrators holding system:manage.
func (h *Handler) GetClusterStatus(ctx context.Context, _ generated.GetClusterStatusRequestObject) (generated.GetClusterStatusResponseObject, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.ErrUnauthorized
	}
	if h.authorizer == nil || h.cluster == nil {
		return nil, fmt.Errorf("system.GetClusterStatus: cluster inspector unavailable: %w", apperr.ErrForbidden)
	}
	allowed, err := h.authorizer.Can(ctx, userID, CapSystemManage, rbac.ContextSystem, nil)
	if err != nil {
		return nil, fmt.Errorf("system.GetClusterStatus: authorize: %w", err)
	}
	if !allowed {
		return nil, apperr.ErrForbidden
	}
	status, err := h.cluster.Status(ctx)
	if err != nil {
		return nil, fmt.Errorf("system.GetClusterStatus: %w", err)
	}
	return generated.GetClusterStatus200JSONResponse(status), nil
}

// status logs the cause of a failure; the client only learns up or down.
func (h *Handler) status(ctx context.Context, dependency string, err error) generated.DependencyStatus {
	if err == nil {
		return generated.Up
	}
	h.logger.WarnContext(ctx, "health check failed",
		slog.String("request_id", middleware.GetReqID(ctx)),
		slog.String("dependency", dependency),
		slog.Any("error", err),
	)
	return generated.Down
}
