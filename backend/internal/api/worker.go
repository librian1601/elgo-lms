package api

import (
	"context"
	"fmt"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
)

// RedisImportBlobStore implements iam.EphemeralBlobStore on Redis so encrypted
// CSV upload payloads live only ephemerally outside PostgreSQL.
type RedisImportBlobStore struct {
	client *redis.Client
}

var _ iam.EphemeralBlobStore = RedisImportBlobStore{}

// NewRedisImportBlobStore wraps client as an iam.EphemeralBlobStore.
func NewRedisImportBlobStore(client *redis.Client) RedisImportBlobStore {
	return RedisImportBlobStore{client: client}
}

// SetBlob stores value under key with ttl.
func (s RedisImportBlobStore) SetBlob(ctx context.Context, key, value string, ttl time.Duration) error {
	if err := s.client.Set(ctx, key, value, ttl).Err(); err != nil {
		return fmt.Errorf("api.RedisImportBlobStore.SetBlob: %w", err)
	}
	return nil
}

// GetBlob retrieves the encrypted payload at key.
func (s RedisImportBlobStore) GetBlob(ctx context.Context, key string) (string, error) {
	val, err := s.client.Get(ctx, key).Result()
	if err != nil {
		return "", fmt.Errorf("api.RedisImportBlobStore.GetBlob: %w", err)
	}
	return val, nil
}

// DeleteBlob removes key immediately after consumption or enqueue rollback.
func (s RedisImportBlobStore) DeleteBlob(ctx context.Context, key string) error {
	if err := s.client.Del(ctx, key).Err(); err != nil {
		return fmt.Errorf("api.RedisImportBlobStore.DeleteBlob: %w", err)
	}
	return nil
}
