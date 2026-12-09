// Package ratelimit slows down the guessing of secrets, such as passwords and
// enrolment keys, by counting the attempts per key in fixed windows in Redis.
//
// It fails open: when Redis does not answer in time, the attempt is allowed and
// a warning is logged, as the rbac cache does, so that a Redis outage never
// locks users out.
package ratelimit

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	// KeyPrefix starts every key the limiter writes to Redis.
	KeyPrefix = "elgo:ratelimit:"
	// counterTimeout keeps an unreachable Redis from stalling requests.
	counterTimeout = 250 * time.Millisecond
)

// Rule allows Limit attempts per key in each Window. A Limit of 0 turns the
// rule off.
type Rule struct {
	// Name tells the rules apart in Redis and in the logs.
	Name   string
	Limit  int
	Window time.Duration
}

// PerMinute is a rule of limit attempts per minute.
func PerMinute(name string, limit int) Rule {
	return Rule{Name: name, Limit: limit, Window: time.Minute}
}

func (r Rule) enabled() bool {
	return r.Limit > 0 && r.Window > 0
}

// Counter counts attempts in fixed windows.
type Counter interface {
	// Hit adds an attempt to the window of key, which the first attempt opens
	// for window, and returns the attempts in it so far and the time it has
	// left.
	Hit(ctx context.Context, key string, window time.Duration) (count int64, left time.Duration, err error)
}

// Limiter applies rules with a Counter.
type Limiter struct {
	counter Counter
	logger  *slog.Logger
}

// New creates a Limiter.
func New(counter Counter, logger *slog.Logger) *Limiter {
	return &Limiter{counter: counter, logger: logger}
}

// Allow counts an attempt of key under rule. Once the attempts in the window
// exceed the limit it returns an apperr.RateLimitedError with the time the
// window has left; otherwise nil, also when the counter fails.
func (l *Limiter) Allow(ctx context.Context, rule Rule, key string) error {
	if !rule.enabled() {
		return nil
	}
	// A caller who hangs up still used the attempt, so the count does not
	// depend on the request context; only on the timeout.
	counterCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), counterTimeout)
	defer cancel()
	count, left, err := l.counter.Hit(counterCtx, KeyPrefix+rule.Name+":"+key, rule.Window)
	if err != nil {
		l.logger.WarnContext(ctx, "rate limiter unavailable, allowing the attempt",
			slog.String("rule", rule.Name), slog.Any("error", err))
		return nil
	}
	if count <= int64(rule.Limit) {
		return nil
	}
	if left <= 0 || left > rule.Window {
		left = rule.Window
	}
	return fmt.Errorf("ratelimit %s: %w", rule.Name, apperr.RateLimited(left))
}

// hitScript adds an attempt and returns the count and the milliseconds the
// window has left. The first attempt opens the window; a key that lost its
// expiry is given one again, so that it cannot count forever.
var hitScript = goredis.NewScript(`
local count = redis.call('INCR', KEYS[1])
local left = redis.call('PTTL', KEYS[1])
if left < 0 then
  redis.call('PEXPIRE', KEYS[1], ARGV[1])
  left = tonumber(ARGV[1])
end
return {count, left}
`)

// RedisCounter implements Counter on Redis. Each Hit is one atomic script.
type RedisCounter struct {
	client goredis.Scripter
}

// NewRedisCounter creates a RedisCounter.
func NewRedisCounter(client goredis.Scripter) RedisCounter {
	return RedisCounter{client: client}
}

// Hit implements Counter.
func (c RedisCounter) Hit(ctx context.Context, key string, window time.Duration) (int64, time.Duration, error) {
	values, err := hitScript.Run(ctx, c.client, []string{key}, window.Milliseconds()).Int64Slice()
	if err != nil {
		return 0, 0, fmt.Errorf("ratelimit.Hit: %w", err)
	}
	if len(values) != 2 {
		return 0, 0, fmt.Errorf("ratelimit.Hit: unexpected reply %v", values)
	}
	return values[0], time.Duration(values[1]) * time.Millisecond, nil
}
