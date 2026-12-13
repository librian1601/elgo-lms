package system

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

type fakeStorageHealth struct {
	check func(context.Context) error
}

func (f fakeStorageHealth) HealthCheck(ctx context.Context) error { return f.check(ctx) }

func TestProbesHealthzReadyzAndDraining(t *testing.T) {
	t.Parallel()

	p := NewProbes("setup", "node-1", slog.New(slog.DiscardHandler))

	// /healthz always returns 200 even in Setup Mode without touching DB/Redis.
	rec := httptest.NewRecorder()
	p.ServeHealthz(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, HealthzPath, nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"alive"`) {
		t.Fatalf("/healthz setup = %d %s", rec.Code, rec.Body.String())
	}

	// /readyz returns 503 in Setup Mode.
	rec = httptest.NewRecorder()
	p.ServeReadyz(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, ReadyzPath, nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"status":"setup_required"`) {
		t.Fatalf("/readyz setup = %d %s", rec.Code, rec.Body.String())
	}

	// Live Mode with healthy dependencies returns 200 ready.
	ok := func(context.Context) error { return nil }
	fail := func(context.Context) error { return errors.New("boom") }
	p.SetLive("node-1", fakeDatabase{ok}, fakeRedis{ok}, fakeStorageHealth{ok})

	rec = httptest.NewRecorder()
	p.ServeReadyz(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, ReadyzPath, nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ready"`) {
		t.Fatalf("/readyz healthy = %d %s", rec.Code, rec.Body.String())
	}

	// Storage failure causes /readyz 503 while /healthz remains 200.
	p.SetLive("node-1", fakeDatabase{ok}, fakeRedis{ok}, fakeStorageHealth{fail})
	rec = httptest.NewRecorder()
	p.ServeReadyz(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, ReadyzPath, nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"storage":"down"`) {
		t.Fatalf("/readyz storage down = %d %s", rec.Code, rec.Body.String())
	}

	// /healthz must never invoke failing dependencies.
	called := false
	p.SetLive("node-1",
		fakeDatabase{func(context.Context) error { called = true; return errors.New("should not run") }},
		fakeRedis{func(context.Context) error { called = true; return errors.New("should not run") }},
		fakeStorageHealth{func(context.Context) error { called = true; return errors.New("should not run") }},
	)
	rec = httptest.NewRecorder()
	p.ServeHealthz(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, HealthzPath, nil))
	if rec.Code != http.StatusOK || called {
		t.Fatalf("/healthz touched dependencies (code=%d, called=%v)", rec.Code, called)
	}

	// Once MarkDraining runs, /readyz flips immediately to 503 without calling dependencies.
	p.MarkDraining()
	rec = httptest.NewRecorder()
	p.ServeReadyz(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, ReadyzPath, nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"status":"draining"`) || called {
		t.Fatalf("/readyz draining = %d %s (called=%v)", rec.Code, rec.Body.String(), called)
	}
}

func TestMetricsExpositionAndTokenAuth(t *testing.T) {
	t.Parallel()

	m := NewMetrics(MetricsOptions{
		Version: "v1.6.0",
		Commit:  "abc1234",
		Token:   "secret-scrape-token",
	})
	m.BindLive(
		func() bool { return true },
		func() realtime.ConnectionStats {
			return realtime.ConnectionStats{Total: 15, Quiz: 10, Forum: 3, Proctor: 2}
		},
		func() (bool, bool) { return true, true },
	)

	// Record one HTTP request via middleware.
	mw := m.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	mw.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/test", nil))

	// Missing / wrong token -> 401.
	unauth := httptest.NewRecorder()
	m.ServeHTTP(unauth, httptest.NewRequestWithContext(t.Context(), http.MethodGet, MetricsPath, nil))
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("metrics without token = %d, want 401", unauth.Code)
	}

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, MetricsPath, nil)
	req.Header.Set("Authorization", "Bearer secret-scrape-token")
	rec := httptest.NewRecorder()
	m.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics with token = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`elgo_build_info{version="v1.6.0",commit="abc1234"} 1`,
		`elgo_node_ready 1`,
		`elgo_websocket_connections{namespace="quiz"} 10`,
		`elgo_websocket_connections{namespace="forum"} 3`,
		`elgo_websocket_connections{namespace="proctor"} 2`,
		`elgo_websocket_connections_total 15`,
		`elgo_worker_enabled 1`,
		`elgo_worker_running 1`,
		`elgo_http_requests_total{method="POST",status_class="2xx"} 1`,
		`go_goroutines `,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics output missing %q:\n%s", want, body)
		}
	}
}

func openSystemTestRedis(t *testing.T) *redis.Client {
	t.Helper()
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6379"
	}
	dbIndex := 14
	if raw := os.Getenv("TEST_REDIS_DB"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			t.Fatalf("invalid TEST_REDIS_DB=%q", raw)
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
	client := redis.New(redis.Options{Addr: addr, Password: os.Getenv("REDIS_PASSWORD"), DB: dbIndex})
	if err := client.HealthCheck(t.Context()); err != nil {
		if closeErr := client.Close(); closeErr != nil {
			t.Logf("close redis: %v", closeErr)
		}
		t.Skipf("redis unavailable at %s: %v", addr, err)
	}
	t.Cleanup(func() {
		if closeErr := client.Close(); closeErr != nil {
			t.Errorf("close redis: %v", closeErr)
		}
	})
	return client
}

func TestClusterHeartbeatLifecycleAndHAChecks(t *testing.T) {
	t.Parallel()

	client := openSystemTestRedis(t)
	prefix := "elgo:test:syscluster:" + strconv.FormatInt(time.Now().UnixNano(), 10) + ":"

	nodeA := NewCluster(ClusterOptions{
		Redis:             client,
		KeyPrefix:         prefix,
		HeartbeatInterval: 100 * time.Millisecond,
		HeartbeatTTL:      5 * time.Second,
		NodeID:            "pod-a",
		PodName:           "pod-a",
		PodNamespace:      "elgo-prod",
		Version:           "v1.6.0",
		Runtime:           generated.Kubernetes,
		StorageDriver:     storage.DriverS3,
		TrustedProxyCount: 2,
		HasConfigFile:     false,
		WSStats: func() realtime.ConnectionStats {
			return realtime.ConnectionStats{Total: 7, Quiz: 5, Forum: 1, Proctor: 1}
		},
		BrokerReady:  func() bool { return true },
		WorkerStatus: func() (bool, bool) { return true, true },
	})
	nodeB := NewCluster(ClusterOptions{
		Redis:             client,
		KeyPrefix:         prefix,
		HeartbeatInterval: 100 * time.Millisecond,
		HeartbeatTTL:      5 * time.Second,
		NodeID:            "pod-b",
		Version:           "v1.6.0",
		Runtime:           generated.BareMetal,
		StorageDriver:     storage.DriverLocal,
		TrustedProxyCount: 0,
		HasConfigFile:     true,
		WSStats:           func() realtime.ConnectionStats { return realtime.ConnectionStats{Total: 2, Quiz: 2} },
		BrokerReady:       func() bool { return true },
		WorkerStatus:      func() (bool, bool) { return false, false },
	})

	nodeA.Start(t.Context())
	nodeB.Start(t.Context())
	t.Cleanup(func() {
		if err := nodeA.Close(context.Background()); err != nil {
			t.Errorf("close nodeA: %v", err)
		}
		if err := nodeB.Close(context.Background()); err != nil {
			t.Errorf("close nodeB: %v", err)
		}
	})

	statusA, err := nodeA.Status(t.Context())
	if err != nil {
		t.Fatalf("nodeA.Status: %v", err)
	}
	if statusA.ServingNodeId != "pod-a" || statusA.Runtime != generated.Kubernetes || len(statusA.Nodes) != 2 {
		t.Fatalf("statusA = %+v", statusA)
	}
	// Serving node is sorted first; verify HA checks all pass on S3 + trusted proxies + env-only.
	if statusA.Nodes[0].NodeId != "pod-a" || statusA.Nodes[0].WsConnections.Quiz != 5 || statusA.Nodes[1].NodeId != "pod-b" {
		t.Errorf("nodes = %+v", statusA.Nodes)
	}
	for _, check := range statusA.HaChecks {
		if check.Status != generated.Pass {
			t.Errorf("nodeA check %s = %s (%s), want pass", check.Key, check.Status, check.Detail)
		}
	}

	// Verify warnings on nodeB (local storage, 0 trusted proxies, disabled worker, elgo.yaml).
	statusB, err := nodeB.Status(t.Context())
	if err != nil {
		t.Fatalf("nodeB.Status: %v", err)
	}
	checkByKey := map[generated.ClusterHACheckKey]generated.ClusterCheckStatus{}
	for _, check := range statusB.HaChecks {
		checkByKey[check.Key] = check.Status
	}
	for _, key := range []generated.ClusterHACheckKey{
		generated.StorageDriver, generated.TrustedProxies, generated.BackgroundWorker, generated.ConfigSource,
	} {
		if checkByKey[key] != generated.Warn {
			t.Errorf("nodeB check %s = %s, want warn", key, checkByKey[key])
		}
	}

	// Mark nodeA draining and verify nodeB observes pod-a as draining.
	nodeA.MarkDraining(t.Context())
	statusAfterDrain, err := nodeB.Status(t.Context())
	if err != nil {
		t.Fatalf("nodeB.Status after drain: %v", err)
	}
	raw, err := json.Marshal(statusAfterDrain.Nodes)
	if err != nil {
		t.Fatalf("marshal nodes: %v", err)
	}
	if !strings.Contains(string(raw), `"node_id":"pod-a"`) || !strings.Contains(string(raw), `"status":"draining"`) {
		t.Errorf("expected pod-a draining in %s", raw)
	}

	// Close nodeA -> heartbeat deleted from Redis immediately.
	if err = nodeA.Close(t.Context()); err != nil {
		t.Fatalf("nodeA.Close: %v", err)
	}
	statusAfterClose, err := nodeB.Status(t.Context())
	if err != nil {
		t.Fatalf("nodeB.Status after close: %v", err)
	}
	if len(statusAfterClose.Nodes) != 1 || statusAfterClose.Nodes[0].NodeId != "pod-b" {
		t.Errorf("after nodeA close, nodes = %+v, want only pod-b", statusAfterClose.Nodes)
	}
}
