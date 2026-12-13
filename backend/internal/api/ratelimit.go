package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/netip"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
	"github.com/librian1601/elgo-lms/backend/internal/platform/ratelimit"
)

// The routes where a caller could guess a secret, spam discussions, or scrape
// the user directory.
const (
	loginRoute              = "POST /api/v1/auth/login"
	passwordRoute           = "POST /api/v1/account/password" // #nosec G101 -- a route, not a credential
	enrolRoute              = "POST /api/v1/courses/{id}/enrol"
	courseCandidateRoute    = "GET /api/v1/courses/{courseId}/enrolments/candidates"
	cohortCandidateRoute    = "GET /api/v1/cohorts/{id}/candidates"
	forumThreadCreateRoute  = "POST /api/v1/forums/{id}/threads"
	forumPostCreateRoute    = "POST /api/v1/forum-threads/{id}/posts"
	attendanceSelfMarkRoute = "POST /api/v1/attendance/sessions/{sessionId}/self-mark"
)

// RateLimits are the limits of the routes where a caller could guess a secret,
// spam forum writes, or scrape candidate accounts. A nil Limiter turns them off.
type RateLimits struct {
	Limiter            *ratelimit.Limiter
	Login              ratelimit.Rule
	Password           ratelimit.Rule
	Enrol              ratelimit.Rule
	CandidateSearch    ratelimit.Rule
	ForumWrite         ratelimit.Rule
	AttendanceSelfMark ratelimit.Rule
	TrustedProxies     []netip.Prefix
}

// NewRateLimits limits logins per client address and login name, password
// changes per user like logins, self enrolments and attendance self-mark PIN
// attempts per user and target, and candidate directory searches and forum
// writes per user, to the attempts per minute given; 0 turns one of them off.
//
// A login is counted per address and name, so that many users behind one
// address, such as a school network, do not lock each other out. The address is
// extracted via httpserver.ClientIP using trustedProxies (empty ignores
// forwarding headers).
func NewRateLimits(limiter *ratelimit.Limiter, loginsPerMinute, enrolmentsPerMinute int, trustedProxies ...netip.Prefix) RateLimits {
	return RateLimits{
		Limiter:            limiter,
		Login:              ratelimit.PerMinute("login", loginsPerMinute),
		Password:           ratelimit.PerMinute("password", loginsPerMinute),
		Enrol:              ratelimit.PerMinute("enrol", enrolmentsPerMinute),
		CandidateSearch:    ratelimit.PerMinute("candidates", enrolmentsPerMinute*2),
		ForumWrite:         ratelimit.PerMinute("forum_write", enrolmentsPerMinute*2),
		AttendanceSelfMark: ratelimit.PerMinute("attendance_self_mark", enrolmentsPerMinute),
		TrustedProxies:     trustedProxies,
	}
}

// rateLimit refuses attempts over the limits with onError. It runs after
// authentication, which identifies the user of a self enrolment, and before the
// handler, so that a refused attempt checks no secret.
func rateLimit(limits RateLimits, onError func(http.ResponseWriter, *http.Request, error)) generated.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := limits.check(r); err != nil {
				onError(w, r, err)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (l RateLimits) check(r *http.Request) error {
	if l.Limiter == nil {
		return nil
	}
	switch routeOf(r) {
	case loginRoute:
		return l.Limiter.Allow(r.Context(), l.Login, loginKey(httpserver.ClientIP(r, l.TrustedProxies), peekLogin(r)))
	case passwordRoute:
		// A stolen session must not try current passwords quickly.
		userID, signedIn := authctx.UserID(r.Context())
		if !signedIn {
			return nil
		}
		return l.Limiter.Allow(r.Context(), l.Password, userID.String())
	case enrolRoute:
		userID, signedIn := authctx.UserID(r.Context())
		if !signedIn {
			return nil
		}
		// The generated wrapper has checked the course id already.
		courseID, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			return apperr.Invalid("id", "must be a UUID")
		}
		return l.Limiter.Allow(r.Context(), l.Enrol, enrolKey(userID, courseID))
	case courseCandidateRoute:
		userID, signedIn := authctx.UserID(r.Context())
		if !signedIn {
			return nil
		}
		courseID, err := uuid.Parse(chi.URLParam(r, "courseId"))
		if err != nil {
			return apperr.Invalid("courseId", "must be a UUID")
		}
		return l.Limiter.Allow(r.Context(), l.CandidateSearch, enrolKey(userID, courseID))
	case cohortCandidateRoute:
		userID, signedIn := authctx.UserID(r.Context())
		if !signedIn {
			return nil
		}
		cohortID, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			return apperr.Invalid("id", "must be a UUID")
		}
		return l.Limiter.Allow(r.Context(), l.CandidateSearch, enrolKey(userID, cohortID))
	case forumThreadCreateRoute, forumPostCreateRoute:
		userID, signedIn := authctx.UserID(r.Context())
		if !signedIn {
			return nil
		}
		return l.Limiter.Allow(r.Context(), l.ForumWrite, userID.String())
	case attendanceSelfMarkRoute:
		userID, signedIn := authctx.UserID(r.Context())
		if !signedIn {
			return nil
		}
		sessionID, err := uuid.Parse(chi.URLParam(r, "sessionId"))
		if err != nil {
			return apperr.Invalid("sessionId", "must be a UUID")
		}
		return l.Limiter.Allow(r.Context(), l.AttendanceSelfMark, enrolKey(userID, sessionID))
	default:
		return nil
	}
}

// loginKey identifies the attempts at one login name from one address. It is
// a digest, so that Redis holds neither addresses nor names. Login names are
// compared the way people type them: case and surrounding spaces aside.
func loginKey(address, login string) string {
	sum := sha256.Sum256([]byte(address + "\x00" + strings.ToLower(strings.TrimSpace(login))))
	return hex.EncodeToString(sum[:16])
}

func enrolKey(userID, courseID uuid.UUID) string {
	return userID.String() + ":" + courseID.String()
}

// peekLogin reads the login name of a login request. It leaves the body for
// the handler as it was, a read error included; a body that is no login request
// counts under an empty name.
func peekLogin(r *http.Request) string {
	raw, err := io.ReadAll(r.Body)
	body := io.Reader(bytes.NewReader(raw))
	if err != nil {
		body = io.MultiReader(body, failingReader{err: err})
	}
	r.Body = io.NopCloser(body)

	var request struct {
		Login string `json:"login"`
	}
	if err != nil || json.Unmarshal(raw, &request) != nil {
		return ""
	}
	return request.Login
}

// failingReader repeats the error of the original body.
type failingReader struct{ err error }

func (f failingReader) Read([]byte) (int, error) { return 0, f.err }
