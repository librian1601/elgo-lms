package system

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

const (
	// HealthzPath is the lightweight Kubernetes liveness probe endpoint.
	HealthzPath = "/healthz"
	// ReadyzPath is the dependency- and drain-aware Kubernetes readiness probe endpoint.
	ReadyzPath = "/readyz"
	// MetricsPath is the optional Prometheus exposition endpoint.
	MetricsPath = "/metrics"
)

// Probes serves /healthz and /readyz across both Setup Mode and Live Mode, and
// transitions /readyz immediately to 503 Service Unavailable once graceful
// draining begins.
type Probes struct {
	draining atomic.Bool
	logger   *slog.Logger
	timeout  time.Duration
	now      func() time.Time

	mu       sync.RWMutex
	mode     string
	nodeID   string
	database Database
	redis    Redis
	storage  storage.HealthChecker
}

// NewProbes creates a Probes instance initialized in the given mode ("setup" or "live").
func NewProbes(mode, nodeID string, logger *slog.Logger) *Probes {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Probes{
		mode:    mode,
		nodeID:  nodeID,
		logger:  logger,
		timeout: checkTimeout,
		now:     time.Now,
	}
}

// SetLive binds the live dependencies once Live Mode is active.
func (p *Probes) SetLive(nodeID string, database Database, redis Redis, store storage.HealthChecker) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mode = "live"
	if nodeID != "" {
		p.nodeID = nodeID
	}
	p.database = database
	p.redis = redis
	p.storage = store
}

// MarkDraining marks this node as draining so /readyz immediately returns 503
// and load balancers stop routing new traffic here.
func (p *Probes) MarkDraining() {
	p.draining.Store(true)
}

// IsDraining reports whether this node has entered graceful draining.
func (p *Probes) IsDraining() bool {
	return p.draining.Load()
}

type healthzResponse struct {
	Status    string    `json:"status"`
	NodeID    string    `json:"node_id,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

type readyzResponse struct {
	Status    string    `json:"status"`
	Mode      string    `json:"mode"`
	NodeID    string    `json:"node_id,omitempty"`
	Database  string    `json:"database,omitempty"`
	Redis     string    `json:"redis,omitempty"`
	Storage   string    `json:"storage,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

// ServeHealthz handles GET /healthz without touching PostgreSQL, Redis, or
// storage so transient backing-service hiccups never trigger pod restarts.
func (p *Probes) ServeHealthz(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	p.mu.RLock()
	nodeID := p.nodeID
	p.mu.RUnlock()

	p.writeJSON(r.Context(), w, http.StatusOK, healthzResponse{
		Status:    "alive",
		NodeID:    nodeID,
		Timestamp: p.now().UTC(),
	})
}

// ServeReadyz handles GET /readyz:
//   - returns 503 immediately while draining;
//   - returns 503 in Setup Mode (not installed yet);
//   - in Live Mode verifies PostgreSQL, Redis, and Storage concurrently.
func (p *Probes) ServeReadyz(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	p.mu.RLock()
	mode := p.mode
	nodeID := p.nodeID
	database := p.database
	redisClient := p.redis
	store := p.storage
	p.mu.RUnlock()

	ts := p.now().UTC()
	if p.draining.Load() {
		p.writeJSON(r.Context(), w, http.StatusServiceUnavailable, readyzResponse{
			Status:    "draining",
			Mode:      mode,
			NodeID:    nodeID,
			Timestamp: ts,
		})
		return
	}
	if mode != "live" || database == nil || redisClient == nil {
		p.writeJSON(r.Context(), w, http.StatusServiceUnavailable, readyzResponse{
			Status:    "setup_required",
			Mode:      mode,
			NodeID:    nodeID,
			Timestamp: ts,
		})
		return
	}

	reqCtx := r.Context()
	checkCtx, cancel := context.WithTimeout(reqCtx, p.timeout)
	defer cancel()

	dbState, redisState, storageState := "up", "up", "up"
	var wg sync.WaitGroup
	wg.Go(func() {
		if _, err := database.HealthCheck(checkCtx); err != nil {
			dbState = "down"
			p.logger.WarnContext(reqCtx, "readyz database check failed", slog.Any("error", err))
		}
	})
	wg.Go(func() {
		if err := redisClient.HealthCheck(checkCtx); err != nil {
			redisState = "down"
			p.logger.WarnContext(reqCtx, "readyz redis check failed", slog.Any("error", err))
		}
	})
	wg.Go(func() {
		if store != nil {
			if err := store.HealthCheck(checkCtx); err != nil {
				storageState = "down"
				p.logger.WarnContext(reqCtx, "readyz storage check failed", slog.Any("error", err))
			}
		}
	})
	wg.Wait()

	resp := readyzResponse{
		Status:    "ready",
		Mode:      mode,
		NodeID:    nodeID,
		Database:  dbState,
		Redis:     redisState,
		Storage:   storageState,
		Timestamp: ts,
	}
	if dbState != "up" || redisState != "up" || storageState != "up" {
		resp.Status = "not_ready"
		p.writeJSON(r.Context(), w, http.StatusServiceUnavailable, resp)
		return
	}
	p.writeJSON(r.Context(), w, http.StatusOK, resp)
}

func (p *Probes) writeJSON(ctx context.Context, w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		p.logger.WarnContext(ctx, "write probe response", slog.Any("error", err))
	}
}
