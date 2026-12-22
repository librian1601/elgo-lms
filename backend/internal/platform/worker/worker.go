package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
)

const (
	defaultStreamKey     = "elgo:jobs:stream"
	defaultDLQStreamKey  = "elgo:jobs:dlq"
	defaultGroupName     = "elgo:workers"
	defaultConcurrency   = 4
	defaultBaseBackoff   = 500 * time.Millisecond
	defaultMaxBackoff    = 30 * time.Second
	defaultReadBlock     = 250 * time.Millisecond
	defaultClaimIdle     = 60 * time.Second
	defaultClaimInterval = 15 * time.Second
)

// Options configure an Engine.
type Options struct {
	StreamKey     string
	DLQStreamKey  string
	GroupName     string
	ConsumerName  string
	Concurrency   int
	BaseBackoff   time.Duration
	MaxBackoff    time.Duration
	ReadBlock     time.Duration
	ClaimIdle     time.Duration
	ClaimInterval time.Duration
	Enabled       bool
}

type periodicTask struct {
	name     string
	lockKey  string
	interval time.Duration
	lockTTL  time.Duration
	fn       func(ctx context.Context) error
}

// Engine consumes jobs from Redis Streams, executes registered handlers with
// bounded concurrency, retries failures with exponential backoff, routes
// exhausted jobs to a dead-letter stream, and drains cleanly on Stop.
type Engine struct {
	store  Store
	redis  *redis.Client
	logger *slog.Logger
	opts   Options

	mu       sync.RWMutex
	handlers map[string]HandlerFunc
	periodic []periodicTask

	sem chan struct{}

	startOnce sync.Once
	stopOnce  sync.Once
	running   atomic.Bool
	cancel    context.CancelFunc
	loopWG    sync.WaitGroup
	jobWG     sync.WaitGroup
}

// New creates a new background worker Engine.
func New(store Store, redisClient *redis.Client, logger *slog.Logger, opts Options) *Engine {
	if opts.StreamKey == "" {
		opts.StreamKey = defaultStreamKey
	}
	if opts.DLQStreamKey == "" {
		opts.DLQStreamKey = defaultDLQStreamKey
	}
	if opts.GroupName == "" {
		opts.GroupName = defaultGroupName
	}
	if opts.ConsumerName == "" {
		host, err := os.Hostname()
		if err != nil || host == "" {
			host = "worker"
		}
		opts.ConsumerName = host + "-" + uuid.NewString()[:8]
	}
	if opts.Concurrency < 1 {
		opts.Concurrency = defaultConcurrency
	}
	if opts.BaseBackoff <= 0 {
		opts.BaseBackoff = defaultBaseBackoff
	}
	if opts.MaxBackoff <= 0 {
		opts.MaxBackoff = defaultMaxBackoff
	}
	if opts.ReadBlock <= 0 {
		opts.ReadBlock = defaultReadBlock
	}
	if opts.ClaimIdle <= 0 {
		opts.ClaimIdle = defaultClaimIdle
	}
	if opts.ClaimInterval <= 0 {
		opts.ClaimInterval = defaultClaimInterval
	}
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Engine{
		store:    store,
		redis:    redisClient,
		logger:   logger,
		opts:     opts,
		handlers: make(map[string]HandlerFunc),
		sem:      make(chan struct{}, opts.Concurrency),
	}
}

// Register binds a job type to its execution handler.
func (e *Engine) Register(jobType string, handler HandlerFunc) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.handlers[jobType] = handler
}

// HasHandler reports whether a handler is registered for jobType.
func (e *Engine) HasHandler(jobType string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	_, ok := e.handlers[jobType]
	return ok
}

// Schedule registers a periodic maintenance callback protected by a Redis
// distributed lock so only one pod executes it per interval.
func (e *Engine) Schedule(name, lockKey string, interval, lockTTL time.Duration, fn func(ctx context.Context) error) {
	if interval <= 0 || fn == nil {
		return
	}
	if lockTTL <= 0 {
		lockTTL = interval / 2
		if lockTTL < time.Second {
			lockTTL = time.Second
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.periodic = append(e.periodic, periodicTask{
		name:     name,
		lockKey:  lockKey,
		interval: interval,
		lockTTL:  lockTTL,
		fn:       fn,
	})
}

// Enqueue persists a queued job in PostgreSQL and publishes its ID to the
// Redis Stream. Callers must invoke this only after any domain transaction has
// committed (see EnqueueAfterCommit).
func (e *Engine) Enqueue(ctx context.Context, opts EnqueueOptions) (Job, error) {
	if strings.TrimSpace(opts.JobType) == "" {
		return Job{}, apperr.Invalid("job_type", "is required")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Job{}, fmt.Errorf("worker.Enqueue: %w", err)
	}
	payloadBytes, err := marshalJSONOrEmpty(opts.Payload)
	if err != nil {
		return Job{}, fmt.Errorf("worker.Enqueue: encode payload: %w", err)
	}
	metaBytes, err := marshalJSONOrEmpty(opts.Metadata)
	if err != nil {
		return Job{}, fmt.Errorf("worker.Enqueue: encode metadata: %w", err)
	}
	maxAttempts := opts.MaxAttempts
	if maxAttempts < 1 {
		maxAttempts = DefaultMaxAttempts
	}

	created, err := e.store.CreateJob(ctx, Job{
		ID:          id,
		JobType:     opts.JobType,
		Status:      StatusQueued,
		Payload:     payloadBytes,
		MaxAttempts: maxAttempts,
		CreatedBy:   opts.CreatedBy,
		Metadata:    metaBytes,
	})
	if err != nil {
		return Job{}, fmt.Errorf("worker.Enqueue: %w", err)
	}
	if err = e.pushStream(ctx, created.ID); err != nil {
		// Record failure cleanly if Redis is unreachable at enqueue time.
		if _, markErr := e.store.MarkFailed(ctx, created.ID, "failed to push job to Redis stream: "+err.Error()); markErr != nil {
			e.logger.WarnContext(ctx, "mark job failed after stream error", slog.Any("error", markErr))
		}
		return Job{}, fmt.Errorf("worker.Enqueue: %w", err)
	}
	return created, nil
}

// EnqueueAfterCommit enqueues a job once a database transaction has committed.
func (e *Engine) EnqueueAfterCommit(ctx context.Context, opts EnqueueOptions) (Job, error) {
	return e.Enqueue(ctx, opts)
}

// GetJob reads one job by ID from the durable ledger.
func (e *Engine) GetJob(ctx context.Context, id uuid.UUID) (Job, error) {
	return e.store.GetJob(ctx, id)
}

// ListJobs returns a paginated slice of jobs and aggregate status counts.
func (e *Engine) ListJobs(ctx context.Context, status, jobType string, limit, offset int32) (JobList, error) {
	return e.store.ListJobs(ctx, status, jobType, limit, offset)
}

func (e *Engine) pushStream(ctx context.Context, jobID uuid.UUID) error {
	if e.redis == nil {
		return errors.New("redis client is nil")
	}
	return e.redis.XAdd(ctx, &goredis.XAddArgs{
		Stream: e.opts.StreamKey,
		Values: map[string]any{"job_id": jobID.String()},
	}).Err()
}

func (e *Engine) ensureGroup(ctx context.Context) error {
	if e.redis == nil {
		return errors.New("redis client is nil")
	}
	err := e.redis.XGroupCreateMkStream(ctx, e.opts.StreamKey, e.opts.GroupName, "0").Err()
	if err != nil && !strings.Contains(err.Error(), "BUSYGROUP") {
		return fmt.Errorf("worker.ensureGroup: %w", err)
	}
	return nil
}

// Start launches the Redis stream consumer, crash-reclaim loop, and scheduled
// maintenance loops. When Options.Enabled is false, Start is a no-op so
// dedicated HTTP pods can enqueue jobs without executing them.
func (e *Engine) Start(ctx context.Context) error {
	if !e.opts.Enabled {
		e.logger.Info("background worker disabled by config")
		return nil
	}
	if err := e.ensureGroup(ctx); err != nil {
		e.logger.Warn("worker could not initialize Redis consumer group at startup; will retry in loop", slog.Any("error", err))
	}

	e.startOnce.Do(func() {
		runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
		e.cancel = cancel
		e.running.Store(true)

		e.loopWG.Add(2)
		go e.readLoop(runCtx)
		go e.reclaimLoop(runCtx)

		e.mu.RLock()
		tasks := append([]periodicTask(nil), e.periodic...)
		e.mu.RUnlock()
		for _, task := range tasks {
			e.loopWG.Add(1)
			go e.periodicLoop(runCtx, task)
		}
	})
	return nil
}

// Enabled reports whether worker execution is enabled on this instance.
func (e *Engine) Enabled() bool { return e.opts.Enabled }

// Running reports whether the consumer loops are currently active.
func (e *Engine) Running() bool { return e.running.Load() }

// Stop ceases accepting new jobs and waits for all in-flight jobs to finish
// cleanly (or until ctx expires).
func (e *Engine) Stop(ctx context.Context) error {
	var stopErr error
	e.stopOnce.Do(func() {
		e.running.Store(false)
		if e.cancel != nil {
			e.cancel()
		}
		done := make(chan struct{})
		go func() {
			e.loopWG.Wait()
			e.jobWG.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-ctx.Done():
			stopErr = ctx.Err()
		}
	})
	return stopErr
}

func (e *Engine) readLoop(ctx context.Context) {
	defer e.loopWG.Done()
	for {
		if ctx.Err() != nil {
			return
		}
		streams, err := e.redis.XReadGroup(ctx, &goredis.XReadGroupArgs{
			Group:    e.opts.GroupName,
			Consumer: e.opts.ConsumerName,
			Streams:  []string{e.opts.StreamKey, ">"},
			Count:    int64(e.opts.Concurrency),
			Block:    e.opts.ReadBlock,
		}).Result()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if errors.Is(err, goredis.Nil) {
				continue
			}
			if strings.Contains(err.Error(), "NOGROUP") {
				if groupErr := e.ensureGroup(ctx); groupErr != nil {
					e.logger.WarnContext(ctx, "worker ensure group failed", slog.Any("error", groupErr))
				}
			} else {
				e.logger.WarnContext(ctx, "worker stream read failed", slog.Any("error", err))
			}
			sleepCtx(ctx, e.opts.BaseBackoff)
			continue
		}
		for _, stream := range streams {
			for _, msg := range stream.Messages {
				e.dispatchMessage(ctx, msg)
			}
		}
	}
}

func (e *Engine) reclaimLoop(ctx context.Context) {
	defer e.loopWG.Done()
	ticker := time.NewTicker(e.opts.ClaimInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.reclaimPending(ctx)
		}
	}
}

func (e *Engine) reclaimPending(ctx context.Context) {
	start := "0-0"
	for {
		if ctx.Err() != nil {
			return
		}
		msgs, nextStart, err := e.redis.XAutoClaim(ctx, &goredis.XAutoClaimArgs{
			Stream:   e.opts.StreamKey,
			Group:    e.opts.GroupName,
			Consumer: e.opts.ConsumerName,
			MinIdle:  e.opts.ClaimIdle,
			Start:    start,
			Count:    int64(e.opts.Concurrency),
		}).Result()
		if err != nil {
			if !errors.Is(err, goredis.Nil) && ctx.Err() == nil {
				e.logger.WarnContext(ctx, "worker reclaim pending failed", slog.Any("error", err))
			}
			return
		}
		for _, msg := range msgs {
			e.dispatchMessage(ctx, msg)
		}
		if len(msgs) == 0 || nextStart == "0-0" {
			return
		}
		start = nextStart
	}
}

func (e *Engine) periodicLoop(ctx context.Context, task periodicTask) {
	defer e.loopWG.Done()
	ticker := time.NewTicker(task.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			lock, acquired, err := AcquireLock(ctx, e.redis, task.lockKey, task.lockTTL)
			if err != nil {
				e.logger.WarnContext(ctx, "acquire periodic lock failed",
					slog.String("task", task.name), slog.Any("error", err))
				continue
			}
			if !acquired {
				continue
			}
			e.jobWG.Add(1)
			go func(l *Lock) {
				defer e.jobWG.Done()
				// Let an in-flight periodic tick finish cleanly during graceful drain.
				runCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), task.lockTTL)
				defer cancel()
				defer func() {
					if relErr := l.Release(context.WithoutCancel(ctx)); relErr != nil {
						e.logger.Warn("release periodic lock", slog.String("task", task.name), slog.Any("error", relErr))
					}
				}()
				if runErr := task.fn(runCtx); runErr != nil {
					e.logger.Warn("periodic task failed", slog.String("task", task.name), slog.Any("error", runErr))
				}
			}(lock)
		}
	}
}

func (e *Engine) dispatchMessage(ctx context.Context, msg goredis.XMessage) {
	select {
	case e.sem <- struct{}{}:
	case <-ctx.Done():
		return
	}
	e.jobWG.Add(1)
	go func() {
		defer e.jobWG.Done()
		defer func() { <-e.sem }()
		// Once claimed, let the in-flight handler finish cleanly during Stop.
		e.processMessage(context.WithoutCancel(ctx), ctx, msg)
	}()
}

func (e *Engine) processMessage(workCtx, shutdownCtx context.Context, msg goredis.XMessage) {
	rawID, ok := msg.Values["job_id"].(string)
	if !ok {
		e.logger.Warn("worker dropping stream message without string job_id", slog.String("msg_id", msg.ID))
		e.ack(workCtx, msg.ID)
		return
	}
	jobID, err := uuid.Parse(rawID)
	if err != nil {
		e.logger.Warn("worker dropping malformed stream message", slog.String("msg_id", msg.ID))
		e.ack(workCtx, msg.ID)
		return
	}

	job, err := e.store.MarkRunning(workCtx, jobID)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			// Already completed/failed or unknown job; ack cleanly.
			e.ack(workCtx, msg.ID)
			return
		}
		e.logger.Warn("worker failed to mark job running",
			slog.String("job_id", jobID.String()), slog.Any("error", err))
		return
	}

	e.mu.RLock()
	handler, ok := e.handlers[job.JobType]
	e.mu.RUnlock()
	if !ok {
		e.failToDLQ(workCtx, job, msg.ID, "no handler registered for job type "+job.JobType)
		return
	}

	result, runErr := handler(workCtx, job)
	if runErr == nil {
		if _, markErr := e.store.MarkCompleted(workCtx, job.ID, result); markErr != nil {
			e.logger.Error("worker failed to mark job completed",
				slog.String("job_id", job.ID.String()), slog.Any("error", markErr))
			return
		}
		e.ack(workCtx, msg.ID)
		return
	}

	if job.Attempts < job.MaxAttempts {
		if _, markErr := e.store.MarkRetry(workCtx, job.ID, runErr.Error()); markErr != nil {
			e.logger.Error("worker failed to mark job for retry",
				slog.String("job_id", job.ID.String()), slog.Any("error", markErr))
		}
		backoff := e.backoffDuration(job.Attempts)
		sleepCtx(shutdownCtx, backoff)
		if pushErr := e.pushStream(workCtx, job.ID); pushErr != nil {
			e.logger.Error("worker failed to re-enqueue retry",
				slog.String("job_id", job.ID.String()), slog.Any("error", pushErr))
			return
		}
		e.ack(workCtx, msg.ID)
		return
	}

	e.failToDLQ(workCtx, job, msg.ID, runErr.Error())
}

func (e *Engine) failToDLQ(ctx context.Context, job Job, msgID, errMsg string) {
	if _, err := e.store.MarkFailed(ctx, job.ID, errMsg); err != nil {
		e.logger.Error("worker failed to mark job failed",
			slog.String("job_id", job.ID.String()), slog.Any("error", err))
	}
	if err := e.redis.XAdd(ctx, &goredis.XAddArgs{
		Stream: e.opts.DLQStreamKey,
		Values: map[string]any{
			"job_id":   job.ID.String(),
			"job_type": job.JobType,
			"error":    errMsg,
		},
	}).Err(); err != nil {
		e.logger.Warn("worker failed to publish dead-letter entry",
			slog.String("job_id", job.ID.String()), slog.Any("error", err))
	}
	e.ack(ctx, msgID)
}

func (e *Engine) ack(ctx context.Context, msgID string) {
	if err := e.redis.XAck(ctx, e.opts.StreamKey, e.opts.GroupName, msgID).Err(); err != nil {
		e.logger.Warn("worker XACK failed", slog.String("msg_id", msgID), slog.Any("error", err))
	}
}

func (e *Engine) backoffDuration(attempt int32) time.Duration {
	if attempt <= 1 {
		return e.opts.BaseBackoff
	}
	shift := min(attempt-1, 10)
	d := e.opts.BaseBackoff * (1 << shift)
	if d > e.opts.MaxBackoff || d <= 0 {
		return e.opts.MaxBackoff
	}
	return d
}

func sleepCtx(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

func marshalJSONOrEmpty(v any) (json.RawMessage, error) {
	if v == nil {
		return json.RawMessage("{}"), nil
	}
	if raw, ok := v.(json.RawMessage); ok {
		if len(raw) == 0 {
			return json.RawMessage("{}"), nil
		}
		return raw, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return b, nil
}
