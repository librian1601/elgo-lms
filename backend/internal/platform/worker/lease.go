package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

const minLeaseRenewInterval = 10 * time.Millisecond

// ErrLeaseLost is passed as the cancellation cause to a job handler's context
// when the worker loses ownership of the job's Redis lease (for example, after
// a network outage longer than ClaimIdle or after another worker reclaimed the
// message).
var ErrLeaseLost = errors.New("worker: job lease lost")

// renewLeaseScript atomically verifies lease token ownership, extends the lease
// key TTL, and resets the stream PEL entry's idle timer so XAUTOCLAIM will not
// reclaim the message while this worker is actively executing it.
//
// KEYS[1] = leaseKey, KEYS[2] = streamKey
// ARGV[1] = token, ARGV[2] = ttlMs, ARGV[3] = groupName, ARGV[4] = consumerName, ARGV[5] = msgID
var renewLeaseScript = goredis.NewScript(`
if redis.call("GET", KEYS[1]) ~= ARGV[1] then
	return 0
end
redis.call("PEXPIRE", KEYS[1], ARGV[2])
redis.call("XCLAIM", KEYS[2], ARGV[3], ARGV[4], 0, ARGV[5], "IDLE", 0, "JUSTID")
return 1
`)

// releaseJobLeaseScript deletes the lease key only if the caller still owns its
// token (without acknowledging the PEL entry).
//
// KEYS[1] = leaseKey
// ARGV[1] = token
var releaseJobLeaseScript = goredis.NewScript(`
if redis.call("GET", KEYS[1]) ~= ARGV[1] then
	return 0
end
return redis.call("DEL", KEYS[1])
`)

// fencedAckScript atomically verifies lease ownership, acknowledges the stream
// message, and deletes the lease key. A stale worker whose lease expired or was
// taken over cannot acknowledge a replacement worker's in-flight message.
//
// KEYS[1] = leaseKey, KEYS[2] = streamKey
// ARGV[1] = token, ARGV[2] = groupName, ARGV[3] = msgID
var fencedAckScript = goredis.NewScript(`
if redis.call("GET", KEYS[1]) ~= ARGV[1] then
	return 0
end
redis.call("XACK", KEYS[2], ARGV[2], ARGV[3])
redis.call("DEL", KEYS[1])
return 1
`)

// fencedRequeueAndAckScript atomically verifies lease ownership, enqueues a
// retry entry onto the stream, acknowledges the old message, and releases the
// lease key so the retry can be picked up immediately.
//
// KEYS[1] = leaseKey, KEYS[2] = streamKey
// ARGV[1] = token, ARGV[2] = groupName, ARGV[3] = msgID, ARGV[4] = jobID
var fencedRequeueAndAckScript = goredis.NewScript(`
if redis.call("GET", KEYS[1]) ~= ARGV[1] then
	return 0
end
redis.call("XADD", KEYS[2], "*", "job_id", ARGV[4])
redis.call("XACK", KEYS[2], ARGV[2], ARGV[3])
redis.call("DEL", KEYS[1])
return 1
`)

// fencedFailToDLQScript atomically verifies lease ownership, appends the failed
// job to the dead-letter stream, acknowledges the original stream message, and
// releases the lease key.
//
// KEYS[1] = leaseKey, KEYS[2] = streamKey, KEYS[3] = dlqStreamKey
// ARGV[1] = token, ARGV[2] = groupName, ARGV[3] = msgID, ARGV[4] = jobID, ARGV[5] = jobType, ARGV[6] = errMsg
var fencedFailToDLQScript = goredis.NewScript(`
if redis.call("GET", KEYS[1]) ~= ARGV[1] then
	return 0
end
redis.call("XADD", KEYS[3], "*", "job_id", ARGV[4], "job_type", ARGV[5], "error", ARGV[6])
redis.call("XACK", KEYS[2], ARGV[2], ARGV[3])
redis.call("DEL", KEYS[1])
return 1
`)

type jobLease struct {
	engine     *Engine
	key        string
	token      string
	msgID      string
	jobID      uuid.UUID
	ttl        time.Duration
	interval   time.Duration
	acquiredAt time.Time
	lost       atomic.Bool
}

func resolveLeaseRenewInterval(claimIdle, configured time.Duration) time.Duration {
	if configured > 0 && configured < claimIdle {
		return configured
	}
	interval := claimIdle / 3
	if interval < minLeaseRenewInterval {
		if claimIdle >= 3*minLeaseRenewInterval {
			interval = minLeaseRenewInterval
		} else if interval < time.Millisecond {
			interval = time.Millisecond
		}
	}
	return interval
}

func (e *Engine) leaseKey(jobID uuid.UUID) string {
	return e.opts.StreamKey + ":" + e.opts.GroupName + ":lease:" + jobID.String()
}

func (e *Engine) acquireJobLease(ctx context.Context, jobID uuid.UUID, msgID string) (*jobLease, bool, error) {
	if e.redis == nil {
		return nil, false, errors.New("worker.acquireJobLease: redis client is nil")
	}
	key := e.leaseKey(jobID)
	token := uuid.NewString()
	ttl := e.opts.ClaimIdle
	if ttl < minLeaseRenewInterval {
		ttl = minLeaseRenewInterval
	}
	acquiredAt := time.Now()
	ok, err := e.redis.SetNX(ctx, key, token, ttl).Result()
	if err != nil {
		return nil, false, fmt.Errorf("worker.acquireJobLease(%s): %w", jobID, err)
	}
	if !ok {
		return nil, false, nil
	}
	return &jobLease{
		engine:     e,
		key:        key,
		token:      token,
		msgID:      msgID,
		jobID:      jobID,
		ttl:        ttl,
		interval:   e.opts.LeaseRenewInterval,
		acquiredAt: acquiredAt,
	}, true, nil
}

func (l *jobLease) Lost() bool {
	return l.lost.Load()
}

func (l *jobLease) ttlMillis() int64 {
	ms := l.ttl.Milliseconds()
	if ms < 10 {
		return 10
	}
	return ms
}

// Renew verifies token ownership in Redis, extends the lease TTL, and resets
// the stream PEL idle timer. Returns (false, nil) if ownership has been lost.
func (l *jobLease) Renew(ctx context.Context) (bool, error) {
	res, err := renewLeaseScript.Run(
		ctx,
		l.engine.redis,
		[]string{l.key, l.engine.opts.StreamKey},
		l.token,
		l.ttlMillis(),
		l.engine.opts.GroupName,
		l.engine.opts.ConsumerName,
		l.msgID,
	).Int()
	if err != nil {
		return false, fmt.Errorf("worker.jobLease.Renew(%s): %w", l.jobID, err)
	}
	if res != 1 {
		l.lost.Store(true)
		return false, nil
	}
	return true, nil
}

// Release frees the lease key if this worker still owns its token.
func (l *jobLease) Release(ctx context.Context) (bool, error) {
	res, err := releaseJobLeaseScript.Run(
		ctx,
		l.engine.redis,
		[]string{l.key},
		l.token,
	).Int()
	if err != nil && !errors.Is(err, goredis.Nil) {
		return false, fmt.Errorf("worker.jobLease.Release(%s): %w", l.jobID, err)
	}
	return res == 1, nil
}

// Ack atomically acknowledges the stream entry and deletes the lease key only
// if this worker still owns its token.
func (l *jobLease) Ack(ctx context.Context) (bool, error) {
	res, err := fencedAckScript.Run(
		ctx,
		l.engine.redis,
		[]string{l.key, l.engine.opts.StreamKey},
		l.token,
		l.engine.opts.GroupName,
		l.msgID,
	).Int()
	if err != nil {
		return false, fmt.Errorf("worker.jobLease.Ack(%s): %w", l.jobID, err)
	}
	if res != 1 {
		l.lost.Store(true)
		return false, nil
	}
	return true, nil
}

// RequeueAndAck atomically appends a retry entry, acknowledges the current
// stream entry, and deletes the lease key only if this worker still owns its
// token.
func (l *jobLease) RequeueAndAck(ctx context.Context) (bool, error) {
	res, err := fencedRequeueAndAckScript.Run(
		ctx,
		l.engine.redis,
		[]string{l.key, l.engine.opts.StreamKey},
		l.token,
		l.engine.opts.GroupName,
		l.msgID,
		l.jobID.String(),
	).Int()
	if err != nil {
		return false, fmt.Errorf("worker.jobLease.RequeueAndAck(%s): %w", l.jobID, err)
	}
	if res != 1 {
		l.lost.Store(true)
		return false, nil
	}
	return true, nil
}

// FailToDLQ atomically records the job in the dead-letter stream, acknowledges
// the original stream entry, and deletes the lease key only if this worker
// still owns its token.
func (l *jobLease) FailToDLQ(ctx context.Context, jobType, errMsg string) (bool, error) {
	res, err := fencedFailToDLQScript.Run(
		ctx,
		l.engine.redis,
		[]string{l.key, l.engine.opts.StreamKey, l.engine.opts.DLQStreamKey},
		l.token,
		l.engine.opts.GroupName,
		l.msgID,
		l.jobID.String(),
		jobType,
		errMsg,
	).Int()
	if err != nil {
		return false, fmt.Errorf("worker.jobLease.FailToDLQ(%s): %w", l.jobID, err)
	}
	if res != 1 {
		l.lost.Store(true)
		return false, nil
	}
	return true, nil
}

// startHeartbeat spawns a bounded background goroutine that renews the lease
// every l.interval while the job runs. If ownership is lost in Redis or Redis
// stays unreachable past the current lease deadline, jobCtx is cancelled with
// ErrLeaseLost. Calling the returned stop function stops the goroutine and
// blocks until it has exited.
func (l *jobLease) startHeartbeat(parentCtx context.Context) (context.Context, func()) {
	jobCtx, cancelJob := context.WithCancelCause(parentCtx)
	hbCtx, stopHB := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		defer close(done)

		leaseDeadline := l.acquiredAt.Add(l.ttl)
		ticker := time.NewTicker(l.interval)
		defer ticker.Stop()

		initialWait := time.Until(leaseDeadline)
		if initialWait < 0 {
			initialWait = 0
		}
		deadlineTimer := time.NewTimer(initialWait)
		defer deadlineTimer.Stop()

		for {
			select {
			case <-hbCtx.Done():
				return
			case <-jobCtx.Done():
				return
			case <-deadlineTimer.C:
				l.markLost(cancelJob, "lease deadline elapsed without successful renewal", nil)
				return
			case <-ticker.C:
				remaining := time.Until(leaseDeadline)
				if remaining <= 0 {
					l.markLost(cancelJob, "lease deadline elapsed before renewal", nil)
					return
				}
				attemptStart := time.Now()
				callCtx, callCancel := context.WithTimeout(hbCtx, remaining)
				renewed, err := l.Renew(callCtx)
				callCancel()
				if hbCtx.Err() != nil {
					return
				}
				if err != nil {
					l.engine.logger.Warn("worker lease renewal failed",
						slog.String("job_id", l.jobID.String()),
						slog.String("msg_id", l.msgID),
						slog.Any("error", err))
					if !time.Now().Before(leaseDeadline) {
						l.markLost(cancelJob, "lease expired while redis was unreachable", err)
						return
					}
					continue
				}
				if !renewed {
					l.markLost(cancelJob, "lease ownership lost in redis", nil)
					return
				}
				leaseDeadline = attemptStart.Add(l.ttl)
				nextWait := time.Until(leaseDeadline)
				if nextWait <= 0 {
					l.markLost(cancelJob, "renewed lease deadline already passed", nil)
					return
				}
				deadlineTimer.Reset(nextWait)
			}
		}
	}()

	var stopOnce sync.Once
	stop := func() {
		stopOnce.Do(func() {
			stopHB()
			<-done
			cancelJob(nil)
		})
	}
	return jobCtx, stop
}

func (l *jobLease) markLost(cancelJob context.CancelCauseFunc, reason string, err error) {
	l.lost.Store(true)
	if err != nil {
		l.engine.logger.Warn("worker lost job lease; cancelling handler context",
			slog.String("job_id", l.jobID.String()),
			slog.String("msg_id", l.msgID),
			slog.String("reason", reason),
			slog.Any("error", err))
	} else {
		l.engine.logger.Warn("worker lost job lease; cancelling handler context",
			slog.String("job_id", l.jobID.String()),
			slog.String("msg_id", l.msgID),
			slog.String("reason", reason))
	}
	cancelJob(ErrLeaseLost)
}
