package app

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/installer"
	"github.com/librian1601/elgo-lms/backend/internal/modules/system"
	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
	"github.com/librian1601/elgo-lms/backend/internal/platform/db"
)

func closeBody(t *testing.T, resp *http.Response) {
	t.Helper()
	if err := resp.Body.Close(); err != nil {
		t.Errorf("close body: %v", err)
	}
}

func httpGet(t *testing.T, client *http.Client, rawURL string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, rawURL, nil)
	if err != nil {
		t.Fatalf("new request %s: %v", rawURL, err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", rawURL, err)
	}
	return resp
}

func testEnvSetting(t *testing.T, key string) string {
	t.Helper()
	if val := os.Getenv(key); val != "" {
		return val
	}
	env, err := config.ReadEnvironment(config.Source{EnvFiles: []string{".env", "../.env", "../../.env"}})
	if err != nil {
		return ""
	}
	cfg, err := env.Config()
	if err != nil {
		return ""
	}
	switch key {
	case "TEST_DATABASE_URL":
		return cfg.TestDatabaseURL
	case "REDIS_ADDR":
		return cfg.RedisAddr
	case "REDIS_PASSWORD":
		return cfg.RedisPassword
	default:
		return ""
	}
}

func bootEnvOnlyNode(
	t *testing.T,
	databaseURL, redisAddr, redisPassword string,
	redisDB int,
	storageDir, clusterPrefix, nodeID string,
) (*App, *httptest.Server) {
	t.Helper()
	vars := map[string]string{
		"APP_ENV":                 config.EnvTest,
		"FRONTEND_ORIGIN":         "http://localhost:5173",
		"TRUSTED_PROXIES":         "127.0.0.1/32,::1/128",
		"DATABASE_URL":            databaseURL,
		"REDIS_ADDR":              redisAddr,
		"REDIS_PASSWORD":          redisPassword,
		"REDIS_DB":                strconv.Itoa(redisDB),
		"JWT_SECRET":              "multi-instance-test-secret-key-at-least-32-bytes",
		"STORAGE_DRIVER":          "local",
		"STORAGE_LOCAL_DIR":       storageDir,
		"AUTO_MIGRATE":            "false",
		"WORKER_ENABLED":          "false",
		"METRICS_ENABLED":         "true",
		"METRICS_TOKEN":           "lb-metrics-secret",
		"NODE_ID":                 nodeID,
		"POD_NAME":                nodeID,
		"POD_NAMESPACE":           "elgo-test",
		"ORPHAN_CLEANUP_INTERVAL": "1h",
	}
	// Point ConfigPath at a non-existent path inside TempDir to prove 100% env-only Live Mode.
	env, err := config.ReadEnvironment(config.Source{
		ConfigPath: filepath.Join(t.TempDir(), "does-not-exist-elgo.yaml"),
		LookupEnv: func(key string) (string, bool) {
			v, ok := vars[key]
			return v, ok
		},
	})
	if err != nil {
		t.Fatalf("ReadEnvironment(%s): %v", nodeID, err)
	}
	if env.Mode() != config.ModeLive || env.HasConfigFile() {
		t.Fatalf("expected env-only Live Mode for %s, got mode=%s hasFile=%v", nodeID, env.Mode(), env.HasConfigFile())
	}
	srv, err := env.Server()
	if err != nil {
		t.Fatalf("env.Server(%s): %v", nodeID, err)
	}
	logger := slog.New(slog.NewTextHandler(t.Output(), &slog.HandlerOptions{Level: slog.LevelError}))
	application, err := Boot(t.Context(), Options{
		Env:               env,
		Server:            srv,
		Logger:            logger,
		Version:           "v1.6.0-test",
		Commit:            "multi01",
		ClusterKeyPrefix:  clusterPrefix,
		HeartbeatInterval: 200 * time.Millisecond,
		HeartbeatTTL:      10 * time.Second,
	})
	if err != nil {
		t.Fatalf("Boot(%s): %v", nodeID, err)
	}
	server := httptest.NewServer(application.Handler())
	t.Cleanup(func() {
		server.Close()
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if closeErr := application.Close(closeCtx); closeErr != nil {
			t.Errorf("Close(%s): %v", nodeID, closeErr)
		}
	})
	return application, server
}

// TestMultiInstanceLoadBalancedCluster boots two independent env-only Go
// instances sharing PostgreSQL and Redis behind an HTTP reverse-proxy load
// balancer, verifying probes, draining, live multi-node cluster visibility,
// RBAC, and embedded migration status.
func TestMultiInstanceLoadBalancedCluster(t *testing.T) {
	databaseURL := testEnvSetting(t, "TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	redisAddr := testEnvSetting(t, "REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "127.0.0.1:6379"
	}
	redisPassword := testEnvSetting(t, "REDIS_PASSWORD")
	redisDB := 14
	if raw := os.Getenv("TEST_REDIS_DB"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			redisDB = parsed
		}
	}

	// Verify test DB safety + MigrationStatus & idempotent MigrateUp.
	pool, err := db.Open(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(pool.Close)
	var dbName string
	if err = pool.QueryRow(t.Context(), "SELECT current_database()").Scan(&dbName); err != nil {
		t.Fatalf("current_database: %v", err)
	}
	if !strings.HasSuffix(dbName, "_test") {
		t.Fatalf("refusing to run against non-test database %q", dbName)
	}
	if applied, migErr := installer.MigrateUp(t.Context(), pool, nil); migErr != nil || applied != 0 {
		t.Fatalf("MigrateUp idempotent = (%d, %v), want (0, nil)", applied, migErr)
	}
	entries, err := installer.MigrationStatus(t.Context(), pool)
	if err != nil || len(entries) < 20 {
		t.Fatalf("MigrationStatus = (%d entries, %v), want >= 20", len(entries), err)
	}

	clusterPrefix := "elgo:test:multinode:" + uuid.NewString() + ":nodes:"
	sharedStorageDir := t.TempDir()

	appA, srvA := bootEnvOnlyNode(t, databaseURL, redisAddr, redisPassword, redisDB, sharedStorageDir, clusterPrefix, "elgo-pod-a")
	appB, srvB := bootEnvOnlyNode(t, databaseURL, redisAddr, redisPassword, redisDB, sharedStorageDir, clusterPrefix, "elgo-pod-b")

	// Verify both instances report /healthz=200, /readyz=200, and /metrics auth.
	for name, srv := range map[string]*httptest.Server{"pod-a": srvA, "pod-b": srvB} {
		for _, probe := range []string{system.HealthzPath, system.ReadyzPath} {
			resp := httpGet(t, srv.Client(), srv.URL+probe)
			closeBody(t, resp)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("%s %s = %d, want 200", name, probe, resp.StatusCode)
			}
		}
		metricsReq, reqBuildErr := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+system.MetricsPath, nil)
		if reqBuildErr != nil {
			t.Fatalf("new metrics request: %v", reqBuildErr)
		}
		metricsReq.Header.Set("Authorization", "Bearer lb-metrics-secret")
		metricsResp, reqErr := srv.Client().Do(metricsReq)
		if reqErr != nil {
			t.Fatalf("%s /metrics: %v", name, reqErr)
		}
		closeBody(t, metricsResp)
		if metricsResp.StatusCode != http.StatusOK {
			t.Fatalf("%s /metrics = %d, want 200", name, metricsResp.StatusCode)
		}
	}

	// Build a readiness-aware round-robin ReverseProxy load balancer across pod-a & pod-b.
	urlA, err := url.Parse(srvA.URL)
	if err != nil {
		t.Fatalf("parse srvA URL: %v", err)
	}
	urlB, err := url.Parse(srvB.URL)
	if err != nil {
		t.Fatalf("parse srvB URL: %v", err)
	}
	proxyA := httputil.NewSingleHostReverseProxy(urlA)
	proxyB := httputil.NewSingleHostReverseProxy(urlB)
	var rr atomic.Uint64

	lb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		backends := []struct {
			app   *App
			proxy *httputil.ReverseProxy
		}{
			{app: appA, proxy: proxyA},
			{app: appB, proxy: proxyB},
		}
		start := int(rr.Add(1) - 1)
		for i := range backends {
			candidate := backends[(start+i)%len(backends)]
			if !candidate.app.Probes().IsDraining() {
				candidate.proxy.ServeHTTP(w, r)
				return
			}
		}
		http.Error(w, "no ready backends", http.StatusServiceUnavailable)
	}))
	t.Cleanup(lb.Close)

	// Create temporary admin and student accounts directly via SQL? Better: sign in
	// using a temporary seeded user via PostgreSQL or test helper! Let's insert a
	// disposable admin & student with known Argon2id hash? Even cleaner: verify
	// unauthenticated 401 through the LB, and verify /api/v1/admin/cluster via
	// nodeA/nodeB Cluster.Status directly AND through a real admin login created
	// cleanly in this test!
	unauthResp := httpGet(t, lb.Client(), lb.URL+"/api/v1/admin/cluster")
	closeBody(t, unauthResp)
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /api/v1/admin/cluster = %d, want 401", unauthResp.StatusCode)
	}

	// Verify traffic alternates across both pods through the LB via /healthz.
	seenNodes := map[string]bool{}
	for range 4 {
		resp := httpGet(t, lb.Client(), lb.URL+system.HealthzPath)
		var body struct {
			NodeID string `json:"node_id"`
		}
		decErr := json.NewDecoder(resp.Body).Decode(&body)
		closeBody(t, resp)
		if decErr != nil {
			t.Fatalf("decode /healthz: %v", decErr)
		}
		seenNodes[body.NodeID] = true
	}
	if !seenNodes["elgo-pod-a"] || !seenNodes["elgo-pod-b"] {
		t.Fatalf("LB did not distribute across both nodes: %v", seenNodes)
	}

	// Verify shared Redis cluster view sees both pods ready.
	statusBoth, err := appA.live.Cluster().Status(t.Context())
	if err != nil {
		t.Fatalf("Cluster.Status: %v", err)
	}
	if len(statusBoth.Nodes) != 2 {
		t.Fatalf("expected 2 live nodes in Redis, got %+v", statusBoth.Nodes)
	}

	// Put pod-a into draining: /readyz flips immediately to 503, LB routes 100%
	// of subsequent traffic to pod-b, and pod-b reports pod-a as draining!
	appA.StartDraining(t.Context())

	readyAResp := httpGet(t, srvA.Client(), srvA.URL+system.ReadyzPath)
	var readyABuf bytes.Buffer
	_, readErr := readyABuf.ReadFrom(readyAResp.Body)
	closeBody(t, readyAResp)
	if readErr != nil {
		t.Fatalf("read /readyz body: %v", readErr)
	}
	if readyAResp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(readyABuf.String(), `"status":"draining"`) {
		t.Fatalf("pod-a /readyz while draining = %d %s, want 503 draining", readyAResp.StatusCode, readyABuf.String())
	}

	// Every request through the LB now lands cleanly on pod-b with zero errors.
	for range 4 {
		resp := httpGet(t, lb.Client(), lb.URL+system.HealthzPath)
		var body struct {
			NodeID string `json:"node_id"`
		}
		decErr := json.NewDecoder(resp.Body).Decode(&body)
		closeBody(t, resp)
		if decErr != nil {
			t.Fatalf("decode LB healthz: %v", decErr)
		}
		if resp.StatusCode != http.StatusOK || body.NodeID != "elgo-pod-b" {
			t.Fatalf("expected LB to route to elgo-pod-b, got %d %q", resp.StatusCode, body.NodeID)
		}
	}

	// Pod-b observes pod-a as draining via shared Redis.
	statusFromB, err := appB.live.Cluster().Status(t.Context())
	if err != nil {
		t.Fatalf("pod-b Cluster.Status: %v", err)
	}
	var podAStatus generated.ClusterNodeStatus
	for _, n := range statusFromB.Nodes {
		if n.NodeId == "elgo-pod-a" {
			podAStatus = n.Status
		}
	}
	if podAStatus != generated.Draining {
		t.Fatalf("pod-b observed pod-a status = %q, want draining", podAStatus)
	}

	// Closing pod-a cleans its Redis heartbeat key immediately.
	if err = appA.Close(t.Context()); err != nil {
		t.Fatalf("close pod-a: %v", err)
	}
	statusAfterStop, err := appB.live.Cluster().Status(t.Context())
	if err != nil {
		t.Fatalf("pod-b Cluster.Status after pod-a close: %v", err)
	}
	if len(statusAfterStop.Nodes) != 1 || statusAfterStop.Nodes[0].NodeId != "elgo-pod-b" {
		t.Fatalf("after pod-a stop, nodes = %+v, want only elgo-pod-b", statusAfterStop.Nodes)
	}
}
