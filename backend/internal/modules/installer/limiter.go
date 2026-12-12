package installer

import (
	"net"
	"net/netip"
	"sync"
	"time"
)

const (
	// MaxTokenFailures wrong tokens per client within FailureWindow lock the
	// client out until the window ends.
	MaxTokenFailures = 20
	FailureWindow    = 15 * time.Minute

	// pruneThreshold is the number of tracked clients above which expired
	// entries are dropped, which bounds the memory an attacker can claim.
	pruneThreshold = 1024
)

// FailureLimiter counts failed token checks per client in fixed windows. It
// lives in memory: Setup Mode has no Redis yet, and a restart generates a new
// token anyway.
type FailureLimiter struct {
	mu      sync.Mutex
	max     int
	window  time.Duration
	now     func() time.Time
	clients map[string]failureWindow
}

type failureWindow struct {
	count   int
	resetAt time.Time
}

// NewFailureLimiter allows max failures per client within window.
func NewFailureLimiter(maxFailures int, window time.Duration) *FailureLimiter {
	return &FailureLimiter{max: maxFailures, window: window, now: time.Now, clients: map[string]failureWindow{}}
}

// Blocked reports whether client has used up its failures, and how long it
// must wait.
func (l *FailureLimiter) Blocked(client string) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	w, ok := l.clients[clientKey(client)]
	if !ok || !now.Before(w.resetAt) || w.count < l.max {
		return 0, false
	}
	return w.resetAt.Sub(now), true
}

// Fail counts one failed attempt of client.
func (l *FailureLimiter) Fail(client string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	key := clientKey(client)
	w, ok := l.clients[key]
	if !ok || !now.Before(w.resetAt) {
		if len(l.clients) >= pruneThreshold {
			l.prune(now)
		}
		w = failureWindow{resetAt: now.Add(l.window)}
	}
	w.count++
	l.clients[key] = w
}

func (l *FailureLimiter) prune(now time.Time) {
	for key, w := range l.clients {
		if !now.Before(w.resetAt) {
			delete(l.clients, key)
		}
	}
}

// clientKey groups IPv6 clients by their /64 network, which one host usually
// owns entirely, so that rotating addresses does not multiply the attempts.
func clientKey(client string) string {
	addr, err := netip.ParseAddr(client)
	if err != nil {
		return client
	}
	addr = addr.Unmap()
	if addr.Is4() {
		return addr.String()
	}
	prefix, err := addr.Prefix(64)
	if err != nil {
		return addr.String()
	}
	return prefix.String()
}

// clientAddress is the address of the connection; like the rate limits of
// Live Mode, it does not trust forwarding headers.
func clientAddress(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return remoteAddr
	}
	return host
}
