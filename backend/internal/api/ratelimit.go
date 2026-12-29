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
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
	"github.com/librian1601/elgo-lms/backend/internal/platform/ratelimit"
)

// The routes where a caller could guess a secret, spam discussions or
// mailboxes, or scrape the user directory.
const (
	loginRoute                   = "POST /api/v1/auth/login"
	passwordRoute                = "POST /api/v1/account/password" // #nosec G101 -- a route, not a credential
	enrolRoute                   = "POST /api/v1/courses/{id}/enrol"
	courseCandidateRoute         = "GET /api/v1/courses/{courseId}/enrolments/candidates"
	cohortCandidateRoute         = "GET /api/v1/cohorts/{id}/candidates"
	forumThreadCreateRoute       = "POST /api/v1/forums/{id}/threads"
	forumPostCreateRoute         = "POST /api/v1/forum-threads/{id}/posts"
	attendanceSelfMarkRoute      = "POST /api/v1/attendance/sessions/{sessionId}/self-mark"
	feedbackSubmitRoute          = "POST /api/v1/feedback/{activityId}/submissions"
	glossaryEntryRoute           = "POST /api/v1/glossaries/{activityId}/entries"
	stickyNoteCreateRoute        = "POST /api/v1/sticky-notes/{activityId}/notes"
	stickyNoteVoteRoute          = "POST /api/v1/sticky-notes/{activityId}/notes/{noteId}/vote"
	wikiPageCreateRoute          = "POST /api/v1/wikis/{activityId}/pages"
	wikiPageUpdateRoute          = "PUT /api/v1/wikis/{activityId}/pages/{pageId}"
	lessonStartRoute             = "POST /api/v1/lessons/{activityId}/attempts"
	lessonStepRoute              = "POST /api/v1/lessons/{activityId}/attempts/{attemptId}/steps"
	workshopSubmissionWriteRoute = "PUT /api/v1/workshops/{activityId}/submission"
	workshopAssessmentWriteRoute = "PUT /api/v1/workshops/{activityId}/assessments/{assessmentId}" // #nosec G101 -- a route, not a credential
	databaseEntryCreateRoute     = "POST /api/v1/databases/{activityId}/entries"
	databaseEntryUpdateRoute     = "PUT /api/v1/databases/{activityId}/entries/{entryId}"
	imscpCreateRoute             = "POST /api/v1/courses/{courseId}/sections/{sectionId}/imscp"
	imscpUpdateRoute             = "PATCH /api/v1/imscp/{activityId}"
	imscpLaunchRoute             = "POST /api/v1/imscp/{activityId}/launch"
	scormCreateRoute             = "POST /api/v1/courses/{courseId}/sections/{sectionId}/scorm"
	scormUpdateRoute             = "PATCH /api/v1/scorm/{activityId}"
	scormLaunchRoute             = "POST /api/v1/scorm/{activityId}/launch"
	scormCommitRoute             = "POST /api/v1/scorm/{activityId}/attempts/{attemptId}/commit"
	scormTerminateRoute          = "POST /api/v1/scorm/{activityId}/attempts/{attemptId}/terminate"
	h5pCreateRoute               = "POST /api/v1/courses/{courseId}/sections/{sectionId}/h5p"
	h5pUpdateRoute               = "PATCH /api/v1/h5p/{activityId}"
	h5pLaunchRoute               = "POST /api/v1/h5p/{activityId}/launch"
	h5pStatementsRoute           = "POST /api/v1/h5p/{activityId}/statements"
	registerRoute                = "POST /api/v1/auth/register"
	resendVerificationRoute      = "POST /api/v1/auth/resend-verification"
	forgotPasswordRoute          = "POST /api/v1/auth/forgot-password" // #nosec G101 -- a route, not a credential
	resetPasswordRoute           = "POST /api/v1/auth/reset-password"  // #nosec G101 -- a route, not a credential
	oauthStartRoute              = "GET /api/v1/auth/oauth/google/start"
	oidcStartRoute               = "GET /api/v1/auth/oidc/start"
	casStartRoute                = "GET /api/v1/auth/cas/start"
	ldapLoginRoute               = "POST /api/v1/auth/ldap/login"
	calendarFeedICSRoute         = "GET /api/v1/calendar/feed/{token}.ics"
	certificateVerifyRoute       = "GET /api/v1/certificates/verify/{code}"
)

// oauthStartsPerLogin is how many attempts to sign in with Google one address
// may start for each login it may try. There is no name to count them by, and a
// whole school may share one address; each attempt only costs a key in Redis.
const oauthStartsPerLogin = 10

// lessonStepsPerEnrolment is how many steps one user may take in lessons for each
// self enrolment they may try. A page of a lesson can be a few lines, so that a
// quick reader takes many in a minute.
const lessonStepsPerEnrolment = 6

// scormCommitsPerEnrolment is how often one user may save SCORM data for each self
// enrolment they may try. The content decides when to save, after every slide for
// instance; the player puts what comes within a few seconds together.
const scormCommitsPerEnrolment = 12

// h5pReportsPerEnrolment is how often one user may report statements of H5P
// content for each self enrolment they may try. Every answer is a statement; the
// player puts what comes within a moment together.
const h5pReportsPerEnrolment = 12

// Emails a visitor may have sent to one address before they must wait.
const (
	resendsPerAddress = 3
	resendWindow      = 15 * time.Minute
)

// RateLimits are the limits of the routes where a caller could guess a secret,
// spam forum writes or mailboxes, or scrape candidate accounts. A nil Limiter
// turns them off.
type RateLimits struct {
	Limiter                 *ratelimit.Limiter
	Login                   ratelimit.Rule
	Password                ratelimit.Rule
	Enrol                   ratelimit.Rule
	CandidateSearch         ratelimit.Rule
	ForumWrite              ratelimit.Rule
	AttendanceSelfMark      ratelimit.Rule
	FeedbackSubmit          ratelimit.Rule
	GlossaryWrite           ratelimit.Rule
	StickyNoteWrite         ratelimit.Rule
	StickyNoteVote          ratelimit.Rule
	WikiWrite               ratelimit.Rule
	LessonStart             ratelimit.Rule
	LessonStep              ratelimit.Rule
	WorkshopSubmissionWrite ratelimit.Rule
	WorkshopAssessmentWrite ratelimit.Rule
	DatabaseEntryWrite      ratelimit.Rule
	// PackageUpload and PackageLaunch count per user, for every kind of
	// interactive content package together.
	PackageUpload ratelimit.Rule
	PackageLaunch ratelimit.Rule
	ScormCommit   ratelimit.Rule
	H5pStatements ratelimit.Rule
	Register      ratelimit.Rule
	// Resend counts per client address, ResendTo per recipient.
	Resend   ratelimit.Rule
	ResendTo ratelimit.Rule
	// ForgotPassword counts per client address, ForgotPasswordTo per recipient,
	// and ResetPassword per client address.
	ForgotPassword   ratelimit.Rule
	ForgotPasswordTo ratelimit.Rule
	ResetPassword    ratelimit.Rule
	// OAuthStart counts per client address (Google, OIDC, CAS starts).
	OAuthStart ratelimit.Rule
	// LdapLogin counts per client address + username; LdapLoginIP caps spraying per IP.
	LdapLogin   ratelimit.Rule
	LdapLoginIP ratelimit.Rule
	// CalendarFeedICS caps public personal .ics feed polling/token probing per IP.
	CalendarFeedICS ratelimit.Rule
	// CertificateVerify caps public certificate lookups per IP, so that codes
	// cannot be guessed by trying them out.
	CertificateVerify ratelimit.Rule
	TrustedProxies    []netip.Prefix
}

// NewRateLimits limits logins per client address and login name, password
// changes per user like logins, self enrolments, attendance self-mark PIN
// attempts, feedback responses and starts of a lesson per user and target, and
// candidate directory searches, forum writes, new glossary entries, the steps
// taken in lessons, uploads and launches of content packages, the saving of
// SCORM data and the statements of H5P content per user, to the attempts per
// minute given or a multiple of them; 0 turns one of them off.
// Registrations are limited per client address like logins, and requests for
// another verification email to half of that, and to a few per recipient.
// Attempts to sign in with Google are limited per client address too, to ten
// times as many as logins.
//
// A login is counted per address and name, so that many users behind one
// address, such as a school network, do not lock each other out. The address is
// extracted via httpserver.ClientIP using trustedProxies (empty ignores
// forwarding headers).
func NewRateLimits(limiter *ratelimit.Limiter, loginsPerMinute, enrolmentsPerMinute int, trustedProxies ...netip.Prefix) RateLimits {
	resendTo := ratelimit.Rule{Name: "resend_verification_to", Limit: resendsPerAddress, Window: resendWindow}
	forgotTo := ratelimit.Rule{Name: "forgot_password_to", Limit: resendsPerAddress, Window: resendWindow}
	if loginsPerMinute == 0 {
		resendTo.Limit = 0
		forgotTo.Limit = 0
	}
	return RateLimits{
		Limiter:                 limiter,
		Login:                   ratelimit.PerMinute("login", loginsPerMinute),
		Password:                ratelimit.PerMinute("password", loginsPerMinute),
		Enrol:                   ratelimit.PerMinute("enrol", enrolmentsPerMinute),
		CandidateSearch:         ratelimit.PerMinute("candidates", enrolmentsPerMinute*2),
		ForumWrite:              ratelimit.PerMinute("forum_write", enrolmentsPerMinute*2),
		AttendanceSelfMark:      ratelimit.PerMinute("attendance_self_mark", enrolmentsPerMinute),
		FeedbackSubmit:          ratelimit.PerMinute("feedback_submit", enrolmentsPerMinute),
		GlossaryWrite:           ratelimit.PerMinute("glossary_write", enrolmentsPerMinute*2),
		StickyNoteWrite:         ratelimit.PerMinute("sticky_note_write", enrolmentsPerMinute*2),
		StickyNoteVote:          ratelimit.PerMinute("sticky_note_vote", enrolmentsPerMinute*4),
		WikiWrite:               ratelimit.PerMinute("wiki_write", enrolmentsPerMinute*2),
		LessonStart:             ratelimit.PerMinute("lesson_start", enrolmentsPerMinute),
		LessonStep:              ratelimit.PerMinute("lesson_step", enrolmentsPerMinute*lessonStepsPerEnrolment),
		WorkshopSubmissionWrite: ratelimit.PerMinute("workshop_submission_write", enrolmentsPerMinute),
		WorkshopAssessmentWrite: ratelimit.PerMinute("workshop_assessment_write", enrolmentsPerMinute*2),
		DatabaseEntryWrite:      ratelimit.PerMinute("database_entry_write", enrolmentsPerMinute*2),
		PackageUpload:           ratelimit.PerMinute("package_upload", enrolmentsPerMinute),
		PackageLaunch:           ratelimit.PerMinute("package_launch", enrolmentsPerMinute*4),
		ScormCommit:             ratelimit.PerMinute("scorm_commit", enrolmentsPerMinute*scormCommitsPerEnrolment),
		H5pStatements:           ratelimit.PerMinute("h5p_statements", enrolmentsPerMinute*h5pReportsPerEnrolment),
		Register:                ratelimit.PerMinute("register", loginsPerMinute),
		Resend:                  ratelimit.PerMinute("resend_verification", (loginsPerMinute+1)/2),
		ResendTo:                resendTo,
		ForgotPassword:          ratelimit.PerMinute("forgot_password", (loginsPerMinute+1)/2),
		ForgotPasswordTo:        forgotTo,
		ResetPassword:           ratelimit.PerMinute("reset_password", loginsPerMinute),
		OAuthStart:              ratelimit.PerMinute("oauth_start", loginsPerMinute*oauthStartsPerLogin),
		LdapLogin:               ratelimit.PerMinute("ldap_login", loginsPerMinute),
		LdapLoginIP:             ratelimit.PerMinute("ldap_login_ip", loginsPerMinute*3),
		CalendarFeedICS:         ratelimit.PerMinute("calendar_feed_ics", loginsPerMinute*3),
		CertificateVerify:       ratelimit.PerMinute("certificate_verify", loginsPerMinute*2),
		TrustedProxies:          trustedProxies,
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
		var request struct {
			Login string `json:"login"`
		}
		peekJSON(r, &request)
		return l.Limiter.Allow(r.Context(), l.Login, loginKey(httpserver.ClientIP(r, l.TrustedProxies), request.Login))
	case registerRoute:
		return l.Limiter.Allow(r.Context(), l.Register, loginKey(httpserver.ClientIP(r, l.TrustedProxies), ""))
	case oauthStartRoute, oidcStartRoute, casStartRoute:
		return l.Limiter.Allow(r.Context(), l.OAuthStart, loginKey(httpserver.ClientIP(r, l.TrustedProxies), ""))
	case ldapLoginRoute:
		ip := httpserver.ClientIP(r, l.TrustedProxies)
		if err := l.Limiter.Allow(r.Context(), l.LdapLoginIP, loginKey(ip, "")); err != nil {
			return err
		}
		var request struct {
			Username string `json:"username"`
		}
		peekJSON(r, &request)
		return l.Limiter.Allow(r.Context(), l.LdapLogin, loginKey(ip, request.Username))
	case resendVerificationRoute:
		if err := l.Limiter.Allow(r.Context(), l.Resend, loginKey(httpserver.ClientIP(r, l.TrustedProxies), "")); err != nil {
			return err
		}
		var request struct {
			Email string `json:"email"`
		}
		peekJSON(r, &request)
		// Counted whether or not the address has an account, so that being
		// refused does not tell.
		return l.Limiter.Allow(r.Context(), l.ResendTo, loginKey("", request.Email))
	case forgotPasswordRoute:
		if err := l.Limiter.Allow(r.Context(), l.ForgotPassword, loginKey(httpserver.ClientIP(r, l.TrustedProxies), "")); err != nil {
			return err
		}
		var request struct {
			Email string `json:"email"`
		}
		peekJSON(r, &request)
		// Counted whether or not the address has an account, so rate limiting
		// never leaks account existence.
		return l.Limiter.Allow(r.Context(), l.ForgotPasswordTo, loginKey("", request.Email))
	case resetPasswordRoute:
		return l.Limiter.Allow(r.Context(), l.ResetPassword, loginKey(httpserver.ClientIP(r, l.TrustedProxies), ""))
	case calendarFeedICSRoute:
		return l.Limiter.Allow(r.Context(), l.CalendarFeedICS, loginKey(httpserver.ClientIP(r, l.TrustedProxies), ""))
	case certificateVerifyRoute:
		return l.Limiter.Allow(r.Context(), l.CertificateVerify, loginKey(httpserver.ClientIP(r, l.TrustedProxies), ""))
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
	case feedbackSubmitRoute:
		userID, signedIn := authctx.UserID(r.Context())
		if !signedIn {
			return nil
		}
		activityID, err := uuid.Parse(chi.URLParam(r, "activityId"))
		if err != nil {
			return apperr.Invalid("activityId", "must be a UUID")
		}
		return l.Limiter.Allow(r.Context(), l.FeedbackSubmit, enrolKey(userID, activityID))
	case glossaryEntryRoute:
		userID, signedIn := authctx.UserID(r.Context())
		if !signedIn {
			return nil
		}
		return l.Limiter.Allow(r.Context(), l.GlossaryWrite, userID.String())
	case stickyNoteCreateRoute:
		userID, signedIn := authctx.UserID(r.Context())
		if !signedIn {
			return nil
		}
		return l.Limiter.Allow(r.Context(), l.StickyNoteWrite, userID.String())
	case stickyNoteVoteRoute:
		userID, signedIn := authctx.UserID(r.Context())
		if !signedIn {
			return nil
		}
		return l.Limiter.Allow(r.Context(), l.StickyNoteVote, userID.String())
	case wikiPageCreateRoute, wikiPageUpdateRoute:
		userID, signedIn := authctx.UserID(r.Context())
		if !signedIn {
			return nil
		}
		return l.Limiter.Allow(r.Context(), l.WikiWrite, userID.String())
	case lessonStartRoute:
		userID, signedIn := authctx.UserID(r.Context())
		if !signedIn {
			return nil
		}
		activityID, err := uuid.Parse(chi.URLParam(r, "activityId"))
		if err != nil {
			return apperr.Invalid("activityId", "must be a UUID")
		}
		return l.Limiter.Allow(r.Context(), l.LessonStart, enrolKey(userID, activityID))
	case lessonStepRoute:
		userID, signedIn := authctx.UserID(r.Context())
		if !signedIn {
			return nil
		}
		return l.Limiter.Allow(r.Context(), l.LessonStep, userID.String())
	case workshopSubmissionWriteRoute:
		userID, signedIn := authctx.UserID(r.Context())
		if !signedIn {
			return nil
		}
		activityID, err := uuid.Parse(chi.URLParam(r, "activityId"))
		if err != nil {
			return apperr.Invalid("activityId", "must be a UUID")
		}
		return l.Limiter.Allow(r.Context(), l.WorkshopSubmissionWrite, enrolKey(userID, activityID))
	case workshopAssessmentWriteRoute:
		userID, signedIn := authctx.UserID(r.Context())
		if !signedIn {
			return nil
		}
		return l.Limiter.Allow(r.Context(), l.WorkshopAssessmentWrite, userID.String())
	case databaseEntryCreateRoute, databaseEntryUpdateRoute:
		userID, signedIn := authctx.UserID(r.Context())
		if !signedIn {
			return nil
		}
		return l.Limiter.Allow(r.Context(), l.DatabaseEntryWrite, userID.String())
	case imscpCreateRoute, imscpUpdateRoute, scormCreateRoute, scormUpdateRoute, h5pCreateRoute, h5pUpdateRoute:
		userID, signedIn := authctx.UserID(r.Context())
		if !signedIn {
			return nil
		}
		return l.Limiter.Allow(r.Context(), l.PackageUpload, userID.String())
	case imscpLaunchRoute, scormLaunchRoute, h5pLaunchRoute:
		userID, signedIn := authctx.UserID(r.Context())
		if !signedIn {
			return nil
		}
		return l.Limiter.Allow(r.Context(), l.PackageLaunch, userID.String())
	case scormCommitRoute, scormTerminateRoute:
		userID, signedIn := authctx.UserID(r.Context())
		if !signedIn {
			return nil
		}
		return l.Limiter.Allow(r.Context(), l.ScormCommit, userID.String())
	case h5pStatementsRoute:
		userID, signedIn := authctx.UserID(r.Context())
		if !signedIn {
			return nil
		}
		return l.Limiter.Allow(r.Context(), l.H5pStatements, userID.String())
	default:
		return nil
	}
}

// loginKey identifies the attempts at one login name from one address, either
// of which may be empty to count every one of them. It is a digest, so that
// Redis holds neither addresses nor names. Login names are compared the way
// people type them: case and surrounding spaces aside.
func loginKey(address, login string) string {
	sum := sha256.Sum256([]byte(address + "\x00" + strings.ToLower(strings.TrimSpace(login))))
	return hex.EncodeToString(sum[:16])
}

func enrolKey(userID, courseID uuid.UUID) string {
	return userID.String() + ":" + courseID.String()
}

// peekJSON reads the body of a request into target. It leaves the body for the
// handler as it was, a read error included; from a body that is not the JSON
// expected, target gets nothing the limits rely on.
func peekJSON(r *http.Request, target any) {
	raw, err := io.ReadAll(r.Body)
	body := io.Reader(bytes.NewReader(raw))
	if err != nil {
		body = io.MultiReader(body, failingReader{err: err})
	}
	r.Body = io.NopCloser(body)

	if err != nil {
		return
	}
	if err = json.Unmarshal(raw, target); err != nil {
		// The handler refuses the request with a proper message.
		return
	}
}

// failingReader repeats the error of the original body.
type failingReader struct{ err error }

func (f failingReader) Read([]byte) (int, error) { return 0, f.err }
