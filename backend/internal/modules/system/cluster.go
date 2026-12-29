package system

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

const (
	// DefaultNodeKeyPrefix is the Redis key namespace for live cluster node heartbeats.
	DefaultNodeKeyPrefix = "elgo:cluster:nodes:"
	// DefaultHeartbeatInterval is how frequently each node refreshes its Redis heartbeat.
	DefaultHeartbeatInterval = 10 * time.Second
	// DefaultHeartbeatTTL is the Redis expiration applied to every node heartbeat key.
	DefaultHeartbeatTTL = 30 * time.Second
)

// ResolveNodeID returns a stable, unique node identifier for this process:
// explicit NODE_ID first, then Kubernetes POD_NAME, else hostname + random suffix.
func ResolveNodeID(explicitID, podName string) string {
	if id := strings.TrimSpace(explicitID); id != "" {
		return id
	}
	if pod := strings.TrimSpace(podName); pod != "" {
		return pod
	}
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		host = "elgo-node"
	}
	return host + "-" + uuid.NewString()[:8]
}

// DetectRuntime classifies the current execution environment without calling
// any external CLI or Kubernetes API.
func DetectRuntime() generated.ClusterRuntime {
	if strings.TrimSpace(os.Getenv("KUBERNETES_SERVICE_HOST")) != "" {
		return generated.Kubernetes
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("ELGO_RUNTIME")), "container") {
		return generated.Container
	}
	for _, marker := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(marker); err == nil {
			return generated.Container
		}
	}
	return generated.BareMetal
}

// ClusterOptions configures the Redis node heartbeat & read-only cluster audit.
type ClusterOptions struct {
	Redis             *redis.Client
	KeyPrefix         string
	HeartbeatInterval time.Duration
	HeartbeatTTL      time.Duration
	NodeID            string
	PodName           string
	PodNamespace      string
	Version           string
	Runtime           generated.ClusterRuntime
	StorageDriver     string
	TrustedProxyCount int
	HasConfigFile     bool
	WSStats           func() realtime.ConnectionStats
	BrokerReady       func() bool
	WorkerStatus      func() (enabled bool, running bool)
	Logger            *slog.Logger
}

type nodeHeartbeatRecord struct {
	NodeID        string                           `json:"node_id"`
	PodName       string                           `json:"pod_name,omitempty"`
	PodNamespace  string                           `json:"pod_namespace,omitempty"`
	Version       string                           `json:"version"`
	StartedAt     time.Time                        `json:"started_at"`
	Status        generated.ClusterNodeStatus      `json:"status"`
	WSConnections generated.ClusterWebSocketCounts `json:"ws_connections"`
	LastSeenAt    time.Time                        `json:"last_seen_at"`
}

// Cluster publishes this instance's heartbeat to Redis and inspects peer nodes
// and high-availability readiness in a strictly read-only manner.
type Cluster struct {
	redis             *redis.Client
	keyPrefix         string
	interval          time.Duration
	ttl               time.Duration
	nodeID            string
	podName           string
	podNamespace      string
	version           string
	startedAt         time.Time
	runtime           generated.ClusterRuntime
	storageDriver     string
	trustedProxyCount int
	hasConfigFile     bool
	wsStats           func() realtime.ConnectionStats
	brokerReady       func() bool
	workerStatus      func() (enabled bool, running bool)
	logger            *slog.Logger
	now               func() time.Time

	draining  atomic.Bool
	writeMu   sync.Mutex
	startOnce sync.Once
	closeOnce sync.Once
	cancel    context.CancelFunc
	wg        sync.WaitGroup
}

// NewCluster builds a Cluster heartbeat and read-only status coordinator.
func NewCluster(opts ClusterOptions) *Cluster {
	prefix := opts.KeyPrefix
	if prefix == "" {
		prefix = DefaultNodeKeyPrefix
	}
	interval := opts.HeartbeatInterval
	if interval <= 0 {
		interval = DefaultHeartbeatInterval
	}
	ttl := opts.HeartbeatTTL
	if ttl <= 0 {
		ttl = DefaultHeartbeatTTL
	}
	nodeID := ResolveNodeID(opts.NodeID, opts.PodName)
	version := strings.TrimSpace(opts.Version)
	if version == "" {
		version = "dev"
	}
	runtimeKind := opts.Runtime
	if runtimeKind == "" {
		runtimeKind = DetectRuntime()
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Cluster{
		redis:             opts.Redis,
		keyPrefix:         prefix,
		interval:          interval,
		ttl:               ttl,
		nodeID:            nodeID,
		podName:           strings.TrimSpace(opts.PodName),
		podNamespace:      strings.TrimSpace(opts.PodNamespace),
		version:           version,
		startedAt:         time.Now().UTC(),
		runtime:           runtimeKind,
		storageDriver:     opts.StorageDriver,
		trustedProxyCount: opts.TrustedProxyCount,
		hasConfigFile:     opts.HasConfigFile,
		wsStats:           opts.WSStats,
		brokerReady:       opts.BrokerReady,
		workerStatus:      opts.WorkerStatus,
		logger:            logger,
		now:               time.Now,
	}
}

// NodeID returns this instance's unique cluster node identifier.
func (c *Cluster) NodeID() string { return c.nodeID }

// StartedAt returns the UTC time this instance booted.
func (c *Cluster) StartedAt() time.Time { return c.startedAt }

func (c *Cluster) selfKey() string { return c.keyPrefix + c.nodeID }

// Start publishes an immediate heartbeat and launches the periodic refresh loop.
func (c *Cluster) Start(ctx context.Context) {
	c.startOnce.Do(func() {
		if err := c.writeHeartbeat(ctx); err != nil {
			c.logger.WarnContext(ctx, "cluster initial heartbeat failed", slog.Any("error", err))
		}
		runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
		c.cancel = cancel
		c.wg.Add(1)
		go c.loop(runCtx)
	})
}

func (c *Cluster) loop(ctx context.Context) {
	defer c.wg.Done()
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			beatCtx, cancel := context.WithTimeout(ctx, checkTimeout)
			if err := c.writeHeartbeat(beatCtx); err != nil {
				c.logger.WarnContext(ctx, "cluster heartbeat refresh failed", slog.Any("error", err))
			}
			cancel()
		}
	}
}

// MarkDraining flips this node's status to draining and immediately updates
// its Redis heartbeat so /admin/system reflects draining before shutdown completes.
func (c *Cluster) MarkDraining(ctx context.Context) {
	c.draining.Store(true)
	if err := c.writeHeartbeat(ctx); err != nil {
		c.logger.WarnContext(ctx, "cluster draining heartbeat failed", slog.Any("error", err))
	}
}

// Close stops the background heartbeat goroutine and deletes this node's key
// from Redis so stopped instances vanish promptly.
func (c *Cluster) Close(ctx context.Context) error {
	var closeErr error
	c.closeOnce.Do(func() {
		if c.cancel != nil {
			c.cancel()
		}
		c.wg.Wait()
		if c.redis != nil {
			delCtx, cancel := context.WithTimeout(ctx, checkTimeout)
			defer cancel()
			if err := c.redis.Del(delCtx, c.selfKey()).Err(); err != nil {
				closeErr = fmt.Errorf("system.Cluster.Close: delete heartbeat: %w", err)
			}
		}
	})
	return closeErr
}

func (c *Cluster) currentRecord() nodeHeartbeatRecord {
	status := generated.Ready
	if c.draining.Load() {
		status = generated.Draining
	}
	var counts generated.ClusterWebSocketCounts
	if c.wsStats != nil {
		stats := c.wsStats()
		counts = generated.ClusterWebSocketCounts{
			Total:   stats.Total,
			Quiz:    stats.Quiz,
			Forum:   stats.Forum,
			Proctor: stats.Proctor,
		}
	}
	return nodeHeartbeatRecord{
		NodeID:        c.nodeID,
		PodName:       c.podName,
		PodNamespace:  c.podNamespace,
		Version:       c.version,
		StartedAt:     c.startedAt,
		Status:        status,
		WSConnections: counts,
		LastSeenAt:    c.now().UTC(),
	}
}

func (c *Cluster) writeHeartbeat(ctx context.Context) error {
	if c.redis == nil {
		return nil
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	raw, err := json.Marshal(c.currentRecord())
	if err != nil {
		return fmt.Errorf("encode heartbeat: %w", err)
	}
	if err = c.redis.Set(ctx, c.selfKey(), raw, c.ttl).Err(); err != nil {
		return fmt.Errorf("set heartbeat: %w", err)
	}
	return nil
}

// Status returns the live multi-node topology from Redis plus automated HA
// readiness checks for GET /api/v1/admin/cluster.
func (c *Cluster) Status(ctx context.Context) (generated.ClusterStatusResponse, error) {
	now := c.now().UTC()
	checkCtx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	// Refresh self heartbeat opportunistically so counts are fresh on inspect.
	redisOK := true
	if c.redis == nil {
		redisOK = false
	} else if err := c.writeHeartbeat(checkCtx); err != nil {
		redisOK = false
		c.logger.WarnContext(ctx, "cluster status heartbeat refresh failed", slog.Any("error", err))
	}

	nodes, scanErr := c.listNodes(checkCtx, now)
	if scanErr != nil {
		redisOK = false
		c.logger.WarnContext(ctx, "cluster scan nodes failed", slog.Any("error", scanErr))
	}
	if !slices.ContainsFunc(nodes, func(n generated.ClusterNode) bool { return n.NodeId == c.nodeID }) {
		nodes = append(nodes, recordToNode(c.currentRecord(), now))
	}
	slices.SortFunc(nodes, func(a, b generated.ClusterNode) int {
		if a.NodeId == c.nodeID && b.NodeId != c.nodeID {
			return -1
		}
		if b.NodeId == c.nodeID && a.NodeId != c.nodeID {
			return 1
		}
		return strings.Compare(a.NodeId, b.NodeId)
	})

	return generated.ClusterStatusResponse{
		ServingNodeId: c.nodeID,
		Runtime:       c.runtime,
		CheckedAt:     now,
		Nodes:         nodes,
		HaChecks:      c.evaluateHAChecks(redisOK),
	}, nil
}

func (c *Cluster) listNodes(ctx context.Context, now time.Time) ([]generated.ClusterNode, error) {
	if c.redis == nil {
		return nil, nil
	}
	var keys []string
	var cursor uint64
	pattern := c.keyPrefix + "*"
	for {
		batch, next, err := c.redis.Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			return nil, fmt.Errorf("scan cluster keys: %w", err)
		}
		keys = append(keys, batch...)
		cursor = next
		if cursor == 0 {
			break
		}
	}
	if len(keys) == 0 {
		return nil, nil
	}
	values, err := c.redis.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, fmt.Errorf("mget cluster keys: %w", err)
	}
	nodes := make([]generated.ClusterNode, 0, len(values))
	for _, raw := range values {
		str, ok := raw.(string)
		if !ok || str == "" {
			continue
		}
		var rec nodeHeartbeatRecord
		if unmarshalErr := json.Unmarshal([]byte(str), &rec); unmarshalErr != nil || rec.NodeID == "" {
			continue
		}
		nodes = append(nodes, recordToNode(rec, now))
	}
	return nodes, nil
}

func recordToNode(rec nodeHeartbeatRecord, now time.Time) generated.ClusterNode {
	uptime := int64(now.Sub(rec.StartedAt).Seconds())
	if uptime < 0 {
		uptime = 0
	}
	status := rec.Status
	if status != generated.Ready && status != generated.Draining {
		status = generated.Ready
	}
	node := generated.ClusterNode{
		NodeId:        rec.NodeID,
		Version:       rec.Version,
		StartedAt:     rec.StartedAt.UTC(),
		UptimeSeconds: uptime,
		Status:        status,
		WsConnections: rec.WSConnections,
		LastSeenAt:    rec.LastSeenAt.UTC(),
	}
	if rec.PodName != "" {
		pod := rec.PodName
		node.PodName = &pod
	}
	if rec.PodNamespace != "" {
		ns := rec.PodNamespace
		node.PodNamespace = &ns
	}
	return node
}

func (c *Cluster) evaluateHAChecks(redisOK bool) []generated.ClusterHACheck {
	checks := make([]generated.ClusterHACheck, 0, 5)

	// 1. Storage driver: s3 required for multi-pod shared uploads.
	driverVal := c.storageDriver
	if driverVal == "" {
		driverVal = storage.DriverLocal
	}
	if driverVal == storage.DriverS3 {
		checks = append(checks, generated.ClusterHACheck{
			Key:    generated.StorageDriver,
			Status: generated.Pass,
			Value:  &driverVal,
			Detail: "Shared S3-compatible object storage is active across all replicas.",
		})
	} else {
		checks = append(checks, generated.ClusterHACheck{
			Key:    generated.StorageDriver,
			Status: generated.Warn,
			Value:  &driverVal,
			Detail: "Local disk storage does not replicate uploads across multiple pods or nodes. Switch to S3-compatible storage before scaling horizontally.",
		})
	}

	// 2. Trusted proxies: required behind Load Balancers / Ingress for client IP & rate limits.
	if c.trustedProxyCount > 0 {
		val := fmt.Sprintf("%d CIDR(s)", c.trustedProxyCount)
		checks = append(checks, generated.ClusterHACheck{
			Key:    generated.TrustedProxies,
			Status: generated.Pass,
			Value:  &val,
			Detail: "TRUSTED_PROXIES is configured so rate limiters and access logs record real client IPs behind the load balancer.",
		})
	} else {
		val := "0 CIDRs"
		checks = append(checks, generated.ClusterHACheck{
			Key:    generated.TrustedProxies,
			Status: generated.Warn,
			Value:  &val,
			Detail: "TRUSTED_PROXIES is empty. Behind a reverse proxy or Kubernetes Ingress, configure proxy CIDRs so rate limits do not bucket all users together.",
		})
	}

	// 3. Redis Pub/Sub for multi-node WebSocket fanout (exam, forum, proctoring).
	brokerUp := redisOK && (c.brokerReady == nil || c.brokerReady())
	if brokerUp {
		val := "connected"
		checks = append(checks, generated.ClusterHACheck{
			Key:    generated.RedisPubsub,
			Status: generated.Pass,
			Value:  &val,
			Detail: "Redis Pub/Sub broker is subscribed for cross-node exam, forum, and proctoring WebSockets.",
		})
	} else {
		val := "degraded"
		checks = append(checks, generated.ClusterHACheck{
			Key:    generated.RedisPubsub,
			Status: generated.Fail,
			Value:  &val,
			Detail: "Redis Pub/Sub broker is unavailable; cross-node realtime broadcasts cannot propagate.",
		})
	}

	// 4. Redis Streams background worker & distributed lock.
	workerEnabled, workerRunning := true, true
	if c.workerStatus != nil {
		workerEnabled, workerRunning = c.workerStatus()
	}
	switch {
	case !redisOK:
		val := "unavailable"
		checks = append(checks, generated.ClusterHACheck{
			Key:    generated.BackgroundWorker,
			Status: generated.Fail,
			Value:  &val,
			Detail: "Redis Streams worker queue cannot reach Redis.",
		})
	case workerEnabled && workerRunning:
		val := "running"
		checks = append(checks, generated.ClusterHACheck{
			Key:    generated.BackgroundWorker,
			Status: generated.Pass,
			Value:  &val,
			Detail: "Redis Streams consumer group and distributed lock scheduler are active on this node.",
		})
	case !workerEnabled:
		val := "disabled"
		checks = append(checks, generated.ClusterHACheck{
			Key:    generated.BackgroundWorker,
			Status: generated.Warn,
			Value:  &val,
			Detail: "WORKER_ENABLED=false on this node (web-only mode). Ensure at least one dedicated worker replica runs in the cluster.",
		})
	default:
		val := "stopped"
		checks = append(checks, generated.ClusterHACheck{
			Key:    generated.BackgroundWorker,
			Status: generated.Warn,
			Value:  &val,
			Detail: "Background worker is configured but not currently consuming jobs.",
		})
	}

	// 5. Configuration source: env-only preferred for immutable Kubernetes pods.
	if !c.hasConfigFile {
		val := "env-only"
		checks = append(checks, generated.ClusterHACheck{
			Key:    generated.ConfigSource,
			Status: generated.Pass,
			Value:  &val,
			Detail: "Running purely from environment variables (ConfigMap / Secret friendly, compatible with read-only root filesystems).",
		})
	} else {
		val := "elgo.yaml"
		checks = append(checks, generated.ClusterHACheck{
			Key:    generated.ConfigSource,
			Status: generated.Warn,
			Value:  &val,
			Detail: "Loaded from local elgo.yaml. For multi-pod Kubernetes deployments, prefer environment variables via ConfigMap and Secret.",
		})
	}

	return checks
}
