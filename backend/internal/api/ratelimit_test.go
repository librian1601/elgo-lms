package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
	"github.com/librian1601/elgo-lms/backend/internal/platform/ratelimit"
)

// memoryCounter counts in memory, in windows that never end.
type memoryCounter struct {
	mu     sync.Mutex
	counts map[string]int64
}

func (m *memoryCounter) Hit(_ context.Context, key string, _ time.Duration) (int64, time.Duration, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.counts[key]++
	return m.counts[key], 30 * time.Second, nil
}

// limitedRouter serves the guarded routes with rateLimit in front of a handler
// that echoes the body it receives.
func limitedRouter(limits RateLimits, userID uuid.UUID) http.Handler {
	logger := slog.New(slog.DiscardHandler)
	echo := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "read: "+err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
		if _, err = w.Write(body); err != nil {
			logger.Error("write", slog.Any("error", err))
		}
	})
	signIn := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(authctx.WithUserID(r.Context(), userID)))
		})
	}
	router := chi.NewRouter()
	limited := router.With(signIn, rateLimit(limits, httpserver.ResponseErrorHandler(logger)))
	limited.Post("/api/v1/auth/login", echo)
	limited.Post("/api/v1/courses/{id}/enrol", echo)
	limited.Post("/api/v1/auth/refresh", echo)
	limited.Get("/api/v1/courses/{courseId}/enrolments/candidates", echo)
	limited.Get("/api/v1/cohorts/{id}/candidates", echo)
	limited.Post("/api/v1/forums/{id}/threads", echo)
	limited.Post("/api/v1/forum-threads/{id}/posts", echo)
	limited.Post("/api/v1/attendance/sessions/{sessionId}/self-mark", echo)
	return router
}

func testLimits(login, enrol int) (RateLimits, *memoryCounter) {
	counter := &memoryCounter{counts: map[string]int64{}}
	limiter := ratelimit.New(counter, slog.New(slog.DiscardHandler))
	return NewRateLimits(limiter, login, enrol), counter
}

func post(t *testing.T, handler http.Handler, path, address, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(body))
	req.RemoteAddr = address
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func assertRateLimited(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	var problem httpserver.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode %q: %v", rec.Body, err)
	}
	if rec.Code != http.StatusTooManyRequests || problem.Code != "rate_limited" {
		t.Fatalf("got %d %q, want 429 rate_limited", rec.Code, problem.Code)
	}
	if got := rec.Header().Get("Retry-After"); got != "30" {
		t.Errorf("Retry-After = %q, want 30", got)
	}
}

func TestRateLimitLogin(t *testing.T) {
	t.Parallel()
	limits, _ := testLimits(2, 0)
	handler := limitedRouter(limits, uuid.New())
	const address = "198.51.100.7:4000"

	// The same name however it is typed, from another port of the same host.
	for i, login := range []string{"Ana@Example.test", " ana@example.test "} {
		body := `{"login":"` + login + `","password":"guess"}`
		rec := post(t, handler, "/api/v1/auth/login", "198.51.100.7:"+[]string{"4000", "4001"}[i], body)
		if rec.Code != http.StatusOK || rec.Body.String() != body {
			t.Fatalf("attempt %d = %d %q, want the body passed on", i+1, rec.Code, rec.Body)
		}
	}
	assertRateLimited(t, post(t, handler, "/api/v1/auth/login", address, `{"login":"ANA@example.test","password":"right"}`))

	// Other names and other addresses have attempts of their own.
	if rec := post(t, handler, "/api/v1/auth/login", address, `{"login":"budi","password":"x"}`); rec.Code != http.StatusOK {
		t.Errorf("another name = %d", rec.Code)
	}
	if rec := post(t, handler, "/api/v1/auth/login", "203.0.113.9:4000", `{"login":"ana@example.test","password":"x"}`); rec.Code != http.StatusOK {
		t.Errorf("another address = %d", rec.Code)
	}
	// Bodies that are no login request are limited too, under an empty name.
	for range 2 {
		post(t, handler, "/api/v1/auth/login", address, `not json`)
	}
	assertRateLimited(t, post(t, handler, "/api/v1/auth/login", address, `{"password":"x"}`))
	// Routes without a limit are not counted.
	for range 3 {
		if rec := post(t, handler, "/api/v1/auth/refresh", address, ``); rec.Code != http.StatusOK {
			t.Fatalf("refresh = %d", rec.Code)
		}
	}
}

func TestRateLimitLoginKeepsBodyErrors(t *testing.T) {
	t.Parallel()
	limits, _ := testLimits(5, 0)
	handler := limitedRouter(limits, uuid.New())
	limitBody := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 8)
		handler.ServeHTTP(w, r)
	})

	rec := post(t, limitBody, "/api/v1/auth/login", "198.51.100.7:4000", `{"login":"a very long name"}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "too large") {
		t.Errorf("got %d %q, want the handler to see the body was too large", rec.Code, rec.Body)
	}
}

func TestRateLimitEnrol(t *testing.T) {
	t.Parallel()
	limits, counter := testLimits(0, 1)
	userID, courseID := uuid.New(), uuid.New()
	handler := limitedRouter(limits, userID)

	if rec := post(t, handler, "/api/v1/courses/"+courseID.String()+"/enrol", "198.51.100.7:4000", `{}`); rec.Code != http.StatusOK {
		t.Fatalf("first attempt = %d", rec.Code)
	}
	// An upper case id is the same course.
	assertRateLimited(t, post(t, handler, "/api/v1/courses/"+strings.ToUpper(courseID.String())+"/enrol", "203.0.113.9:4000", `{}`))
	if rec := post(t, handler, "/api/v1/courses/"+uuid.NewString()+"/enrol", "198.51.100.7:4000", `{}`); rec.Code != http.StatusOK {
		t.Errorf("another course = %d", rec.Code)
	}
	// With the login limit off, logins are not counted at all.
	post(t, handler, "/api/v1/auth/login", "198.51.100.7:4000", `{"login":"ana"}`)
	for key := range counter.counts {
		if strings.Contains(key, ":login:") {
			t.Errorf("a disabled limit was counted: %s", key)
		}
	}
	if _, ok := counter.counts[ratelimit.KeyPrefix+"enrol:"+enrolKey(userID, courseID)]; !ok {
		t.Errorf("counted keys = %v, want the user and course", counter.counts)
	}
}

func TestRateLimitOff(t *testing.T) {
	t.Parallel()
	handler := limitedRouter(RateLimits{}, uuid.New())
	for range 5 {
		if rec := post(t, handler, "/api/v1/auth/login", "198.51.100.7:4000", `{"login":"ana"}`); rec.Code != http.StatusOK {
			t.Fatalf("got %d without a limiter", rec.Code)
		}
	}
}

func TestLoginKeyHidesTheName(t *testing.T) {
	t.Parallel()
	key := loginKey("198.51.100.7", "ana@example.test")
	if strings.Contains(key, "ana") || strings.Contains(key, "198") || len(key) != 32 {
		t.Errorf("key = %q, want a digest", key)
	}
	if key != loginKey("198.51.100.7", " ANA@example.test") {
		t.Error("the same name typed differently has another key")
	}
}

func TestRateLimitLoginTrustedProxies(t *testing.T) {
	t.Parallel()

	postWithXFF := func(handler http.Handler, remoteAddr, xff, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/auth/login", strings.NewReader(body))
		req.RemoteAddr = remoteAddr
		if xff != "" {
			req.Header.Set("X-Forwarded-For", xff)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// Without trusted proxies, rotating spoofed XFF headers must not bypass the limit.
	strictLimits, _ := testLimits(1, 0)
	strictHandler := limitedRouter(strictLimits, uuid.New())
	if rec := postWithXFF(strictHandler, "203.0.113.7:4000", "198.51.100.1", `{"login":"ana"}`); rec.Code != http.StatusOK {
		t.Fatalf("first strict attempt = %d", rec.Code)
	}
	assertRateLimited(t, postWithXFF(strictHandler, "203.0.113.7:4001", "198.51.100.2", `{"login":"ana"}`))

	// With trusted proxies, different clients behind the same proxy have independent buckets,
	// while one client cannot spoof its way around the limit.
	counter := &memoryCounter{counts: map[string]int64{}}
	limiter := ratelimit.New(counter, slog.New(slog.DiscardHandler))
	trustedLimits := NewRateLimits(limiter, 1, 0, netip.MustParsePrefix("10.0.0.0/8"))
	trustedHandler := limitedRouter(trustedLimits, uuid.New())

	if rec := postWithXFF(trustedHandler, "10.0.0.5:4000", "1.1.1.1, 198.51.100.10", `{"login":"ana"}`); rec.Code != http.StatusOK {
		t.Fatalf("client A first attempt = %d", rec.Code)
	}
	// Same client A trying to spoof a different left-most IP is still rate-limited.
	assertRateLimited(t, postWithXFF(trustedHandler, "10.0.0.5:4001", "2.2.2.2, 198.51.100.10", `{"login":"ana"}`))
	// Distinct client B behind the same proxy is allowed.
	if rec := postWithXFF(trustedHandler, "10.0.0.5:4002", "198.51.100.20", `{"login":"ana"}`); rec.Code != http.StatusOK {
		t.Fatalf("client B behind proxy = %d", rec.Code)
	}
}

func TestRateLimitCandidateSearch(t *testing.T) {
	t.Parallel()
	limits, _ := testLimits(0, 1) // CandidateSearch = 2/min
	userID := uuid.New()
	courseID := uuid.New()
	cohortID := uuid.New()
	handler := limitedRouter(limits, userID)

	getReq := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	coursePath := "/api/v1/courses/" + courseID.String() + "/enrolments/candidates?q=an"
	for range 2 {
		if rec := getReq(coursePath); rec.Code != http.StatusOK {
			t.Fatalf("course candidate attempt = %d, want 200", rec.Code)
		}
	}
	assertRateLimited(t, getReq(coursePath))

	// Cohort candidate search has its own bucket keyed by cohort ID.
	cohortPath := "/api/v1/cohorts/" + cohortID.String() + "/candidates?q=an"
	for range 2 {
		if rec := getReq(cohortPath); rec.Code != http.StatusOK {
			t.Fatalf("cohort candidate attempt = %d, want 200", rec.Code)
		}
	}
	assertRateLimited(t, getReq(cohortPath))
}

func TestRateLimitForumWrites(t *testing.T) {
	t.Parallel()
	limits, _ := testLimits(0, 1) // ForumWrite = 2/min per user
	userID := uuid.New()
	handler := limitedRouter(limits, userID)

	threadPath := "/api/v1/forums/" + uuid.NewString() + "/threads"
	postPath := "/api/v1/forum-threads/" + uuid.NewString() + "/posts"
	if rec := post(t, handler, threadPath, "198.51.100.7:4000", `{}`); rec.Code != http.StatusOK {
		t.Fatalf("thread write = %d", rec.Code)
	}
	if rec := post(t, handler, postPath, "198.51.100.7:4000", `{}`); rec.Code != http.StatusOK {
		t.Fatalf("post write = %d", rec.Code)
	}
	assertRateLimited(t, post(t, handler, postPath, "198.51.100.7:4000", `{}`))

	// Another user is unaffected.
	otherHandler := limitedRouter(limits, uuid.New())
	if rec := post(t, otherHandler, threadPath, "198.51.100.7:4000", `{}`); rec.Code != http.StatusOK {
		t.Fatalf("other user thread write = %d", rec.Code)
	}
}

func TestRateLimitAttendanceSelfMark(t *testing.T) {
	t.Parallel()
	limits, _ := testLimits(0, 1) // AttendanceSelfMark = 1/min per user + session
	userID := uuid.New()
	sessionID := uuid.New()
	handler := limitedRouter(limits, userID)

	sessionPath := "/api/v1/attendance/sessions/" + sessionID.String() + "/self-mark"
	if rec := post(t, handler, sessionPath, "198.51.100.7:4000", `{"code":"0000"}`); rec.Code != http.StatusOK {
		t.Fatalf("first self-mark = %d", rec.Code)
	}
	// Same user + session (even with uppercase UUID) is rate-limited.
	assertRateLimited(t, post(t, handler, "/api/v1/attendance/sessions/"+strings.ToUpper(sessionID.String())+"/self-mark", "198.51.100.7:4000", `{"code":"1234"}`))

	// Another session for the same user has its own bucket.
	otherSessionPath := "/api/v1/attendance/sessions/" + uuid.NewString() + "/self-mark"
	if rec := post(t, handler, otherSessionPath, "198.51.100.7:4000", `{}`); rec.Code != http.StatusOK {
		t.Fatalf("other session self-mark = %d", rec.Code)
	}
}
