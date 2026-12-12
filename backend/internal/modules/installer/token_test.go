package installer

import (
	"bytes"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"testing/iotest"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
)

var tokenFormat = regexp.MustCompile(`^ELGO-[0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4}$`)

func TestGenerateToken(t *testing.T) {
	t.Parallel()

	seen := map[string]bool{}
	for range 100 {
		token, err := GenerateToken(rand.Reader)
		if err != nil {
			t.Fatalf("GenerateToken: %v", err)
		}
		if !tokenFormat.MatchString(token) {
			t.Fatalf("token %q has the wrong format", token)
		}
		if seen[token] {
			t.Fatalf("token %q repeated", token)
		}
		seen[token] = true
	}

	// Only the low five bits count: 0x00 and 32 are the first symbol, 0xFF
	// and 63 the last.
	token, err := GenerateToken(bytes.NewReader([]byte{0, 0xFF, 32, 63, 1, 2, 3, 4, 5, 6, 7, 8}))
	if err != nil || token != "ELGO-0Z0Z-1234-5678" {
		t.Errorf("token = %q, %v", token, err)
	}

	if _, err = GenerateToken(iotest.ErrReader(errors.New("no entropy"))); err == nil {
		t.Error("GenerateToken ignored a failing random source")
	}
}

func TestTokenVerify(t *testing.T) {
	t.Parallel()

	token, err := NewToken("ELGO-7K3D-Q9XA-M2PF")
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	tests := map[string]bool{
		"ELGO-7K3D-Q9XA-M2PF":     true,
		"  elgo-7k3d-q9xa-m2pf\n": true,
		"ELGO-7K3D-Q9XA-M2PG":     false,
		"ELGO-7K3D-Q9XA":          false,
		"":                        false,
	}
	for candidate, want := range tests {
		if got := token.Verify(candidate); got != want {
			t.Errorf("Verify(%q) = %v, want %v", candidate, got, want)
		}
	}

	if (Token{}).Verify("") {
		t.Error("the zero Token accepted an empty candidate")
	}
	if _, err = NewToken("  short  "); err == nil {
		t.Error("NewToken accepted a short custom token")
	}
	if custom, customErr := NewToken("my-own-setup-secret"); customErr != nil || !custom.Verify("MY-OWN-SETUP-SECRET") {
		t.Errorf("custom token: %v", customErr)
	}
}

func TestFailureLimiter(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	limiter := NewFailureLimiter(3, 15*time.Minute)
	limiter.now = func() time.Time { return now }

	for range 2 {
		limiter.Fail("203.0.113.7")
	}
	if _, blocked := limiter.Blocked("203.0.113.7"); blocked {
		t.Fatal("blocked before the limit")
	}
	limiter.Fail("203.0.113.7")
	wait, blocked := limiter.Blocked("203.0.113.7")
	if !blocked || wait != 15*time.Minute {
		t.Fatalf("Blocked = %s, %v; want 15m, true", wait, blocked)
	}
	if _, blocked = limiter.Blocked("203.0.113.8"); blocked {
		t.Error("another client is blocked")
	}

	// Addresses of one IPv6 /64 share their failures.
	for _, addr := range []string{"2001:db8:1:2::1", "2001:db8:1:2::2", "2001:db8:1:2:ffff::3"} {
		limiter.Fail(addr)
	}
	if _, blocked = limiter.Blocked("2001:db8:1:2::99"); !blocked {
		t.Error("rotating addresses within a /64 escaped the limit")
	}
	if _, blocked = limiter.Blocked("2001:db8:1:3::1"); blocked {
		t.Error("the next /64 is blocked")
	}

	now = now.Add(15 * time.Minute)
	if _, blocked = limiter.Blocked("203.0.113.7"); blocked {
		t.Error("still blocked after the window")
	}
	limiter.Fail("203.0.113.7")
	if _, blocked = limiter.Blocked("203.0.113.7"); blocked {
		t.Error("a new window started with the old count")
	}
}

func TestFailureLimiterPrunes(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	limiter := NewFailureLimiter(MaxTokenFailures, FailureWindow)
	limiter.now = func() time.Time { return now }
	for i := range pruneThreshold {
		limiter.Fail(string(rune('a'+i%26)) + time.Duration(i).String())
	}
	now = now.Add(FailureWindow)
	limiter.Fail("198.51.100.1")
	if n := len(limiter.clients); n != 1 {
		t.Errorf("tracked clients = %d after the window, want 1", n)
	}
}

func TestClientAddress(t *testing.T) {
	t.Parallel()

	for remote, want := range map[string]string{
		"203.0.113.7:51234": "203.0.113.7",
		"[2001:db8::1]:443": "2001:db8::1",
		"unix-socket":       "unix-socket",
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		req.RemoteAddr = remote
		if got := httpserver.ClientIP(req, nil); got != want {
			t.Errorf("httpserver.ClientIP(%q) = %q, want %q", remote, got, want)
		}
	}
	if got := clientKey("::ffff:203.0.113.7"); got != "203.0.113.7" {
		t.Errorf("mapped IPv4 key = %q", got)
	}
}
