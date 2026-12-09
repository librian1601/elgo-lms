package ratelimit

// These tests need the Redis of local development (REDIS_ADDR); they are skipped
// when none is reachable. They use database TEST_REDIS_DB (14 by default), never
// the REDIS_DB of development.

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
)

// defaultTestRedisDB keeps the tests away from development (0) and from the load
// test (15).
const defaultTestRedisDB = 14

func redisDBSetting(t *testing.T, key string, fallback int) int {
	t.Helper()
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	db, err := strconv.Atoi(raw)
	if err != nil || db < 0 {
		t.Fatalf("%s=%q: must be a Redis database number", key, raw)
	}
	return db
}

func openTestRedis(t *testing.T) *redis.Client {
	t.Helper()
	opts := redis.Options{Addr: os.Getenv("REDIS_ADDR"), Password: os.Getenv("REDIS_PASSWORD")}
	if opts.Addr == "" {
		opts.Addr = "127.0.0.1:6379"
	}
	opts.DB = redisDBSetting(t, "TEST_REDIS_DB", defaultTestRedisDB)
	if opts.DB == redisDBSetting(t, "REDIS_DB", 0) {
		t.Fatalf("TEST_REDIS_DB=%d is the Redis database of development (REDIS_DB); choose another one", opts.DB)
	}
	client := redis.New(opts)
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close redis: %v", err)
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := client.HealthCheck(ctx); err != nil {
		t.Skipf("redis at %s is not available: %v", opts.Addr, err)
	}
	return client
}

// removeKey deletes a key of the test when it ends.
func removeKey(t *testing.T, client *redis.Client, key string) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := client.Del(ctx, key).Err(); err != nil {
			t.Errorf("delete %s: %v", key, err)
		}
	})
}

func TestRedisCounterHit(t *testing.T) {
	t.Parallel()
	client := openTestRedis(t)
	counter := NewRedisCounter(client)
	key := KeyPrefix + "test:" + uuid.NewString()
	removeKey(t, client, key)

	for want := int64(1); want <= 3; want++ {
		count, left, err := counter.Hit(t.Context(), key, time.Minute)
		if err != nil {
			t.Fatalf("Hit: %v", err)
		}
		if count != want || left <= 0 || left > time.Minute {
			t.Errorf("Hit = %d, %s; want %d within a minute", count, left, want)
		}
	}
	ttl, err := client.PTTL(t.Context(), key).Result()
	if err != nil || ttl <= 0 || ttl > time.Minute {
		t.Errorf("PTTL = %s, %v; the window must expire", ttl, err)
	}
}

func TestRedisCounterRepairsAKeyWithoutExpiry(t *testing.T) {
	t.Parallel()
	client := openTestRedis(t)
	key := KeyPrefix + "test:" + uuid.NewString()
	removeKey(t, client, key)
	if err := client.Set(t.Context(), key, 7, 0).Err(); err != nil {
		t.Fatalf("set: %v", err)
	}

	count, left, err := NewRedisCounter(client).Hit(t.Context(), key, time.Minute)
	if err != nil || count != 8 || left != time.Minute {
		t.Fatalf("Hit = %d, %s, %v; want 8 with a fresh window", count, left, err)
	}
	if ttl, ttlErr := client.PTTL(t.Context(), key).Result(); ttlErr != nil || ttl <= 0 {
		t.Errorf("PTTL = %s, %v; the key must expire again", ttl, ttlErr)
	}
}

func TestLimiterOnRedis(t *testing.T) {
	t.Parallel()
	client := openTestRedis(t)
	limiter := New(NewRedisCounter(client), slog.New(slog.DiscardHandler))
	rule := Rule{Name: "test", Limit: 2, Window: 30 * time.Second}
	key := uuid.NewString()
	removeKey(t, client, KeyPrefix+rule.Name+":"+key)

	for range rule.Limit {
		if err := limiter.Allow(t.Context(), rule, key); err != nil {
			t.Fatalf("Allow: %v", err)
		}
	}
	err := limiter.Allow(t.Context(), rule, key)
	var limited *apperr.RateLimitedError
	if !errors.As(err, &limited) || limited.RetryAfter <= 0 || limited.RetryAfter > rule.Window {
		t.Fatalf("Allow over the limit = %v, want a wait within the window", err)
	}
}
