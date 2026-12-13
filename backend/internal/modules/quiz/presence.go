package quiz

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"

	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
)

const (
	presenceConnPrefix  = "elgo:exam:conns:"
	presenceStatePrefix = "elgo:exam:state:"
	presenceConnTTL     = 75 * time.Second
	presenceStateTTL    = 24 * time.Hour

	// ProctorPresenceOnline / Offline report learner WebSocket connectivity.
	ProctorPresenceOnline  = "online"
	ProctorPresenceOffline = "offline"

	// ProctorTabVisible / Hidden mirror browser visibility events.
	ProctorTabVisible = "visible"
	ProctorTabHidden  = "hidden"
)

// PresenceSnapshot is the multi-node connectivity and tab visibility state of
// one active or recent exam attempt.
type PresenceSnapshot struct {
	Online          bool
	TabState        string
	DisconnectCount int
	TabHiddenCount  int
	LastSeenAt      *time.Time
}

// PresenceStatus returns "online" or "offline".
func (p PresenceSnapshot) PresenceStatus() string {
	if p.Online {
		return ProctorPresenceOnline
	}
	return ProctorPresenceOffline
}

// NormalizedTabState returns "hidden" or "visible" (defaulting to visible).
func (p PresenceSnapshot) NormalizedTabState() string {
	if p.TabState == ProctorTabHidden {
		return ProctorTabHidden
	}
	return ProctorTabVisible
}

// PresenceStore persists live exam connectivity in Redis so proctors on any
// cluster node observe accurate online/offline, tab visibility, disconnect
// count, and last_seen_at values.
type PresenceStore interface {
	MarkConnected(ctx context.Context, attemptID, connID uuid.UUID, at time.Time) (PresenceSnapshot, error)
	MarkDisconnected(ctx context.Context, attemptID, connID uuid.UUID, at time.Time) (PresenceSnapshot, error)
	Touch(ctx context.Context, attemptID, connID uuid.UUID, at time.Time) (PresenceSnapshot, error)
	SetTabState(ctx context.Context, attemptID, connID uuid.UUID, tabState string, at time.Time) (PresenceSnapshot, error)
	GetMany(ctx context.Context, attemptIDs []uuid.UUID, at time.Time) (map[uuid.UUID]PresenceSnapshot, error)
}

// RedisPresenceStore stores per-attempt WebSocket connection leases in a Redis
// ZSET (scored by expiry ms) and durable exam session counters in a Redis Hash.
// Using a ZSET per attempt handles both multi-tab learners and sudden pod
// crashes without ever leaving phantom "online" entries.
type RedisPresenceStore struct {
	client  *redis.Client
	connTTL time.Duration
}

var _ PresenceStore = (*RedisPresenceStore)(nil)

// NewRedisPresenceStore creates a multi-node RedisPresenceStore.
func NewRedisPresenceStore(client *redis.Client) *RedisPresenceStore {
	return &RedisPresenceStore{client: client, connTTL: presenceConnTTL}
}

func connKey(attemptID uuid.UUID) string  { return presenceConnPrefix + attemptID.String() }
func stateKey(attemptID uuid.UUID) string { return presenceStatePrefix + attemptID.String() }

func (s *RedisPresenceStore) ttl() time.Duration {
	if s.connTTL <= 0 {
		return presenceConnTTL
	}
	return s.connTTL
}

// MarkConnected registers connID as active for attemptID and resets tab_state to visible.
func (s *RedisPresenceStore) MarkConnected(ctx context.Context, attemptID, connID uuid.UUID, at time.Time) (PresenceSnapshot, error) {
	nowUTC := at.UTC()
	expMs := float64(nowUTC.Add(s.ttl()).UnixMilli())
	cKey, stKey := connKey(attemptID), stateKey(attemptID)

	pipe := s.client.Pipeline()
	pipe.ZRemRangeByScore(ctx, cKey, "-inf", strconv.FormatInt(nowUTC.UnixMilli(), 10))
	pipe.ZAdd(ctx, cKey, goredis.Z{Score: expMs, Member: connID.String()})
	pipe.PExpire(ctx, cKey, s.ttl()+15*time.Second)
	pipe.HSet(ctx, stKey, "last_seen_at", nowUTC.Format(time.RFC3339Nano), "tab_state", ProctorTabVisible)
	pipe.Expire(ctx, stKey, presenceStateTTL)
	countCmd := pipe.ZCard(ctx, cKey)
	hashCmd := pipe.HGetAll(ctx, stKey)
	if _, err := pipe.Exec(ctx); err != nil {
		return PresenceSnapshot{}, fmt.Errorf("quiz.presence.MarkConnected: %w", err)
	}
	return decodePresence(countCmd.Val(), hashCmd.Val()), nil
}

// MarkDisconnected removes connID and increments disconnect_count when the
// learner has no remaining active connections for attemptID.
func (s *RedisPresenceStore) MarkDisconnected(ctx context.Context, attemptID, connID uuid.UUID, at time.Time) (PresenceSnapshot, error) {
	nowUTC := at.UTC()
	cKey, stKey := connKey(attemptID), stateKey(attemptID)

	pipe := s.client.Pipeline()
	pipe.ZRem(ctx, cKey, connID.String())
	pipe.ZRemRangeByScore(ctx, cKey, "-inf", strconv.FormatInt(nowUTC.UnixMilli(), 10))
	remainingCmd := pipe.ZCard(ctx, cKey)
	pipe.HSet(ctx, stKey, "last_seen_at", nowUTC.Format(time.RFC3339Nano))
	pipe.Expire(ctx, stKey, presenceStateTTL)
	if _, err := pipe.Exec(ctx); err != nil {
		return PresenceSnapshot{}, fmt.Errorf("quiz.presence.MarkDisconnected: %w", err)
	}

	remaining := remainingCmd.Val()
	if remaining == 0 {
		p2 := s.client.Pipeline()
		p2.HIncrBy(ctx, stKey, "disconnect_count", 1)
		p2.Expire(ctx, stKey, presenceStateTTL)
		hashCmd := p2.HGetAll(ctx, stKey)
		if _, err := p2.Exec(ctx); err != nil {
			return PresenceSnapshot{}, fmt.Errorf("quiz.presence.MarkDisconnected: incr: %w", err)
		}
		return decodePresence(0, hashCmd.Val()), nil
	}

	fields, err := s.client.HGetAll(ctx, stKey).Result()
	if err != nil {
		return PresenceSnapshot{}, fmt.Errorf("quiz.presence.MarkDisconnected: read: %w", err)
	}
	return decodePresence(remaining, fields), nil
}

// Touch renews the active lease of connID and updates last_seen_at.
func (s *RedisPresenceStore) Touch(ctx context.Context, attemptID, connID uuid.UUID, at time.Time) (PresenceSnapshot, error) {
	nowUTC := at.UTC()
	expMs := float64(nowUTC.Add(s.ttl()).UnixMilli())
	cKey, stKey := connKey(attemptID), stateKey(attemptID)

	pipe := s.client.Pipeline()
	pipe.ZRemRangeByScore(ctx, cKey, "-inf", strconv.FormatInt(nowUTC.UnixMilli(), 10))
	pipe.ZAdd(ctx, cKey, goredis.Z{Score: expMs, Member: connID.String()})
	pipe.PExpire(ctx, cKey, s.ttl()+15*time.Second)
	pipe.HSet(ctx, stKey, "last_seen_at", nowUTC.Format(time.RFC3339Nano))
	pipe.Expire(ctx, stKey, presenceStateTTL)
	countCmd := pipe.ZCard(ctx, cKey)
	hashCmd := pipe.HGetAll(ctx, stKey)
	if _, err := pipe.Exec(ctx); err != nil {
		return PresenceSnapshot{}, fmt.Errorf("quiz.presence.Touch: %w", err)
	}
	return decodePresence(countCmd.Val(), hashCmd.Val()), nil
}

// SetTabState records a browser visibility transition (tab_hidden / tab_visible)
// and renews the connection lease.
func (s *RedisPresenceStore) SetTabState(ctx context.Context, attemptID, connID uuid.UUID, tabState string, at time.Time) (PresenceSnapshot, error) {
	normalized := ProctorTabVisible
	if tabState == ProctorTabHidden || tabState == "tab_hidden" {
		normalized = ProctorTabHidden
	}
	nowUTC := at.UTC()
	expMs := float64(nowUTC.Add(s.ttl()).UnixMilli())
	cKey, stKey := connKey(attemptID), stateKey(attemptID)

	pipe := s.client.Pipeline()
	pipe.ZRemRangeByScore(ctx, cKey, "-inf", strconv.FormatInt(nowUTC.UnixMilli(), 10))
	pipe.ZAdd(ctx, cKey, goredis.Z{Score: expMs, Member: connID.String()})
	pipe.PExpire(ctx, cKey, s.ttl()+15*time.Second)
	pipe.HSet(ctx, stKey, "last_seen_at", nowUTC.Format(time.RFC3339Nano), "tab_state", normalized)
	if normalized == ProctorTabHidden {
		pipe.HIncrBy(ctx, stKey, "tab_hidden_count", 1)
	}
	pipe.Expire(ctx, stKey, presenceStateTTL)
	countCmd := pipe.ZCard(ctx, cKey)
	hashCmd := pipe.HGetAll(ctx, stKey)
	if _, err := pipe.Exec(ctx); err != nil {
		return PresenceSnapshot{}, fmt.Errorf("quiz.presence.SetTabState: %w", err)
	}
	return decodePresence(countCmd.Val(), hashCmd.Val()), nil
}

// GetMany fetches live presence for all attemptIDs in one Redis pipeline round-trip.
func (s *RedisPresenceStore) GetMany(ctx context.Context, attemptIDs []uuid.UUID, at time.Time) (map[uuid.UUID]PresenceSnapshot, error) {
	out := make(map[uuid.UUID]PresenceSnapshot, len(attemptIDs))
	if len(attemptIDs) == 0 {
		return out, nil
	}
	nowMs := strconv.FormatInt(at.UTC().UnixMilli(), 10)
	type entryCmds struct {
		id    uuid.UUID
		count *goredis.IntCmd
		hash  *goredis.MapStringStringCmd
	}
	cmds := make([]entryCmds, len(attemptIDs))
	pipe := s.client.Pipeline()
	for i, id := range attemptIDs {
		cKey, stKey := connKey(id), stateKey(id)
		pipe.ZRemRangeByScore(ctx, cKey, "-inf", nowMs)
		cmds[i] = entryCmds{
			id:    id,
			count: pipe.ZCard(ctx, cKey),
			hash:  pipe.HGetAll(ctx, stKey),
		}
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, fmt.Errorf("quiz.presence.GetMany: %w", err)
	}
	for _, cmd := range cmds {
		out[cmd.id] = decodePresence(cmd.count.Val(), cmd.hash.Val())
	}
	return out, nil
}

func decodePresence(activeConns int64, fields map[string]string) PresenceSnapshot {
	snap := PresenceSnapshot{
		Online:   activeConns > 0,
		TabState: ProctorTabVisible,
	}
	if fields["tab_state"] == ProctorTabHidden {
		snap.TabState = ProctorTabHidden
	}
	if raw, ok := fields["disconnect_count"]; ok {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			snap.DisconnectCount = n
		}
	}
	if raw, ok := fields["tab_hidden_count"]; ok {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			snap.TabHiddenCount = n
		}
	}
	if raw, ok := fields["last_seen_at"]; ok && raw != "" {
		if ts, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			utc := ts.UTC()
			snap.LastSeenAt = &utc
		}
	}
	return snap
}
