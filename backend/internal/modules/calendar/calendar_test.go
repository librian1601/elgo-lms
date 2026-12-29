package calendar

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func TestRenderICSRFC5545Compliance(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 9, 1, 8, 0, 0, 0, time.UTC)
	end := now.Add(90 * time.Minute)
	courseID := uuid.New()
	actID := uuid.New()

	longUnicodeTitle := "Ujian Tengah Periode — Pengantar Algoritma & Struktur Data; Bagian 1, 2\\3 — 日本語とالعربية dan teks panjang sekali untuk menguji pelipatan 75 oktet UTF-8"
	events := []Event{
		{
			ID:          "assignment_due:" + actID.String(),
			SourceType:  SourceAssignmentDue,
			Title:       longUnicodeTitle,
			Description: "Baris pertama; koma, backslash \\ dan\nbaris kedua\r\nbaris ketiga\x00kontrol",
			StartsAt:    now,
			EndsAt:      &end,
			CourseID:    &courseID,
			CourseCode:  "CS101",
			CourseTitle: "Algoritma & Struktur Data",
			ActivityID:  &actID,
			LinkURL:     "/courses/" + courseID.String() + "/activities/" + actID.String(),
		},
	}

	raw := string(RenderICS("Universitas Contoh", "https://lms.example.edu", now, events))

	if !strings.HasPrefix(raw, "BEGIN:VCALENDAR\r\n") {
		t.Fatalf("missing BEGIN:VCALENDAR CRLF header")
	}
	if !strings.HasSuffix(raw, "END:VCALENDAR\r\n") {
		t.Fatalf("missing END:VCALENDAR CRLF trailer")
	}
	if !strings.Contains(raw, "PRODID:-//elgo-lms//Academic Calendar//EN\r\n") {
		t.Errorf("missing expected PRODID")
	}
	// Ensure zero bare LF (every \n must be preceded by \r).
	withoutCRLF := strings.ReplaceAll(raw, "\r\n", "")
	if strings.ContainsAny(withoutCRLF, "\r\n") {
		t.Errorf("found bare CR or LF outside CRLF line endings")
	}

	// Verify every physical line is <= 75 octets and valid UTF-8.
	lines := strings.Split(strings.TrimSuffix(raw, "\r\n"), "\r\n")
	for idx, line := range lines {
		if len(line) > 75 {
			t.Errorf("line %d exceeds 75 octets (%d bytes): %q", idx+1, len(line), line)
		}
		if !utf8.ValidString(line) {
			t.Errorf("line %d split a UTF-8 rune: %q", idx+1, line)
		}
	}

	// Unfold per RFC 5545 §3.1 and assert escaped values + UTC timestamps.
	unfolded := strings.ReplaceAll(raw, "\r\n ", "")
	if !strings.Contains(unfolded, "DTSTART:20260901T080000Z\r\n") {
		t.Errorf("missing UTC DTSTART in %q", unfolded)
	}
	if !strings.Contains(unfolded, "DTEND:20260901T093000Z\r\n") {
		t.Errorf("missing UTC DTEND in %q", unfolded)
	}
	if !strings.Contains(unfolded, `UID:assignment_due-`+actID.String()+`@elgo-lms`) {
		t.Errorf("missing deterministic UID")
	}
	if !strings.Contains(unfolded, `Bagian 1\, 2\\3`) || !strings.Contains(unfolded, `Data\; Bagian`) {
		t.Errorf("RFC 5545 escaping not applied in SUMMARY: %q", unfolded)
	}
	if !strings.Contains(unfolded, `backslash \\ dan\nbaris kedua\nbaris ketiga`) {
		t.Errorf("RFC 5545 newline/escape not applied in DESCRIPTION: %q", unfolded)
	}
	if strings.ContainsRune(unfolded, 0) {
		t.Errorf("control char NUL leaked into ICS output")
	}
}

type fakeTokenStore struct {
	byUser map[uuid.UUID]FeedTokenRecord
}

func (f *fakeTokenStore) GetFeedTokenByUser(_ context.Context, userID uuid.UUID) (FeedTokenRecord, error) {
	rec, ok := f.byUser[userID]
	if !ok {
		return FeedTokenRecord{}, apperr.ErrNotFound
	}
	return rec, nil
}

func (f *fakeTokenStore) UpsertFeedToken(_ context.Context, userID uuid.UUID, tokenHash string) (FeedTokenRecord, error) {
	now := time.Now().UTC()
	rec := FeedTokenRecord{UserID: userID, TokenHash: tokenHash, CreatedAt: now, UpdatedAt: now}
	f.byUser[userID] = rec
	return rec, nil
}

func (f *fakeTokenStore) DeleteFeedToken(_ context.Context, userID uuid.UUID) error {
	delete(f.byUser, userID)
	return nil
}

func (f *fakeTokenStore) GetFeedUserByTokenHash(_ context.Context, tokenHash string) (uuid.UUID, error) {
	for uid, rec := range f.byUser {
		if rec.TokenHash == tokenHash {
			return uid, nil
		}
	}
	return uuid.Nil, apperr.ErrNotFound
}

type fakeUserChecker struct{ active map[uuid.UUID]bool }

func (f fakeUserChecker) IsUserActive(_ context.Context, userID uuid.UUID) (bool, error) {
	return f.active[userID], nil
}

type fakeCalendarSources struct {
	courses     []CourseSummary
	activities  []ActivitySummary
	assignments []AssignmentDueItem
	quizzes     []QuizWindowItem
	attendance  []AttendanceSessionItem
	agenda      []PortalAgendaItem
}

func (f fakeCalendarSources) ListUserCourses(context.Context, uuid.UUID) ([]CourseSummary, error) {
	return f.courses, nil
}
func (f fakeCalendarSources) ListActivities(context.Context, []uuid.UUID, []string) ([]ActivitySummary, error) {
	return f.activities, nil
}
func (f fakeCalendarSources) ListAssignmentsDue(context.Context, []uuid.UUID, time.Time, time.Time) ([]AssignmentDueItem, error) {
	return f.assignments, nil
}
func (f fakeCalendarSources) ListQuizWindows(context.Context, []uuid.UUID, time.Time, time.Time) ([]QuizWindowItem, error) {
	return f.quizzes, nil
}
func (f fakeCalendarSources) ListAttendanceSessions(context.Context, []uuid.UUID, time.Time, time.Time) ([]AttendanceSessionItem, error) {
	return f.attendance, nil
}
func (f fakeCalendarSources) ListPortalAgenda(context.Context, time.Time, time.Time) ([]PortalAgendaItem, error) {
	return f.agenda, nil
}

func TestServiceVisibilitySpanAndTokenLifecycle(t *testing.T) {
	t.Parallel()

	userID := uuid.New()
	courseID := uuid.New()
	visibleSec := uuid.New()
	hiddenSec := uuid.New()
	visibleAct := uuid.New()
	hiddenAct := uuid.New()
	hiddenSecAct := uuid.New()
	agendaID := uuid.New()

	base := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	src := fakeCalendarSources{
		courses: []CourseSummary{{
			ID:                courseID,
			Code:              "MATH101",
			Title:             "Calculus",
			CanViewHidden:     false,
			VisibleSectionIDs: map[uuid.UUID]struct{}{visibleSec: {}},
		}},
		activities: []ActivitySummary{
			{ID: visibleAct, CourseID: courseID, SectionID: visibleSec, Kind: "assignment", Title: "Visible HW", IsVisible: true},
			{ID: hiddenAct, CourseID: courseID, SectionID: visibleSec, Kind: "assignment", Title: "Hidden HW", IsVisible: false},
			{ID: hiddenSecAct, CourseID: courseID, SectionID: hiddenSec, Kind: "assignment", Title: "Hidden Section HW", IsVisible: true},
		},
		assignments: []AssignmentDueItem{
			{ActivityID: visibleAct, DueAt: base},
			{ActivityID: hiddenAct, DueAt: base.Add(time.Hour)},
			{ActivityID: hiddenSecAct, DueAt: base.Add(2 * time.Hour)},
		},
		agenda: []PortalAgendaItem{
			{ID: agendaID, Title: "Orientation", StartsAt: base.Add(3 * time.Hour)},
		},
	}

	tokens := &fakeTokenStore{byUser: map[uuid.UUID]FeedTokenRecord{}}
	users := fakeUserChecker{active: map[uuid.UUID]bool{userID: true}}
	svc := NewService(Dependencies{
		Tokens:       tokens,
		Users:        users,
		Courses:      src,
		Activities:   src,
		Assignments:  src,
		Quizzes:      src,
		Attendance:   src,
		PortalAgenda: src,
	})
	svc.now = func() time.Time { return base }

	// Visibility check for learner: only Visible HW + Orientation returned.
	fromStr := "2026-10-01"
	toStr := "2026-10-31"
	got, err := svc.ListEvents(t.Context(), userID, ListQuery{From: &fromStr, To: &toStr})
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	if len(got.Items) != 2 {
		t.Fatalf("got %d items, want 2: %+v", len(got.Items), got.Items)
	}
	if got.Items[0].Title != "Visible HW" || got.Items[1].Title != "Orientation" {
		t.Errorf("unexpected items: %+v", got.Items)
	}

	// Course filter excludes portal agenda.
	byCourse, err := svc.ListEvents(t.Context(), userID, ListQuery{From: &fromStr, To: &toStr, CourseID: &courseID})
	if err != nil {
		t.Fatalf("ListEvents(courseFilter): %v", err)
	}
	if len(byCourse.Items) != 1 || byCourse.Items[0].Title != "Visible HW" {
		t.Errorf("expected only Visible HW under course filter, got %+v", byCourse.Items)
	}

	// Date span > 180 days rejected.
	farTo := "2027-06-01"
	if _, spanErr := svc.ListEvents(t.Context(), userID, ListQuery{From: &fromStr, To: &farTo}); !errors.Is(spanErr, apperr.ErrValidation) {
		t.Errorf("span > 180d err = %v, want ErrValidation", spanErr)
	}

	// Token rotate -> render -> rotate invalidates old -> inactive user rejected -> revoke.
	first, err := svc.RotateFeedToken(t.Context(), userID)
	if err != nil {
		t.Fatalf("RotateFeedToken: %v", err)
	}
	if !strings.HasPrefix(first.FeedURL, "/api/v1/calendar/feed/") || !strings.HasSuffix(first.FeedURL, ".ics") {
		t.Errorf("unexpected FeedURL: %q", first.FeedURL)
	}
	ics, err := svc.RenderFeedICS(t.Context(), first.Token)
	if err != nil || !strings.Contains(string(ics), "Visible HW") {
		t.Fatalf("RenderFeedICS failed: err=%v", err)
	}

	second, err := svc.RotateFeedToken(t.Context(), userID)
	if err != nil {
		t.Fatalf("RotateFeedToken(2): %v", err)
	}
	if _, err := svc.RenderFeedICS(t.Context(), first.Token); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("old token should fail with ErrNotFound, got %v", err)
	}
	if _, err := svc.RenderFeedICS(t.Context(), second.Token); err != nil {
		t.Errorf("new token should succeed, got %v", err)
	}

	users.active[userID] = false
	if _, err := svc.RenderFeedICS(t.Context(), second.Token); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("inactive user feed should fail with ErrNotFound, got %v", err)
	}
	users.active[userID] = true

	if err := svc.RevokeFeedToken(t.Context(), userID); err != nil {
		t.Fatalf("RevokeFeedToken: %v", err)
	}
	if _, err := svc.RenderFeedICS(t.Context(), second.Token); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("revoked token should fail with ErrNotFound, got %v", err)
	}
}
