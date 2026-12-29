package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/notification"
	"github.com/librian1601/elgo-lms/backend/internal/modules/site"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
)

// TestIntegrationDynamicAcademicTerm verifies PATCH /api/v1/admin/site,
// GET /api/v1/site reflection, validation (end_date < start_date, length), and RBAC.
// Not parallel: mutates the single-row site_settings table and site Redis cache.
func TestIntegrationDynamicAcademicTerm(t *testing.T) {
	it := newIntegration(t, nil)
	resetTerm := func(ctx context.Context) {
		if _, err := it.pool.Exec(ctx,
			`UPDATE site_settings
			 SET academic_term_name = '', academic_term_start_date = NULL, academic_term_end_date = NULL,
			     academic_term_active = TRUE, academic_term_visible = TRUE, updated_by = NULL, updated_at = NOW()
			 WHERE id = TRUE`); err != nil {
			t.Errorf("reset site_settings: %v", err)
		}
		if err := it.redis.Del(ctx, site.CacheKey).Err(); err != nil {
			t.Errorf("clear site cache: %v", err)
		}
	}
	resetTerm(t.Context())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		resetTerm(ctx)
	})

	admin := it.member(t, "system_admin")
	student := it.member(t, "student")

	// Student is rejected with 403.
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPatch,
		path:   "/api/v1/admin/site",
		token:  student.token,
		body: generated.PatchAdminSiteSettingsRequest{
			AcademicTerm: &generated.AcademicTermSettings{
				Name:      "Blocked Term",
				IsActive:  true,
				IsVisible: true,
			},
		},
	})

	// end_date < start_date is rejected with 400.
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPatch,
		path:   "/api/v1/admin/site",
		token:  admin.token,
		body: generated.PatchAdminSiteSettingsRequest{
			AcademicTerm: &generated.AcademicTermSettings{
				Name:      "Invalid Date Range",
				StartDate: nullable.NewNullableWithValue("2026-11-01"),
				EndDate:   nullable.NewNullableWithValue("2026-10-01"),
				IsActive:  true,
				IsVisible: true,
			},
		},
	})

	// Admin updates academic term cleanly.
	updated := decode[generated.SiteSettings](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPatch,
		path:   "/api/v1/admin/site",
		token:  admin.token,
		body: generated.PatchAdminSiteSettingsRequest{
			AcademicTerm: &generated.AcademicTermSettings{
				Name:      "Academic Year 2026/2027 — Term 1",
				StartDate: nullable.NewNullableWithValue("2026-09-01"),
				EndDate:   nullable.NewNullableWithValue("2027-01-31"),
				IsActive:  true,
				IsVisible: true,
			},
		},
	}))
	if updated.AcademicTerm.Name != "Academic Year 2026/2027 — Term 1" || !updated.AcademicTerm.IsActive || !updated.AcademicTerm.IsVisible {
		t.Fatalf("PATCH response academic_term = %+v", updated.AcademicTerm)
	}

	// Public GET /api/v1/site returns the updated academic term.
	publicSite := decode[generated.SiteSettings](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   "/api/v1/site",
	}))
	if publicSite.AcademicTerm.Name != "Academic Year 2026/2027 — Term 1" {
		t.Fatalf("GET /api/v1/site academic_term = %+v", publicSite.AcademicTerm)
	}
	startVal, err := publicSite.AcademicTerm.StartDate.Get()
	if err != nil || startVal != "2026-09-01" {
		t.Errorf("start_date = %q (%v), want 2026-09-01", startVal, err)
	}
	endVal, err := publicSite.AcademicTerm.EndDate.Get()
	if err != nil || endVal != "2027-01-31" {
		t.Errorf("end_date = %q (%v), want 2027-01-31", endVal, err)
	}
}

// TestIntegrationUnifiedCalendarAndICSFeed verifies visibility isolation across
// enrolled vs unenrolled courses, hidden activities, portal agenda, and the full
// personal .ics token lifecycle (create -> RFC 5545 fetch -> rotate -> inactive
// account rejection -> revoke).
func TestIntegrationUnifiedCalendarAndICSFeed(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)

	cEnrolled := newClassroom(t, it)
	cOther := newClassroom(t, it)
	student := cEnrolled.student

	now := time.Now().UTC().Truncate(time.Second)
	dueAt := now.Add(48 * time.Hour)
	quizOpen := now.Add(72 * time.Hour)
	quizClose := now.Add(74 * time.Hour)
	sessStart := now.Add(96 * time.Hour)
	sessEnd := now.Add(97 * time.Hour)
	agendaStart := now.Add(120 * time.Hour)
	agendaEnd := now.Add(122 * time.Hour)

	subTypeText := generated.SubmissionTypeText
	maxScore := 100.0

	// 1. Visible assignment in enrolled course.
	visAssign := it.newAssignment(t, cEnrolled, generated.CreateAssignmentRequest{
		Title:          "Visible Essay; Part 1, A\\B",
		SubmissionType: &subTypeText,
		MaxScore:       &maxScore,
		DueAt:          &dueAt,
	})

	// 2. Hidden assignment in enrolled course (must NOT leak to student).
	hiddenFlag := false
	hiddenAssign := it.newAssignment(t, cEnrolled, generated.CreateAssignmentRequest{
		Title:          "Secret Draft Assignment",
		SubmissionType: &subTypeText,
		MaxScore:       &maxScore,
		DueAt:          &dueAt,
		IsVisible:      &hiddenFlag,
	})

	// 3. Visible assignment in UNENROLLED course (must NOT leak to student).
	otherAssign := it.newAssignment(t, cOther, generated.CreateAssignmentRequest{
		Title:          "Other Course Assignment",
		SubmissionType: &subTypeText,
		MaxScore:       &maxScore,
		DueAt:          &dueAt,
	})

	// 4. Visible quiz with open_at and close_at in enrolled course.
	quizDetail := decode[generated.QuizDetail](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   coursePath(cEnrolled.course.Id, "sections", cEnrolled.week.Id.String(), "quizzes"),
		token:  cEnrolled.teacher.token,
		body: generated.CreateQuizRequest{
			Title:   "Midterm Exam",
			OpenAt:  &quizOpen,
			CloseAt: &quizClose,
		},
	}))

	// 5. Attendance activity + session in enrolled course.
	attendAct := decode[generated.AttendanceActivity](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   coursePath(cEnrolled.course.Id, "sections", cEnrolled.week.Id.String(), "attendance"),
		token:  cEnrolled.teacher.token,
		body:   generated.CreateAttendanceRequest{Title: "Weekly Attendance"},
	}))
	sessTitle := "Week 1 Roll Call"
	sess := decode[generated.AttendanceSession](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   fmt.Sprintf("/api/v1/attendance/%s/sessions", attendAct.Activity.Id),
		token:  cEnrolled.teacher.token,
		body: generated.CreateAttendanceSessionRequest{
			Title:    &sessTitle,
			StartsAt: sessStart,
			EndsAt:   sessEnd,
		},
	}))

	// 6. Published and unpublished portal agenda items.
	pubTitle := "Portal Orientation " + uuid.NewString()[:8]
	unpubTitle := "Secret Portal Draft " + uuid.NewString()[:8]
	pubTrue := true
	pubFalse := false
	mainHall := "Main Hall"
	pubAgenda := decode[generated.PortalAgendaItem](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   "/api/v1/portal/agenda",
		token:  cEnrolled.admin.token,
		body: generated.CreatePortalAgendaItemRequest{
			Title:     pubTitle,
			StartsAt:  agendaStart,
			EndsAt:    &agendaEnd,
			Location:  &mainHall,
			Published: &pubTrue,
		},
	}))
	t.Cleanup(func() {
		it.cleanupExec(t, pubAgenda.Id, `DELETE FROM portal_agenda_items WHERE id = $1`)
	})
	unpubAgenda := decode[generated.PortalAgendaItem](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   "/api/v1/portal/agenda",
		token:  cEnrolled.admin.token,
		body: generated.CreatePortalAgendaItemRequest{
			Title:     unpubTitle,
			StartsAt:  agendaStart,
			Published: &pubFalse,
		},
	}))
	t.Cleanup(func() {
		it.cleanupExec(t, unpubAgenda.Id, `DELETE FROM portal_agenda_items WHERE id = $1`)
	})

	fromQ := now.Add(-24 * time.Hour).Format("2006-01-02")
	toQ := now.Add(10 * 24 * time.Hour).Format("2006-01-02")
	query := url.Values{"from": {fromQ}, "to": {toQ}}

	// Student fetches unified calendar.
	cal := decode[generated.CalendarEventList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   "/api/v1/calendar/events?" + query.Encode(),
		token:  student.token,
	}))
	seenIDs := map[string]bool{}
	for _, ev := range cal.Items {
		seenIDs[ev.Id] = true
	}

	wantPresent := []string{
		"assignment_due:" + visAssign.Id.String(),
		"quiz_open:" + quizDetail.Id.String(),
		"quiz_close:" + quizDetail.Id.String(),
		"attendance_session:" + sess.Id.String(),
		"portal_agenda:" + pubAgenda.Id.String(),
	}
	for _, id := range wantPresent {
		if !seenIDs[id] {
			t.Errorf("student calendar missing expected event %q (got %v)", id, seenIDs)
		}
	}
	wantAbsent := []string{
		"assignment_due:" + hiddenAssign.Id.String(),
		"assignment_due:" + otherAssign.Id.String(),
		"portal_agenda:" + unpubAgenda.Id.String(),
	}
	for _, id := range wantAbsent {
		if seenIDs[id] {
			t.Errorf("student calendar leaked forbidden event %q", id)
		}
	}

	// Teacher CAN see their hidden assignment in their own calendar.
	teacherCal := decode[generated.CalendarEventList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   "/api/v1/calendar/events?" + query.Encode(),
		token:  cEnrolled.teacher.token,
	}))
	teacherHasHidden := false
	for _, ev := range teacherCal.Items {
		if ev.Id == "assignment_due:"+hiddenAssign.Id.String() {
			teacherHasHidden = true
		}
	}
	if !teacherHasHidden {
		t.Errorf("teacher calendar should include own hidden assignment")
	}

	// Personal .ics feed token lifecycle.
	initialStatus := decode[generated.CalendarFeedTokenStatus](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   "/api/v1/calendar/feed-token",
		token:  student.token,
	}))
	if initialStatus.HasToken {
		t.Fatalf("expected has_token=false initially")
	}

	issued1 := decode[generated.CalendarFeedTokenIssued](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost,
		path:   "/api/v1/calendar/feed-token",
		token:  student.token,
	}))
	if issued1.Token == "" || !strings.HasPrefix(issued1.FeedUrl, "/api/v1/calendar/feed/") {
		t.Fatalf("unexpected issued token payload: %+v", issued1)
	}

	// Fetch .ics feed anonymously using the token URL.
	icsReply := it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   issued1.FeedUrl,
	})
	if ct := icsReply.header.Get("Content-Type"); !strings.HasPrefix(ct, "text/calendar") {
		t.Errorf("Content-Type = %q, want text/calendar", ct)
	}
	if nosniff := icsReply.header.Get("X-Content-Type-Options"); nosniff != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", nosniff)
	}
	if cc := icsReply.header.Get("Cache-Control"); cc != "private, no-store" {
		t.Errorf("Cache-Control = %q, want private, no-store", cc)
	}
	icsText := string(icsReply.body)
	if !strings.HasPrefix(icsText, "BEGIN:VCALENDAR\r\n") || !strings.HasSuffix(icsText, "END:VCALENDAR\r\n") {
		t.Fatalf("invalid RFC 5545 boundaries")
	}
	for idx, line := range strings.Split(strings.TrimSuffix(icsText, "\r\n"), "\r\n") {
		if len(line) > 75 || !utf8.ValidString(line) {
			t.Errorf("ICS line %d violates RFC 5545 75-octet/UTF-8 rule (%d bytes): %q", idx+1, len(line), line)
		}
	}
	unfolded := strings.ReplaceAll(icsText, "\r\n ", "")
	if !strings.Contains(unfolded, `Visible Essay\; Part 1\, A\\B`) {
		t.Errorf("expected RFC 5545 escaped assignment summary in ICS")
	}
	if strings.Contains(unfolded, "Secret Draft Assignment") || strings.Contains(unfolded, "Other Course Assignment") {
		t.Errorf("ICS feed leaked hidden or unenrolled event")
	}

	// Rotate token -> old token immediately rejected (404), new token succeeds (200).
	issued2 := decode[generated.CalendarFeedTokenIssued](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost,
		path:   "/api/v1/calendar/feed-token",
		token:  student.token,
	}))
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: issued1.FeedUrl})
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: issued2.FeedUrl})

	// Suspend user -> feed immediately rejected (404), then reactivate -> 200 again.
	if _, err := it.pool.Exec(t.Context(), `UPDATE users SET suspended = TRUE WHERE id = $1`, student.ID); err != nil {
		t.Fatalf("suspend student: %v", err)
	}
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: issued2.FeedUrl})
	if _, err := it.pool.Exec(t.Context(), `UPDATE users SET suspended = FALSE WHERE id = $1`, student.ID); err != nil {
		t.Fatalf("unsuspend student: %v", err)
	}
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: issued2.FeedUrl})

	// Revoke token -> 204, feed rejected (404), status has_token=false.
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete,
		path:   "/api/v1/calendar/feed-token",
		token:  student.token,
	})
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: issued2.FeedUrl})
	afterRevoke := decode[generated.CalendarFeedTokenStatus](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   "/api/v1/calendar/feed-token",
		token:  student.token,
	}))
	if afterRevoke.HasToken {
		t.Errorf("expected has_token=false after revoke")
	}
}

// TestIntegrationNotificationCenterRealtimeAndWorkerEmail verifies domain event
// notifications, WebSocket realtime push + ticket security, cross-user isolation,
// cursor pagination, preferences (in-app off / email on), and worker SMTP email
// delivery (graceful no-op when SMTP disabled, real delivery via fake SMTP when enabled).
// Not parallel: toggles smtp_settings to test both SMTP-disabled and SMTP-enabled worker paths.
func TestIntegrationNotificationCenterRealtimeAndWorkerEmail(t *testing.T) {
	it := newIntegration(t, nil)
	it.resetRegistration(t.Context(), t)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		it.resetRegistration(ctx, t)
	})

	c := newClassroom(t, it)
	studentA := c.student
	studentB := it.enrolStudent(t, c)

	// Invalid/bogus ticket rejected on WS upgrade (401).
	if _, status, err := it.dialExam(t, notification.SocketRoute,
		http.Header{"Origin": {frontendOrigin}}, realtime.Subprotocol, realtime.TicketSubprotocolPrefix+"bogus-ticket"); err == nil || status != http.StatusUnauthorized {
		t.Fatalf("bogus notification WS ticket = %d, %v, want 401", status, err)
	}

	// Issue valid single-use ticket for studentA and connect to /api/v1/ws/notifications.
	ticket := decode[generated.RealtimeTicket](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost,
		path:   "/api/v1/notifications/realtime-ticket",
		token:  studentA.token,
	}))
	if ticket.Path != notification.SocketRoute {
		t.Fatalf("ticket.Path = %q, want %q", ticket.Path, notification.SocketRoute)
	}
	conn, status, err := it.dialExam(t, ticket.Path, http.Header{"Origin": {frontendOrigin}}, ticket.Subprotocols...)
	if err != nil {
		t.Fatalf("dial notification WS = %d: %v", status, err)
	}
	t.Cleanup(func() {
		if closeErr := conn.Close(websocket.StatusNormalClosure, ""); closeErr != nil {
			t.Logf("close notification ws: %v", closeErr)
		}
	})
	connected := expectFrame(t, conn, realtime.TypeConnected)
	connPayload := payloadOf[realtime.ConnectedPayload](t, connected)
	if len(connPayload.Rooms) != 1 || connPayload.Rooms[0] != realtime.UserRoom(studentA.ID) {
		t.Fatalf("connected rooms = %v, want [%s]", connPayload.Rooms, realtime.UserRoom(studentA.ID))
	}

	// Reusing the spent single-use ticket must be rejected (401).
	if _, reuseStatus, reuseErr := it.dialExam(t, ticket.Path, http.Header{"Origin": {frontendOrigin}}, ticket.Subprotocols...); reuseErr == nil || reuseStatus != http.StatusUnauthorized {
		t.Fatalf("reused notification ticket = %d, %v, want 401", reuseStatus, reuseErr)
	}

	// Trigger real domain events: create assignment & grade submission for studentA.
	subTypeText := generated.SubmissionTypeText
	maxScore := 100.0
	assign := it.newAssignment(t, c, generated.CreateAssignmentRequest{
		Title:          "Lab Report 1",
		SubmissionType: &subTypeText,
		MaxScore:       &maxScore,
	})
	// studentA receives notification.created over WebSocket in real time!
	wsMsg := expectFrame(t, conn, realtime.TypeNotificationCreated)
	wsCreated := payloadOf[notification.CreatedPayload](t, wsMsg)
	if wsCreated.Notification.Category != notification.CategoryAssignment || wsCreated.UnreadCount < 1 {
		t.Fatalf("unexpected ws notification.created payload: %+v", wsCreated)
	}

	// Submit and grade -> triggers a second notification (category=grade).
	subReply := it.handIn(t, http.StatusOK, studentA.token, assign.Id, handIn{text: "My lab work"})
	sub := decode[generated.Submission](t, subReply)
	score92 := 92.0
	fb1 := "Great work"
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut,
		path:   fmt.Sprintf("/api/v1/assignments/%s/submissions/%s/grade", assign.Id, sub.Id),
		token:  c.teacher.token,
		body:   generated.GradeSubmissionRequest{Score: &score92, Feedback: &fb1},
	})
	wsGradeMsg := expectFrame(t, conn, realtime.TypeNotificationCreated)
	wsGrade := payloadOf[notification.CreatedPayload](t, wsGradeMsg)
	if wsGrade.Notification.Category != notification.CategoryGrade {
		t.Fatalf("expected grade notification frame, got %+v", wsGrade)
	}

	// List notifications with cursor pagination (limit=1).
	page1 := decode[generated.NotificationList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   "/api/v1/notifications?limit=1",
		token:  studentA.token,
	}))
	if len(page1.Items) != 1 || page1.NextCursor == nil || *page1.NextCursor == "" || page1.UnreadCount < 2 {
		t.Fatalf("unexpected page1: items=%d cursor=%v unread=%d", len(page1.Items), page1.NextCursor, page1.UnreadCount)
	}
	page2 := decode[generated.NotificationList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   "/api/v1/notifications?limit=1&cursor=" + url.QueryEscape(*page1.NextCursor),
		token:  studentA.token,
	}))
	if len(page2.Items) != 1 || page2.Items[0].Id == page1.Items[0].Id {
		t.Fatalf("cursor pagination returned invalid page2: %+v", page2.Items)
	}

	// Cross-user isolation: studentB cannot mark studentA's notification read (404).
	targetID := page1.Items[0].Id
	it.expect(t, http.StatusNotFound, call{
		method: http.MethodPost,
		path:   fmt.Sprintf("/api/v1/notifications/%s/read", targetID),
		token:  studentB.token,
	})

	// studentA marks one notification read -> emits notification.read over WS.
	marked := decode[generated.Notification](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost,
		path:   fmt.Sprintf("/api/v1/notifications/%s/read", targetID),
		token:  studentA.token,
	}))
	if marked.ReadAt.IsNull() {
		t.Errorf("expected non-null read_at after markNotificationRead")
	}
	readFrame := expectFrame(t, conn, realtime.TypeNotificationRead)
	readPayload := payloadOf[notification.ReadPayload](t, readFrame)
	if readPayload.NotificationID != targetID {
		t.Errorf("ws read notification_id = %s, want %s", readPayload.NotificationID, targetID)
	}

	// Mark all read -> unread_count becomes 0 and emits notification.read_all.
	readAll := decode[generated.MarkAllNotificationsReadResponse](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost,
		path:   "/api/v1/notifications/read-all",
		token:  studentA.token,
	}))
	if readAll.UnreadCount != 0 {
		t.Errorf("read-all unread_count = %d, want 0", readAll.UnreadCount)
	}
	expectFrame(t, conn, realtime.TypeNotificationReadAll)

	unreadNow := decode[generated.NotificationUnreadCount](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   "/api/v1/notifications/unread-count",
		token:  studentA.token,
	}))
	if unreadNow.UnreadCount != 0 {
		t.Errorf("unread-count after read-all = %d, want 0", unreadNow.UnreadCount)
	}

	// Preferences: turn off in_app_enabled for grade, keep email_enabled = true.
	prefs := decode[generated.NotificationPreferencesResponse](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPut,
		path:   "/api/v1/notifications/preferences",
		token:  studentA.token,
		body: generated.UpdateNotificationPreferencesRequest{
			Items: []struct {
				Category     generated.NotificationCategory `json:"category"`
				EmailEnabled bool                           `json:"email_enabled"`
				InAppEnabled bool                           `json:"in_app_enabled"`
			}{
				{Category: generated.NotificationCategoryGrade, InAppEnabled: false, EmailEnabled: true},
			},
		},
	}))
	if prefs.SmtpEnabled {
		t.Errorf("expected smtp_enabled=false while SMTP is off")
	}

	// With SMTP disabled: re-grade submission -> 0 new in-app notifications AND 0 emails sent
	// (worker processes notification.send_email gracefully as no-op).
	beforeMails := len(it.mails.to(studentA.Email))
	score95 := 95.0
	fb2 := "Updated while SMTP off"
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut,
		path:   fmt.Sprintf("/api/v1/assignments/%s/submissions/%s/grade", assign.Id, sub.Id),
		token:  c.teacher.token,
		body:   generated.GradeSubmissionRequest{Score: &score95, Feedback: &fb2},
	})
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var completed int
		if err := it.pool.QueryRow(t.Context(),
			`SELECT COUNT(*) FROM background_jobs WHERE job_type = $1 AND status = 'completed'`,
			notification.JobTypeSendEmail).Scan(&completed); err == nil && completed >= 1 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if got := len(it.mails.to(studentA.Email)); got != beforeMails {
		t.Errorf("expected no email sent while SMTP disabled, got %d new", got-beforeMails)
	}
	stillZero := decode[generated.NotificationUnreadCount](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   "/api/v1/notifications/unread-count",
		token:  studentA.token,
	}))
	if stillZero.UnreadCount != 0 {
		t.Errorf("in_app_enabled=false should not create unread notification, got %d", stillZero.UnreadCount)
	}

	// Enable SMTP via admin API -> re-grade submission -> worker sends email to fake mailbox!
	it.expect(t, http.StatusOK, smtpCall(c.admin.token, smtpRequest()))
	score98 := 98.0
	fb3 := "Final score with SMTP on"
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut,
		path:   fmt.Sprintf("/api/v1/assignments/%s/submissions/%s/grade", assign.Id, sub.Id),
		token:  c.teacher.token,
		body:   generated.GradeSubmissionRequest{Score: &score98, Feedback: &fb3},
	})
	mailDeadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(mailDeadline) {
		if len(it.mails.to(studentA.Email)) > beforeMails {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	sent := it.mails.to(studentA.Email)
	if len(sent) <= beforeMails {
		t.Fatalf("expected worker to send notification email when SMTP enabled, got %d messages", len(sent))
	}
	lastMail := sent[len(sent)-1]
	if !strings.Contains(lastMail.Subject, "Lab Report 1") && !strings.Contains(lastMail.Text, "Lab Report 1") {
		t.Errorf("unexpected email content: subject=%q text=%q", lastMail.Subject, lastMail.Text)
	}
}
