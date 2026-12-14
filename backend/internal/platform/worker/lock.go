package worker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"

	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
)

var releaseLockScript = goredis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
	return redis.call("DEL", KEYS[1])
end
return 0
`)

// Lock is an exclusive Redis distributed lock held for a bounded TTL.
type Lock struct {
	client *redis.Client
	key    string
	token  string
}

// AcquireLock attempts to acquire a Redis distributed lock using SET NX PX.
// It returns (lock, true, nil) when acquired, or (nil, false, nil) when another
// node currently holds it.
func AcquireLock(ctx context.Context, client *redis.Client, key string, ttl time.Duration) (*Lock, bool, error) {
	if client == nil {
		return nil, false, fmt.Errorf("worker.AcquireLock: redis client is nil")
	}
	if ttl < 10*time.Millisecond {
		ttl = 10 * time.Millisecond
	}
	token := uuid.NewString()
	ok, err := client.SetNX(ctx, key, token, ttl).Result()
	if err != nil {
		return nil, false, fmt.Errorf("worker.AcquireLock(%s): %w", key, err)
	}
	if !ok {
		return nil, false, nil
	}
	return &Lock{client: client, key: key, token: token}, true, nil
}

// Release frees the lock only if the caller still owns its token.
func (l *Lock) Release(ctx context.Context) error {
	if l == nil || l.client == nil {
		return nil
	}
	if err := releaseLockScript.Run(ctx, l.client, []string{l.key}, l.token).Err(); err != nil && !errors.Is(err, goredis.Nil) {
		return fmt.Errorf("worker.Lock.Release(%s): %w", l.key, err)
	}
	return nil
}
