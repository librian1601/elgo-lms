package realtime

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
)

// TicketTTL is how long a ticket may be redeemed: just long enough to open the
// socket after fetching it.
const TicketTTL = 30 * time.Second

const (
	ticketKeyPrefix = "elgo:rtticket:"
	ticketBytes     = 32
)

// TicketStore issues the single-use credentials that browsers present on the
// handshake. Issue only for a caller that is already authenticated.
type TicketStore interface {
	Issue(ctx context.Context, userID uuid.UUID) (string, error)
	// Redeem consumes a ticket. Unknown, used and expired tickets are
	// apperr.ErrUnauthorized.
	Redeem(ctx context.Context, ticket string) (uuid.UUID, error)
}

// RedisTicketStore shares tickets between instances.
type RedisTicketStore struct {
	client *redis.Client
}

// NewRedisTicketStore creates a RedisTicketStore.
func NewRedisTicketStore(client *redis.Client) *RedisTicketStore {
	return &RedisTicketStore{client: client}
}

// Issue returns a new ticket for userID.
func (s *RedisTicketStore) Issue(ctx context.Context, userID uuid.UUID) (string, error) {
	buf := make([]byte, ticketBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("realtime.RedisTicketStore.Issue: %w", err)
	}
	// URL-safe base64 without padding is also a valid subprotocol token.
	ticket := base64.RawURLEncoding.EncodeToString(buf)
	if err := s.client.Set(ctx, ticketKey(ticket), userID.String(), TicketTTL).Err(); err != nil {
		return "", fmt.Errorf("realtime.RedisTicketStore.Issue: %w", err)
	}
	return ticket, nil
}

// Redeem atomically reads and deletes the ticket.
func (s *RedisTicketStore) Redeem(ctx context.Context, ticket string) (uuid.UUID, error) {
	value, err := s.client.GetDel(ctx, ticketKey(ticket)).Result()
	if errors.Is(err, goredis.Nil) {
		return uuid.Nil, fmt.Errorf("realtime.RedisTicketStore.Redeem: %w", apperr.ErrUnauthorized)
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("realtime.RedisTicketStore.Redeem: %w", err)
	}
	userID, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, fmt.Errorf("realtime.RedisTicketStore.Redeem: %w", err)
	}
	return userID, nil
}

// ticketKey stores only a hash, so reading Redis does not yield usable tickets.
func ticketKey(ticket string) string {
	sum := sha256.Sum256([]byte(ticket))
	return ticketKeyPrefix + hex.EncodeToString(sum[:])
}
