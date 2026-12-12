package httpserver

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func mustPrefixes(t *testing.T, items ...string) []netip.Prefix {
	t.Helper()
	out := make([]netip.Prefix, 0, len(items))
	for _, item := range items {
		p, err := netip.ParsePrefix(item)
		if err != nil {
			t.Fatalf("ParsePrefix(%q): %v", item, err)
		}
		out = append(out, p.Masked())
	}
	return out
}

func TestClientIP(t *testing.T) {
	t.Parallel()

	localProxy := mustPrefixes(t, "127.0.0.1/32", "::1/128")
	multiHopProxies := mustPrefixes(t, "10.0.0.0/8", "173.245.48.0/20", "2400:cb00::/32")

	tests := []struct {
		name       string
		trusted    []netip.Prefix
		remoteAddr string
		xff        []string
		realIP     string
		want       string
	}{
		{
			name:       "default empty trusted ignores spoofed XFF and X-Real-IP",
			trusted:    nil,
			remoteAddr: "203.0.113.9:51234",
			xff:        []string{"198.51.100.1"},
			realIP:     "198.51.100.2",
			want:       "203.0.113.9",
		},
		{
			name:       "untrusted peer ignores spoofed XFF",
			trusted:    localProxy,
			remoteAddr: "203.0.113.9:51234",
			xff:        []string{"198.51.100.1"},
			realIP:     "198.51.100.2",
			want:       "203.0.113.9",
		},
		{
			name:       "trusted local proxy reads real client IP from XFF",
			trusted:    localProxy,
			remoteAddr: "127.0.0.1:42000",
			xff:        []string{"198.51.100.42"},
			want:       "198.51.100.42",
		},
		{
			name:       "dual-stack IPv4-mapped IPv6 peer matches IPv4 trusted prefix",
			trusted:    localProxy,
			remoteAddr: "[::ffff:127.0.0.1]:42000",
			xff:        []string{"198.51.100.42"},
			want:       "198.51.100.42",
		},
		{
			name:       "multi-hop Cloudflare -> Nginx -> Go resists attacker spoofed prefix",
			trusted:    multiHopProxies,
			remoteAddr: "10.0.0.5:55555",
			// Attacker sent "1.2.3.4", Cloudflare appended client "198.51.100.20",
			// Nginx appended Cloudflare edge "173.245.48.10".
			xff:  []string{"1.2.3.4, 198.51.100.20, 173.245.48.10"},
			want: "198.51.100.20",
		},
		{
			name:       "multiple X-Forwarded-For header lines evaluated right to left",
			trusted:    multiHopProxies,
			remoteAddr: "10.0.0.5:55555",
			xff:        []string{"1.2.3.4", "198.51.100.20, 173.245.48.10"},
			want:       "198.51.100.20",
		},
		{
			name:       "malformed token stops walk and prevents trusting spoofed left hop",
			trusted:    multiHopProxies,
			remoteAddr: "10.0.0.5:55555",
			xff:        []string{"1.2.3.4, not-an-ip, 173.245.48.10"},
			want:       "10.0.0.5",
		},
		{
			name:       "fallback to X-Real-IP when XFF is absent",
			trusted:    localProxy,
			remoteAddr: "127.0.0.1:42000",
			realIP:     "198.51.100.77",
			want:       "198.51.100.77",
		},
		{
			name:       "fallback to X-Real-IP when all XFF hops are trusted proxies",
			trusted:    multiHopProxies,
			remoteAddr: "10.0.0.5:55555",
			xff:        []string{"10.0.0.2, 173.245.48.10"},
			realIP:     "198.51.100.88",
			want:       "198.51.100.88",
		},
		{
			name:       "fallback to peer when X-Real-IP is invalid",
			trusted:    localProxy,
			remoteAddr: "127.0.0.1:42000",
			realIP:     "invalid-ip",
			want:       "127.0.0.1",
		},
		{
			name:       "IPv6 client behind IPv6 trusted proxy chain",
			trusted:    multiHopProxies,
			remoteAddr: "[2400:cb00::1]:443",
			xff:        []string{"2001:db8:abcd::9, 2400:cb00::2"},
			want:       "2001:db8:abcd::9",
		},
		{
			name:       "IPv6 loopback trusted proxy with IPv6 client",
			trusted:    localProxy,
			remoteAddr: "[::1]:54321",
			xff:        []string{"2001:db8::42"},
			want:       "2001:db8::42",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			req.RemoteAddr = tt.remoteAddr
			for _, value := range tt.xff {
				req.Header.Add("X-Forwarded-For", value)
			}
			if tt.realIP != "" {
				req.Header.Set("X-Real-IP", tt.realIP)
			}
			if got := ClientIP(req, tt.trusted); got != tt.want {
				t.Errorf("ClientIP() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRequestLoggerLogsTrustedClientIP(t *testing.T) {
	t.Parallel()

	trusted := mustPrefixes(t, "10.0.0.0/8", "173.245.48.0/20")

	var logs strings.Builder
	var seenInHandler string
	router := NewRouter(slog.New(slog.NewJSONHandler(&logs, nil)), origin, trusted...)
	router.Get("/ping", func(w http.ResponseWriter, r *http.Request) {
		seenInHandler = RequestClientIP(r)
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/ping", nil)
	req.RemoteAddr = "10.0.0.5:55555"
	req.Header.Set("X-Forwarded-For", "1.2.3.4, 198.51.100.55, 173.245.48.10")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if seenInHandler != "198.51.100.55" {
		t.Errorf("RequestClientIP = %q, want 198.51.100.55", seenInHandler)
	}
	if !strings.Contains(logs.String(), `"client_ip":"198.51.100.55"`) {
		t.Errorf("access log missing client_ip: %s", logs.String())
	}
}
