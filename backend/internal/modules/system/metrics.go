package system

import (
	"crypto/subtle"
	"fmt"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
)

type httpMetricKey struct {
	method      string
	statusClass string
}

// Metrics collects lightweight in-process HTTP, WebSocket, worker, and Go
// runtime metrics and serves them in Prometheus text exposition format (0.0.4)
// without requiring third-party metric registries.
type Metrics struct {
	version   string
	commit    string
	token     string
	startedAt time.Time
	now       func() time.Time

	mu           sync.RWMutex
	isReady      func() bool
	wsStats      func() realtime.ConnectionStats
	workerStatus func() (enabled bool, running bool)

	reqMu       sync.Mutex
	reqCounts   map[httpMetricKey]uint64
	durSumNanos atomic.Int64
	durCount    atomic.Uint64
}

// MetricsOptions configures a Metrics collector.
type MetricsOptions struct {
	Version string
	Commit  string
	Token   string
}

// NewMetrics creates a Metrics collector.
func NewMetrics(opts MetricsOptions) *Metrics {
	version := strings.TrimSpace(opts.Version)
	if version == "" {
		version = "dev"
	}
	commit := strings.TrimSpace(opts.Commit)
	if commit == "" {
		commit = "none"
	}
	return &Metrics{
		version:   version,
		commit:    commit,
		token:     strings.TrimSpace(opts.Token),
		startedAt: time.Now().UTC(),
		now:       time.Now,
		reqCounts: make(map[httpMetricKey]uint64),
	}
}

// BindLive wires live runtime callbacks once Live Mode activates.
func (m *Metrics) BindLive(
	isReady func() bool,
	wsStats func() realtime.ConnectionStats,
	workerStatus func() (enabled bool, running bool),
) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.isReady = isReady
	m.wsStats = wsStats
	m.workerStatus = workerStatus
}

// Middleware records HTTP request counts and latencies cleanly.
func (m *Metrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == HealthzPath || r.URL.Path == ReadyzPath || r.URL.Path == MetricsPath {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		status := ww.Status()
		if status == 0 {
			status = http.StatusOK
		}
		m.recordHTTP(r.Method, status, time.Since(start))
	})
}

func (m *Metrics) recordHTTP(method string, status int, dur time.Duration) {
	class := fmt.Sprintf("%dxx", status/100)
	key := httpMetricKey{method: normalizeMetricMethod(method), statusClass: class}
	m.reqMu.Lock()
	m.reqCounts[key]++
	m.reqMu.Unlock()
	m.durSumNanos.Add(dur.Nanoseconds())
	m.durCount.Add(1)
}

func normalizeMetricMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return method
	default:
		return "OTHER"
	}
}

// ServeHTTP exposes Prometheus text format 0.0.4 on GET /metrics.
func (m *Metrics) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	if m.token != "" && !m.authorized(r.Header.Get("Authorization")) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="metrics"`)
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}

	m.mu.RLock()
	isReady := m.isReady
	wsStatsFn := m.wsStats
	workerFn := m.workerStatus
	m.mu.RUnlock()

	readyVal := 0
	if isReady != nil && isReady() {
		readyVal = 1
	}
	var ws realtime.ConnectionStats
	if wsStatsFn != nil {
		ws = wsStatsFn()
	}
	workerEnabled, workerRunning := 0, 0
	if workerFn != nil {
		en, run := workerFn()
		if en {
			workerEnabled = 1
		}
		if run {
			workerRunning = 1
		}
	}

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	uptime := max(m.now().UTC().Sub(m.startedAt).Seconds(), 0)

	m.reqMu.Lock()
	keys := make([]httpMetricKey, 0, len(m.reqCounts))
	counts := make(map[httpMetricKey]uint64, len(m.reqCounts))
	for k, v := range m.reqCounts {
		keys = append(keys, k)
		counts[k] = v
	}
	m.reqMu.Unlock()
	slices.SortFunc(keys, func(a, b httpMetricKey) int {
		if cmp := strings.Compare(a.method, b.method); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.statusClass, b.statusClass)
	})

	var b strings.Builder
	fmt.Fprintf(&b, "# HELP elgo_build_info Build version metadata for elgo-lms.\n")
	fmt.Fprintf(&b, "# TYPE elgo_build_info gauge\n")
	fmt.Fprintf(&b, "elgo_build_info{version=%q,commit=%q} 1\n", m.version, m.commit)

	fmt.Fprintf(&b, "# HELP elgo_node_ready Whether this node is ready to receive traffic (1=ready, 0=not ready or draining).\n")
	fmt.Fprintf(&b, "# TYPE elgo_node_ready gauge\n")
	fmt.Fprintf(&b, "elgo_node_ready %d\n", readyVal)

	fmt.Fprintf(&b, "# HELP elgo_uptime_seconds Process uptime in seconds.\n")
	fmt.Fprintf(&b, "# TYPE elgo_uptime_seconds gauge\n")
	fmt.Fprintf(&b, "elgo_uptime_seconds %.3f\n", uptime)

	fmt.Fprintf(&b, "# HELP elgo_websocket_connections Active WebSocket connections by channel namespace.\n")
	fmt.Fprintf(&b, "# TYPE elgo_websocket_connections gauge\n")
	fmt.Fprintf(&b, "elgo_websocket_connections{namespace=\"quiz\"} %d\n", ws.Quiz)
	fmt.Fprintf(&b, "elgo_websocket_connections{namespace=\"forum\"} %d\n", ws.Forum)
	fmt.Fprintf(&b, "elgo_websocket_connections{namespace=\"proctor\"} %d\n", ws.Proctor)

	fmt.Fprintf(&b, "# HELP elgo_websocket_connections_total Total active WebSocket connections on this instance.\n")
	fmt.Fprintf(&b, "# TYPE elgo_websocket_connections_total gauge\n")
	fmt.Fprintf(&b, "elgo_websocket_connections_total %d\n", ws.Total)

	fmt.Fprintf(&b, "# HELP elgo_worker_enabled Whether the Redis Streams background worker is enabled on this node.\n")
	fmt.Fprintf(&b, "# TYPE elgo_worker_enabled gauge\n")
	fmt.Fprintf(&b, "elgo_worker_enabled %d\n", workerEnabled)

	fmt.Fprintf(&b, "# HELP elgo_worker_running Whether the Redis Streams background worker is actively consuming jobs.\n")
	fmt.Fprintf(&b, "# TYPE elgo_worker_running gauge\n")
	fmt.Fprintf(&b, "elgo_worker_running %d\n", workerRunning)

	fmt.Fprintf(&b, "# HELP elgo_http_requests_total Total HTTP requests handled by method and status class.\n")
	fmt.Fprintf(&b, "# TYPE elgo_http_requests_total counter\n")
	for _, k := range keys {
		fmt.Fprintf(&b, "elgo_http_requests_total{method=%q,status_class=%q} %d\n", k.method, k.statusClass, counts[k])
	}

	fmt.Fprintf(&b, "# HELP elgo_http_request_duration_seconds_sum Cumulative HTTP request duration in seconds.\n")
	fmt.Fprintf(&b, "# TYPE elgo_http_request_duration_seconds_sum counter\n")
	fmt.Fprintf(&b, "elgo_http_request_duration_seconds_sum %.6f\n", float64(m.durSumNanos.Load())/1e9)

	fmt.Fprintf(&b, "# HELP elgo_http_request_duration_seconds_count Total HTTP requests measured for duration.\n")
	fmt.Fprintf(&b, "# TYPE elgo_http_request_duration_seconds_count counter\n")
	fmt.Fprintf(&b, "elgo_http_request_duration_seconds_count %d\n", m.durCount.Load())

	fmt.Fprintf(&b, "# HELP go_goroutines Number of goroutines that currently exist.\n")
	fmt.Fprintf(&b, "# TYPE go_goroutines gauge\n")
	fmt.Fprintf(&b, "go_goroutines %d\n", runtime.NumGoroutine())

	fmt.Fprintf(&b, "# HELP go_memstats_alloc_bytes Number of bytes allocated and still in use.\n")
	fmt.Fprintf(&b, "# TYPE go_memstats_alloc_bytes gauge\n")
	fmt.Fprintf(&b, "go_memstats_alloc_bytes %d\n", mem.Alloc)

	fmt.Fprintf(&b, "# HELP go_memstats_sys_bytes Number of bytes obtained from system.\n")
	fmt.Fprintf(&b, "# TYPE go_memstats_sys_bytes gauge\n")
	fmt.Fprintf(&b, "go_memstats_sys_bytes %d\n", mem.Sys)

	fmt.Fprintf(&b, "# HELP go_gc_completed_cycles_total Total number of completed GC cycles.\n")
	fmt.Fprintf(&b, "# TYPE go_gc_completed_cycles_total counter\n")
	fmt.Fprintf(&b, "go_gc_completed_cycles_total %d\n", mem.NumGC)

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	if _, err := w.Write([]byte(b.String())); err != nil {
		return
	}
}

func (m *Metrics) authorized(header string) bool {
	scheme, provided, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return false
	}
	provided = strings.TrimSpace(provided)
	if len(provided) != len(m.token) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(m.token)) == 1
}
