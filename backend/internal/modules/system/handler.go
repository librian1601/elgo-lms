// Package system serves operational endpoints such as the health check.
package system

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
)

const checkTimeout = 2 * time.Second

// Database runs the health query. The sqlc-generated *db.Queries satisfies it.
type Database interface {
	HealthCheck(ctx context.Context) (int32, error)
}

// Redis reports whether Redis is reachable.
type Redis interface {
	HealthCheck(ctx context.Context) error
}

// Handler implements the system operations of the strict server interface.
type Handler struct {
	database Database
	redis    Redis
	logger   *slog.Logger
	timeout  time.Duration
	now      func() time.Time
}

var _ generated.StrictServerInterface = (*Handler)(nil)

// NewHandler creates a Handler.
func NewHandler(database Database, redis Redis, logger *slog.Logger) *Handler {
	return &Handler{database: database, redis: redis, logger: logger, timeout: checkTimeout, now: time.Now}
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
