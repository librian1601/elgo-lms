package api

// Integration tests of the rate limits of login and self enrolment, with the
// limits of the server's defaults and the counters in Redis, on the harness of
// iam_integration_test.go.

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/ratelimit"
)

func wantRateLimited(t *testing.T, result reply) {
	t.Helper()
	wantCode(t, result, "rate_limited")
	seconds, err := strconv.Atoi(result.header.Get("Retry-After"))
	if err != nil || seconds < 1 || seconds > 60 {
		t.Errorf("Retry-After = %q, want 1 to 60 seconds", result.header.Get("Retry-After"))
	}
}

func TestIntegrationLoginRateLimit(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	user := it.createAccount(t, "")

	for range it.limits.Login.Limit {
		it.expect(t, http.StatusUnauthorized, loginCall(user.Username, "wrong password"))
	}
	// Then even the right password is turned away, without being checked, also
	// when the name is typed differently.
	wantRateLimited(t, it.expect(t, http.StatusTooManyRequests, loginCall(" "+strings.ToUpper(user.Username), integrationPassword)))
	var sessions int
	if err := it.pool.QueryRow(t.Context(), "SELECT COUNT(*) FROM refresh_tokens WHERE user_id = $1", user.ID).Scan(&sessions); err != nil || sessions != 0 {
		t.Errorf("sessions = %d, %v; want none opened past the limit", sessions, err)
	}

	// Other users behind the same address are not held up.
	other := it.createAccount(t, "")
	it.expect(t, http.StatusOK, loginCall(other.Email, integrationPassword))
}

func TestIntegrationSelfEnrolRateLimit(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.member(t, "system_admin")
	key, wrong, enabled := "open-sesame", "guess", true
	created := it.publishedCourse(t, admin, func(r *generated.CreateCourseRequest) {
		r.EnrollmentKey, r.SelfEnrolEnabled = &key, &enabled
	})
	student := it.member(t, "")

	for range it.limits.Enrol.Limit {
		it.expect(t, http.StatusBadRequest, selfEnrolCall(created.Id, student.token, &wrong))
	}
	wantRateLimited(t, it.expect(t, http.StatusTooManyRequests, selfEnrolCall(created.Id, student.token, &key)))
	if it.roleCount(t, student.ID, created.Id) != 0 {
		t.Error("an enrolment past the limit granted a role")
	}
	// The counter lives in Redis and expires with its window.
	counter := ratelimit.KeyPrefix + it.limits.Enrol.Name + ":" + enrolKey(student.ID, created.Id)
	if ttl, err := it.redis.PTTL(t.Context(), counter).Result(); err != nil || ttl <= 0 || ttl > time.Minute {
		t.Errorf("PTTL %s = %s, %v; want the rest of a minute", counter, ttl, err)
	}

	// Other students still get in.
	it.expect(t, http.StatusCreated, selfEnrolCall(created.Id, it.member(t, "").token, &key))
}
