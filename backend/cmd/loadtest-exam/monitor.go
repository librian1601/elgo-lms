package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
)

// peaks are the highest values the monitor saw.
type peaks struct {
	// PGConnections counts the server's backends on the load test database;
	// PGActive those running a statement, PGLockWaits those waiting for a lock.
	PGConnections int `json:"pg_connections"`
	PGActive      int `json:"pg_active"`
	PGLockWaits   int `json:"pg_lock_waits"`
	// RedisClients is connected_clients of the whole Redis server, including
	// this tool's one connection.
	RedisClients int     `json:"redis_clients"`
	ServerRSSMiB float64 `json:"server_rss_mib"`
}

func (p *peaks) raise(s peaks) {
	p.PGConnections = max(p.PGConnections, s.PGConnections)
	p.PGActive = max(p.PGActive, s.PGActive)
	p.PGLockWaits = max(p.PGLockWaits, s.PGLockWaits)
	p.RedisClients = max(p.RedisClients, s.RedisClients)
	p.ServerRSSMiB = max(p.ServerRSSMiB, s.ServerRSSMiB)
}

// monitor samples resource usage while the scenario runs, per phase.
type monitor struct {
	pool     *pgxpool.Pool
	redis    *redis.Client
	database string
	pid      int

	mu      sync.Mutex
	phase   string
	order   []string
	byPhase map[string]*peaks
	overall peaks
	samples int
	errors  int
	lastErr error
}

func newMonitor(pool *pgxpool.Pool, client *redis.Client, database string, pid int) *monitor {
	return &monitor{pool: pool, redis: client, database: database, pid: pid, byPhase: map[string]*peaks{}}
}

// setPhase attributes the following samples to name.
func (m *monitor) setPhase(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.phase = name
	if _, ok := m.byPhase[name]; !ok {
		m.byPhase[name] = &peaks{}
		m.order = append(m.order, name)
	}
}

// run samples every interval until ctx ends.
func (m *monitor) run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		m.sample(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (m *monitor) sample(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	var current peaks
	err := m.pool.QueryRow(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE state = 'active'),
		       count(*) FILTER (WHERE wait_event_type = 'Lock')
		FROM pg_stat_activity
		WHERE datname = $1 AND application_name <> $2`, m.database, applicationName,
	).Scan(&current.PGConnections, &current.PGActive, &current.PGLockWaits)
	if err == nil {
		current.RedisClients, err = m.redisClients(ctx)
	}
	if err == nil {
		var kib int64
		kib, err = rssKiB(ctx, m.pid)
		current.ServerRSSMiB = float64(kib) / 1024
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil {
		// The last sample races with the end of the run; only count others.
		if ctx.Err() == nil {
			m.errors++
			m.lastErr = err
		}
		return
	}
	m.samples++
	m.overall.raise(current)
	if phase, ok := m.byPhase[m.phase]; ok {
		phase.raise(current)
	}
}

func (m *monitor) redisClients(ctx context.Context) (int, error) {
	info, err := m.redis.Info(ctx, "clients").Result()
	if err != nil {
		return 0, fmt.Errorf("redis info: %w", err)
	}
	for line := range strings.SplitSeq(info, "\n") {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), "connected_clients:"); ok {
			n, convErr := strconv.Atoi(value)
			if convErr != nil {
				return 0, fmt.Errorf("parse connected_clients: %w", convErr)
			}
			return n, nil
		}
	}
	return 0, fmt.Errorf("redis info has no connected_clients")
}

// phasePeaks is the peak usage of one phase, for the report.
type phasePeaks struct {
	Phase string `json:"phase"`
	peaks
}

// result returns the peaks overall and per phase, in the order of the phases.
func (m *monitor) result() (peaks, []phasePeaks, int, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	phases := make([]phasePeaks, 0, len(m.order))
	for _, name := range m.order {
		phases = append(phases, phasePeaks{Phase: name, peaks: *m.byPhase[name]})
	}
	return m.overall, phases, m.samples, m.errors, m.lastErr
}
