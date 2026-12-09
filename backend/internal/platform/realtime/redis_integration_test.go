package realtime

// These tests need the Redis of local development (REDIS_ADDR); they are skipped
// when none is reachable. They use database TEST_REDIS_DB (14 by default), never
// the REDIS_DB of development.

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
)

func redisOptions(t *testing.T) redis.Options {
	t.Helper()
	opts := redis.Options{Addr: os.Getenv("REDIS_ADDR"), Password: os.Getenv("REDIS_PASSWORD")}
	if opts.Addr == "" {
		opts.Addr = "127.0.0.1:6379"
	}
	opts.DB = redisDBSetting(t, "TEST_REDIS_DB", defaultTestRedisDB)
	// An unset REDIS_DB means database 0 to the server.
	if opts.DB == redisDBSetting(t, "REDIS_DB", 0) {
		t.Fatalf("TEST_REDIS_DB=%d is the Redis database of development (REDIS_DB); choose another one", opts.DB)
	}
	return opts
}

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

// openRedis returns a client that outlives the hubs created after it.
func openRedis(t *testing.T, opts redis.Options) *redis.Client {
	t.Helper()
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

func TestRedisForceSubmitAcrossInstances(t *testing.T) {
	t.Parallel()
	opts := redisOptions(t)
	clientA, clientB := openRedis(t, opts), openRedis(t, opts)
	a := startServer(t, NewRedisBroker(clientA, discard), Options{}, nil)
	b := startServer(t, NewRedisBroker(clientB, discard), Options{}, nil)

	attemptID := uuid.New()
	room := AttemptRoom(attemptID)
	conn := b.connect(t, uuid.New(), room)

	if err := a.hub.ForceSubmit(t.Context(), room, attemptID, ReasonInstructor); err != nil {
		t.Fatalf("ForceSubmit: %v", err)
	}
	msg := expect(t, conn, TypeForceSubmit)
	got := payload[ForceSubmitPayload](t, msg)
	if msg.Room != room || got.AttemptID != attemptID || got.Reason != ReasonInstructor {
		t.Errorf("force submit = %s %+v", msg.Room, got)
	}
}

// proxy forwards to Redis and can cut every connection, to simulate an outage.
type proxy struct {
	listener net.Listener
	target   string

	mu    sync.Mutex
	down  bool
	conns []net.Conn
	wg    sync.WaitGroup
}

func startProxy(t *testing.T, target string) *proxy {
	t.Helper()
	var config net.ListenConfig
	listener, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	p := &proxy{listener: listener, target: target}
	p.wg.Go(p.accept)
	t.Cleanup(func() {
		if err := listener.Close(); err != nil {
			t.Errorf("close proxy: %v", err)
		}
		p.setDown(true)
		p.wg.Wait()
	})
	return p
}

func (p *proxy) accept() {
	for {
		in, err := p.listener.Accept()
		if err != nil {
			return
		}
		var dialer net.Dialer
		out, err := dialer.DialContext(context.Background(), "tcp", p.target)
		p.mu.Lock()
		if err != nil || p.down {
			closeAll(in, out)
		} else {
			p.conns = append(p.conns, in, out)
			p.wg.Go(func() { pipe(in, out) })
			p.wg.Go(func() { pipe(out, in) })
		}
		p.mu.Unlock()
	}
}

func pipe(dst, src net.Conn) {
	// The copy ends with an error whenever the proxy cuts the connection.
	if _, err := io.Copy(dst, src); err != nil && !errors.Is(err, net.ErrClosed) {
		discard.Debug("proxy copy", "error", err)
	}
	closeAll(dst, src)
}

func closeAll(conns ...net.Conn) {
	for _, conn := range conns {
		if conn == nil {
			continue
		}
		if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			discard.Debug("proxy close", "error", err)
		}
	}
}

// setDown cuts the open connections and refuses new ones until called again.
func (p *proxy) setDown(down bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.down = down
	if down {
		closeAll(p.conns...)
		p.conns = nil
	}
}

func TestRedisSubscriptionRecovers(t *testing.T) {
	t.Parallel()
	opts := redisOptions(t)
	direct := openRedis(t, opts)
	outage := startProxy(t, opts.Addr)
	proxied := opts
	proxied.Addr = outage.listener.Addr().String()

	subscriber := startServer(t, NewRedisBroker(openRedis(t, proxied), discard), Options{}, nil)
	publisher := startServer(t, NewRedisBroker(direct, discard), Options{}, nil)
	room := QuizRoom(uuid.New())
	conn := subscriber.connect(t, uuid.New(), room)

	publish(t, publisher.hub, room, "before")
	expectText(t, conn, "before")

	outage.setDown(true)
	time.Sleep(500 * time.Millisecond)
	outage.setDown(false)

	// Delivery is at most once, so keep publishing until one gets through.
	received := make(chan error, 1)
	go func() {
		_, err := read(conn)
		received <- err
	}()
	for {
		publish(t, publisher.hub, room, "after")
		select {
		case err := <-received:
			if err != nil {
				t.Fatalf("no delivery after the outage: %v", err)
			}
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// Needs no Redis: closing must not wait for a broker that cannot connect.
func TestRedisBrokerStopsWhileUnreachable(t *testing.T) {
	t.Parallel()
	client := redis.New(redis.Options{Addr: "127.0.0.1:1"})
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close redis: %v", err)
		}
	})
	hub := NewHub(NewRedisBroker(client, discard), discard, Options{})
	time.Sleep(300 * time.Millisecond)

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := hub.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestRedisTicketsAreSingleUse(t *testing.T) {
	t.Parallel()
	client := openRedis(t, redisOptions(t))
	store := NewRedisTicketStore(client)
	userID := uuid.New()

	ticket, err := store.Issue(t.Context(), userID)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if ttl, ttlErr := client.TTL(t.Context(), ticketKey(ticket)).Result(); ttlErr != nil || ttl <= 0 || ttl > TicketTTL {
		t.Errorf("ttl = %s, %v", ttl, ttlErr)
	}

	// Concurrent handshakes with one ticket: exactly one wins.
	results := make(chan error, 10)
	for range cap(results) {
		go func() {
			got, err := store.Redeem(t.Context(), ticket)
			if err == nil && got != userID {
				err = errors.New("wrong user")
			}
			results <- err
		}()
	}
	won := 0
	for range cap(results) {
		switch err := <-results; {
		case err == nil:
			won++
		case !errors.Is(err, apperr.ErrUnauthorized):
			t.Errorf("Redeem: %v", err)
		}
	}
	if won != 1 {
		t.Errorf("%d redemptions succeeded, want 1", won)
	}
}
