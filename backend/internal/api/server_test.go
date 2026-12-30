package api

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/assignment"
	"github.com/librian1601/elgo-lms/backend/internal/modules/attendance"
	"github.com/librian1601/elgo-lms/backend/internal/modules/audit"
	"github.com/librian1601/elgo-lms/backend/internal/modules/calendar"
	"github.com/librian1601/elgo-lms/backend/internal/modules/certificate"
	"github.com/librian1601/elgo-lms/backend/internal/modules/choice"
	"github.com/librian1601/elgo-lms/backend/internal/modules/cohort"
	"github.com/librian1601/elgo-lms/backend/internal/modules/completion"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/coursetransfer"
	"github.com/librian1601/elgo-lms/backend/internal/modules/database"
	"github.com/librian1601/elgo-lms/backend/internal/modules/feedback"
	"github.com/librian1601/elgo-lms/backend/internal/modules/forum"
	"github.com/librian1601/elgo-lms/backend/internal/modules/glossary"
	"github.com/librian1601/elgo-lms/backend/internal/modules/gradebook"
	"github.com/librian1601/elgo-lms/backend/internal/modules/h5p"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/modules/imscp"
	"github.com/librian1601/elgo-lms/backend/internal/modules/lesson"
	"github.com/librian1601/elgo-lms/backend/internal/modules/notification"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
	"github.com/librian1601/elgo-lms/backend/internal/modules/scorm"
	"github.com/librian1601/elgo-lms/backend/internal/modules/site"
	"github.com/librian1601/elgo-lms/backend/internal/modules/stickynotes"
	"github.com/librian1601/elgo-lms/backend/internal/modules/system"
	"github.com/librian1601/elgo-lms/backend/internal/modules/theme"
	"github.com/librian1601/elgo-lms/backend/internal/modules/trash"
	"github.com/librian1601/elgo-lms/backend/internal/modules/wiki"
	"github.com/librian1601/elgo-lms/backend/internal/modules/workshop"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/worker"
)

// rejectAll accepts no token, so no request can reach a protected handler.
type rejectAll struct{}

func (rejectAll) AuthenticateSession(context.Context, string) (iam.Caller, error) {
	return iam.Caller{}, apperr.ErrUnauthorized
}

var pathParam = regexp.MustCompile(`\{[^}]+\}`)

// Every route anonymous callers may not use must reject requests without a valid
// token, and optional routes must reject a bad one. The handlers have no
// dependencies, so reaching one would fail the test.
func TestRoutesRequireAuthentication(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.DiscardHandler)
	router := chi.NewRouter()
	Mount(router, NewServer(system.NewHandler(nil, nil, logger), iam.NewHandler(nil, false),
		cohort.NewHandler(nil), course.NewHandler(nil), coursetransfer.NewHandler(nil, logger),
		activity.NewHandler(nil, logger), assignment.NewHandler(nil, logger), quiz.NewHandler(nil),
		gradebook.NewHandler(nil), theme.NewHandler(nil, logger), site.NewHandler(nil), forum.NewHandler(nil),
		choice.NewHandler(nil), attendance.NewHandler(nil), feedback.NewHandler(nil),
		glossary.NewHandler(nil), stickynotes.NewHandler(nil), wiki.NewHandler(nil), lesson.NewHandler(nil),
		workshop.NewHandler(nil, logger), database.NewHandler(nil, logger),
		imscp.NewHandler(nil, logger), scorm.NewHandler(nil, logger), h5p.NewHandler(nil, logger),
		completion.NewHandler(nil), calendar.NewHandler(nil), notification.NewHandler(nil), certificate.NewHandler(nil), audit.NewHandler(nil, logger),
		worker.NewHandler(nil, nil), trash.NewHandler(nil), nil),
		rejectAll{}, RateLimits{}, logger)

	registered := map[string]bool{}
	protected := 0
	err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		registered[method+" "+route] = true
		// The installer has its own server, mounted only in Setup Mode.
		if strings.HasPrefix(route, "/api/v1/install") {
			t.Errorf("Live Mode registers the installer route %s %s", method, route)
		}
		headers := []string{"", "Bearer ", "Bearer not-a-token", "Basic dXNlcjpwYXNz"}
		switch routeAccess[method+" "+route] {
		case iam.AccessPublic:
			return nil
		case iam.AccessOptional:
			// Without the header the request is anonymous and allowed.
			headers = headers[1:]
		case iam.AccessRequired, iam.AccessSession:
			protected++
		}
		path := pathParam.ReplaceAllStringFunc(route, func(param string) string {
			if param == "{versionNumber}" {
				return "1"
			}
			return uuid.NewString()
		})
		for _, authorization := range headers {
			req := httptest.NewRequestWithContext(t.Context(), method, path, nil)
			if authorization != "" {
				req.Header.Set("Authorization", authorization)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized || rec.Header().Get("WWW-Authenticate") == "" {
				t.Errorf("%s %s with %q = %d", method, route, authorization, rec.Code)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	// 103 before the 11 protected operations of M6B-03: upload course media,
	// 5 folder operations, and 5 book chapter operations (getCourseMedia is optional).
	// 114 before the 19 protected operations of M6B-04 Slice 1: 13 forum operations and
	// the 6 portal writes (both portal listings are optional).
	// 133 before the 18 protected operations of M6B-04 Slice 2: 5 choice operations and
	// 13 attendance operations.
	// 151 before the 5 protected operations of M6C-01: 4 question-category operations
	// and bulk move questions.
	// 156 before the 3 protected operations of M6C-02: import preview, import execute,
	// and multi-format export.
	// 159 before the 9 protected operations of M6C-03: async user import, 2 background
	// job endpoints, and 6 activity completion / prerequisite endpoints.
	// 168 before the 4 protected operations of M6C-04: proctor snapshot, proctor
	// WS ticket, single-attempt force-submit, and extend-time.
	// 172 before the 1 protected operation of M6C-05: admin live cluster status.
	// 181 before the 4 protected operations of quiz authoring: start and
	// discard a preview, repaginate, and attempt stats.
	// 185 before the 4 protected operations of dynamic language packs: list,
	// upsert, patch, and delete under /api/v1/admin/languages (bundle is optional).
	// 189 before the 7 protected operations of the recycle bin: list, restore,
	// purge, empty, read and change the retention, and start a storage cleanup.
	// 196 before the 5 protected operations of quiz sub-tests: create, update,
	// delete and reorder them, and export the attempts as CSV.
	// 201 before the 1 protected operation of the question bank: bulk delete.
	// 202 before the 7 protected operations of SMTP and self-registration: read,
	// change and test the SMTP settings, read and change the registration
	// settings, and approve and reject a registration (the 4 of /api/v1/auth are
	// public).
	// 209 before the 21 protected operations of M7-01 Wave 2A: 11 feedback
	// operations and 10 glossary operations.
	// 230 before the 22 protected operations of M7-01 Wave 2B: 11 sticky notes
	// operations and 11 wiki operations.
	// 252 before the 14 protected operations of M7-02 Wave 3A: 3 lesson operations,
	// 5 on its pages, and 6 on its attempts.
	// 266 before the 22 protected operations of M7-02 Wave 3B: Workshop CRUD, phase,
	// criteria, submissions, allocations, peer assessments, grading, and CSV export.
	// 288 before the 14 protected operations of M7-02 Wave 3C: Database CRUD, fields,
	// field reorder, entries CRUD, approval, and dynamic CSV export.
	// 302 before the 5 protected operations of M7-03 Wave 4A: create, read, update
	// and launch an IMS Content Package, and record progress in it.
	// 307 before the 8 protected operations of M7-03 Wave 4B: create, read, update
	// and launch a SCORM package, commit and terminate an attempt, and list and
	// export the attempts.
	// 315 before the 7 protected operations of M7-03 Wave 4C: create, read, update
	// and launch an H5P activity, record statements, and list and export the
	// results.
	// 322 before the 2 protected operations of M7-04a: list and update admin
	// legal pages (forgot-password, reset-password, and public legal page are public).
	// 324 before the 2 protected operations of M7-04b: test OIDC settings and
	// test LDAP settings (oidc/start, oidc/callback, ldap/login, cas/start, and
	// cas/callback are public).
	// 326 before the 5 protected operations of M7-05: delete quiz attempt,
	// bulk-delete quiz attempts, clone course, export .elgo backup, and restore .elgo backup.
	// 331 before the 2 protected operations of M7-06: quiz item analysis report
	// and exam report export (CSV/XLSX/PDF).
	// 333 before the 12 protected operations of M7-07: PATCH /api/v1/admin/site,
	// 4 calendar endpoints (/events + GET/POST/DELETE /feed-token; .ics feed is
	// public token-authenticated), and 7 notification endpoints (list,
	// unread-count, mark read, read-all, GET/PUT preferences, realtime-ticket).
	// 345 before the 13 protected operations of M7-08: read, save and preview the
	// certificate template, read, upload and delete its background, list and issue
	// the certificates of a course, revoke, reinstate and download one, and the
	// caller's own certificates in all courses and in one (verifying a code is public).
	// 358 before the 2 protected operations of M7-09: list the audit log and
	// export it as CSV.
	// 360 before the 1 protected operation of M7-10: move an activity.
	// 361 before the 5 protected operations of M7-11: read the home page as an
	// administrator, save its draft, publish and reset it, and upload an image
	// (the home page visitors see and its images are public).
	if protected != 366 {
		t.Errorf("protected routes = %d, want 366", protected)
	}
	for route := range routeAccess {
		if !registered[route] {
			t.Errorf("anonymous route %q is not registered", route)
		}
	}
}
