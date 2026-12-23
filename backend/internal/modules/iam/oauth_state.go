package iam

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
)

// OAuthAttempt is what the server remembers between sending a browser to the
// provider and the provider sending it back.
type OAuthAttempt struct {
	State string `json:"state"`
	Nonce string `json:"nonce"`
	// CodeVerifier is the PKCE secret; the provider has only seen its hash.
	CodeVerifier string `json:"code_verifier"`
	// Mode is what the attempt was started for.
	Mode string `json:"mode"`
}

// OAuthStates keeps the attempts that have not come back yet.
type OAuthStates interface {
	Save(ctx context.Context, attempt OAuthAttempt, ttl time.Duration) error
	// Take returns an attempt once: it is gone afterwards. Unknown, used and
	// expired ones are apperr.ErrNotFound.
	Take(ctx context.Context, state string) (OAuthAttempt, error)
}

const googleStateKeyPrefix = "oauth:google:state:"

// RedisOAuthStates shares the attempts between instances.
type RedisOAuthStates struct {
	client *redis.Client
}

// NewRedisOAuthStates creates a RedisOAuthStates.
func NewRedisOAuthStates(client *redis.Client) *RedisOAuthStates {
	return &RedisOAuthStates{client: client}
}

// Save implements OAuthStates.
func (s *RedisOAuthStates) Save(ctx context.Context, attempt OAuthAttempt, ttl time.Duration) error {
	value, err := json.Marshal(attempt)
	if err != nil {
		return fmt.Errorf("iam.RedisOAuthStates.Save: %w", err)
	}
	if err = s.client.Set(ctx, googleStateKeyPrefix+attempt.State, value, ttl).Err(); err != nil {
		return fmt.Errorf("iam.RedisOAuthStates.Save: %w", err)
	}
	return nil
}

// Take implements OAuthStates with GETDEL, so that of two callbacks with the
// same state only one gets the attempt.
func (s *RedisOAuthStates) Take(ctx context.Context, state string) (OAuthAttempt, error) {
	value, err := s.client.GetDel(ctx, googleStateKeyPrefix+state).Bytes()
	if errors.Is(err, goredis.Nil) {
		return OAuthAttempt{}, fmt.Errorf("iam.RedisOAuthStates.Take: %w", apperr.ErrNotFound)
	}
	if err != nil {
		return OAuthAttempt{}, fmt.Errorf("iam.RedisOAuthStates.Take: %w", err)
	}
	var attempt OAuthAttempt
	if err = json.Unmarshal(value, &attempt); err != nil {
		return OAuthAttempt{}, fmt.Errorf("iam.RedisOAuthStates.Take: %w", err)
	}
	return attempt, nil
}
