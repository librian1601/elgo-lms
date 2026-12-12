package httpserver

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

type clientIPKey struct{}

// WithClientIP stores the resolved client IP in ctx for downstream middleware
// and handlers.
func WithClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, clientIPKey{}, ip)
}

// RequestClientIP returns the client IP resolved by NewRouter's trusted-proxy
// middleware, or falls back to the direct peer address when called outside
// NewRouter.
func RequestClientIP(r *http.Request) string {
	if ip, ok := r.Context().Value(clientIPKey{}).(string); ok && ip != "" {
		return ip
	}
	return ClientIP(r, nil)
}

// ClientIP determines the client's IP address for r.
//
// When trusted is empty or the direct peer address (r.RemoteAddr) is not inside
// trusted, forwarding headers are ignored completely and the peer address is
// returned (preventing header spoofing).
//
// When the direct peer is trusted, X-Forwarded-For is walked from right to
// left, skipping hops that belong to trusted, and the first untrusted valid IP
// is returned. If X-Forwarded-For is absent or contains only trusted proxies,
// a valid X-Real-IP is used, falling back to the direct peer address.
func ClientIP(r *http.Request, trusted []netip.Prefix) string {
	peerAddr, fallback := parsePeerAddress(r.RemoteAddr)
	if len(trusted) == 0 || !peerAddr.IsValid() || !isTrustedIP(peerAddr, trusted) {
		if peerAddr.IsValid() {
			return peerAddr.String()
		}
		return fallback
	}

	if forwarded, ok := extractFromXFF(r.Header.Values("X-Forwarded-For"), trusted); ok {
		return forwarded.String()
	}

	if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); realIP != "" {
		if addr, ok := parseIPToken(realIP); ok {
			return addr.String()
		}
	}

	return peerAddr.String()
}

// extractFromXFF walks all X-Forwarded-For header values from right to left and
// returns the first valid IP that is not in trusted. If an unparseable token is
// encountered before finding an untrusted IP, walking stops so spoofed entries
// to its left are never trusted.
func extractFromXFF(headers []string, trusted []netip.Prefix) (netip.Addr, bool) {
	if len(headers) == 0 {
		return netip.Addr{}, false
	}
	var entries []string
	for _, header := range headers {
		for token := range strings.SplitSeq(header, ",") {
			trimmed := strings.TrimSpace(token)
			if trimmed != "" {
				entries = append(entries, trimmed)
			}
		}
	}
	for _, entry := range slices.Backward(entries) {
		addr, ok := parseIPToken(entry)
		if !ok {
			return netip.Addr{}, false
		}
		if !isTrustedIP(addr, trusted) {
			return addr, true
		}
	}
	return netip.Addr{}, false
}

func isTrustedIP(addr netip.Addr, trusted []netip.Prefix) bool {
	addr = addr.Unmap()
	for _, prefix := range trusted {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func parsePeerAddress(remoteAddr string) (netip.Addr, string) {
	trimmed := strings.TrimSpace(remoteAddr)
	host, _, err := net.SplitHostPort(trimmed)
	if err != nil {
		host = strings.TrimSuffix(strings.TrimPrefix(trimmed, "["), "]")
	}
	addr, ok := parseIPToken(host)
	if !ok {
		return netip.Addr{}, host
	}
	return addr, addr.String()
}

func parseIPToken(token string) (netip.Addr, bool) {
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return netip.Addr{}, false
	}
	if addr, err := netip.ParseAddr(trimmed); err == nil && addr.IsValid() && addr.Zone() == "" {
		return addr.Unmap(), true
	}
	if addrPort, err := netip.ParseAddrPort(trimmed); err == nil && addrPort.Addr().IsValid() && addrPort.Addr().Zone() == "" {
		return addrPort.Addr().Unmap(), true
	}
	return netip.Addr{}, false
}
