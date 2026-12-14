package quiz

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
)

func TestNormalizeProctorReason(t *testing.T) {
	t.Parallel()

	got, err := normalizeProctorReason("   ")
	if err != nil || got != "" {
		t.Fatalf("blank reason = (%q, %v), want (\"\", nil)", got, err)
	}

	got, err = normalizeProctorReason("  kendala jaringan 5 menit  ")
	if err != nil || got != "kendala jaringan 5 menit" {
		t.Fatalf("trimmed reason = (%q, %v)", got, err)
	}

	if _, err = normalizeProctorReason("bad\x00char"); err == nil {
		t.Error("expected control character to be rejected")
	}

	tooLong := strings.Repeat("a", MaxProctorReasonLen+1)
	if _, err = normalizeProctorReason(tooLong); err == nil {
		t.Error("expected overlong reason to be rejected")
	}
}

func TestPresenceSnapshotHelpers(t *testing.T) {
	t.Parallel()

	var zero PresenceSnapshot
	if zero.PresenceStatus() != ProctorPresenceOffline {
		t.Errorf("zero PresenceStatus = %q", zero.PresenceStatus())
	}
	if zero.NormalizedTabState() != ProctorTabVisible {
		t.Errorf("zero NormalizedTabState = %q", zero.NormalizedTabState())
	}

	active := PresenceSnapshot{Online: true, TabState: ProctorTabHidden}
	if active.PresenceStatus() != ProctorPresenceOnline {
		t.Errorf("active PresenceStatus = %q", active.PresenceStatus())
	}
	if active.NormalizedTabState() != ProctorTabHidden {
		t.Errorf("active NormalizedTabState = %q", active.NormalizedTabState())
	}
}

func openTestRedis(t *testing.T) *redis.Client {
	t.Helper()
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6379"
	}
	dbIndex := 14
	if raw := os.Getenv("TEST_REDIS_DB"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			t.Fatalf("TEST_REDIS_DB=%q invalid", raw)
		}
		dbIndex = parsed
	}
	devDB := 0
	if raw := os.Getenv("REDIS_DB"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			devDB = parsed
		}
	}
	if dbIndex == devDB {
		t.Fatalf("TEST_REDIS_DB=%d collides with REDIS_DB=%d", dbIndex, devDB)
	}
	client := redis.New(redis.Options{
		Addr:     addr,
		Password: os.Getenv("REDIS_PASSWORD"),
		DB:       dbIndex,
	})
	if err := client.HealthCheck(t.Context()); err != nil {
		if closeErr := client.Close(); closeErr != nil {
			t.Logf("close redis: %v", closeErr)
		}
		t.Skipf("redis at %s unavailable: %v", addr, err)
	}
	t.Cleanup(func() {
		if closeErr := client.Close(); closeErr != nil {
			t.Errorf("close redis: %v", closeErr)
		}
	})
	return client
}

func TestRedisPresenceStoreLifecycleAndLeaseExpiry(t *testing.T) {
	t.Parallel()
	client := openTestRedis(t)
	store := &RedisPresenceStore{client: client, connTTL: 200 * time.Millisecond}

	attemptA := uuid.Must(uuid.NewV7())
	attemptB := uuid.Must(uuid.NewV7())
	conn1 := uuid.Must(uuid.NewV7())
	conn2 := uuid.Must(uuid.NewV7())
	t.Cleanup(func() {
		if err := client.Del(t.Context(),
			connKey(attemptA), stateKey(attemptA),
			connKey(attemptB), stateKey(attemptB),
		).Err(); err != nil {
			t.Logf("cleanup presence keys: %v", err)
		}
	})

	t0 := time.Now().UTC().Truncate(time.Millisecond)
	snap, err := store.MarkConnected(t.Context(), attemptA, conn1, t0)
	if err != nil {
		t.Fatalf("MarkConnected conn1: %v", err)
	}
	if !snap.Online || snap.NormalizedTabState() != ProctorTabVisible || snap.DisconnectCount != 0 || snap.LastSeenAt == nil {
		t.Fatalf("after conn1 connect = %+v", snap)
	}

	// Second tab connects: disconnecting tab 1 must keep the learner online without counting a disconnect.
	if _, err = store.MarkConnected(t.Context(), attemptA, conn2, t0.Add(10*time.Millisecond)); err != nil {
		t.Fatalf("MarkConnected conn2: %v", err)
	}
	snap, err = store.MarkDisconnected(t.Context(), attemptA, conn1, t0.Add(20*time.Millisecond))
	if err != nil {
		t.Fatalf("MarkDisconnected conn1: %v", err)
	}
	if !snap.Online || snap.DisconnectCount != 0 {
		t.Fatalf("after 1 of 2 tabs disconnected = %+v, want online & disconnect_count=0", snap)
	}

	// Tab visibility transitions increment tab_hidden_count only on hidden.
	snap, err = store.SetTabState(t.Context(), attemptA, conn2, "tab_hidden", t0.Add(30*time.Millisecond))
	if err != nil {
		t.Fatalf("SetTabState hidden: %v", err)
	}
	if !snap.Online || snap.TabState != ProctorTabHidden || snap.TabHiddenCount != 1 {
		t.Fatalf("after tab_hidden = %+v", snap)
	}
	snap, err = store.SetTabState(t.Context(), attemptA, conn2, "tab_visible", t0.Add(40*time.Millisecond))
	if err != nil {
		t.Fatalf("SetTabState visible: %v", err)
	}
	if !snap.Online || snap.TabState != ProctorTabVisible || snap.TabHiddenCount != 1 {
		t.Fatalf("after tab_visible = %+v", snap)
	}

	// Touch renews lease and updates last_seen_at.
	tTouch := t0.Add(50 * time.Millisecond)
	snap, err = store.Touch(t.Context(), attemptA, conn2, tTouch)
	if err != nil {
		t.Fatalf("Touch: %v", err)
	}
	if !snap.Online || snap.LastSeenAt == nil || !snap.LastSeenAt.Equal(tTouch) {
		t.Fatalf("after Touch = %+v, want last_seen_at=%s", snap, tTouch)
	}

	// Disconnecting last tab transitions to offline and increments disconnect_count.
	snap, err = store.MarkDisconnected(t.Context(), attemptA, conn2, t0.Add(60*time.Millisecond))
	if err != nil {
		t.Fatalf("MarkDisconnected conn2: %v", err)
	}
	if snap.Online || snap.DisconnectCount != 1 {
		t.Fatalf("after last tab disconnected = %+v, want offline & disconnect_count=1", snap)
	}

	// Simulate pod crash on attemptB: connect at t0, read after connTTL -> offline automatically!
	if _, err = store.MarkConnected(t.Context(), attemptB, conn1, t0); err != nil {
		t.Fatalf("MarkConnected attemptB: %v", err)
	}
	many, err := store.GetMany(t.Context(), []uuid.UUID{attemptA, attemptB}, t0.Add(100*time.Millisecond))
	if err != nil {
		t.Fatalf("GetMany active: %v", err)
	}
	if many[attemptA].Online || !many[attemptB].Online {
		t.Fatalf("GetMany active = A:%+v B:%+v, want A offline & B online", many[attemptA], many[attemptB])
	}

	expired, err := store.GetMany(t.Context(), []uuid.UUID{attemptA, attemptB}, t0.Add(500*time.Millisecond))
	if err != nil {
		t.Fatalf("GetMany expired: %v", err)
	}
	if expired[attemptB].Online {
		t.Fatalf("attemptB still online after lease expiry: %+v", expired[attemptB])
	}
}
