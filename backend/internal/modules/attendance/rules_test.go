package attendance

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestVerifySelfMarkCodeAndWindow(t *testing.T) {
	t.Parallel()

	pin := "482910"
	if !verifySelfMarkCode(nil, "") {
		t.Error("nil expected PIN rejected empty input")
	}
	if !verifySelfMarkCode(&pin, "482910") {
		t.Error("exact PIN rejected")
	}
	if !verifySelfMarkCode(&pin, " 482910 ") {
		t.Error("trimmed PIN rejected")
	}
	if verifySelfMarkCode(&pin, "482911") {
		t.Error("wrong PIN accepted")
	}
	if verifySelfMarkCode(&pin, "") {
		t.Error("empty PIN accepted when PIN is set")
	}

	start := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	sess := Session{StartsAt: start, EndsAt: end, AllowSelfMark: true}
	if isSelfMarkOpen(sess, start.Add(-time.Second)) {
		t.Error("open before starts_at")
	}
	if !isSelfMarkOpen(sess, start) {
		t.Error("not open at starts_at")
	}
	if !isSelfMarkOpen(sess, end) {
		t.Error("not open at ends_at")
	}
	if isSelfMarkOpen(sess, end.Add(time.Second)) {
		t.Error("open after ends_at")
	}
	sess.AllowSelfMark = false
	if isSelfMarkOpen(sess, start.Add(10*time.Minute)) {
		t.Error("open when allow_self_mark is false")
	}
}

func TestAttendanceRate(t *testing.T) {
	t.Parallel()

	if got := attendanceRate(0, 0, 0, 0); got != 0 {
		t.Errorf("empty rate = %v, want 0", got)
	}
	if got := attendanceRate(3, 1, 1, 0); got != 100 {
		t.Errorf("no absences rate = %v, want 100", got)
	}
	if got := attendanceRate(2, 0, 0, 1); got != 66.7 {
		t.Errorf("2/3 rate = %v, want 66.7", got)
	}
}

func TestAttendanceSafeCellAndCSV(t *testing.T) {
	t.Parallel()

	for _, payload := range []string{"=1+1", "+cmd", "-2+3", "@SUM(A1)", "\t=1", "\r=1"} {
		if got := SafeCell(payload); !strings.HasPrefix(got, "'") {
			t.Errorf("SafeCell(%q) = %q, want leading apostrophe", payload, got)
		}
	}

	sID := uuid.New()
	uID := uuid.New()
	sessions := []Session{{
		ID:       sID,
		Title:    "=Pertemuan 1",
		StartsAt: time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC),
		EndsAt:   time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC),
	}}
	students := []StudentSummary{{
		UserID:         uID,
		Username:       "@student1",
		FullName:       "-Budi",
		Email:          "+budi@example.test",
		PresentCount:   1,
		AttendanceRate: 100,
	}}
	records := []Record{{
		SessionID: sID,
		UserID:    uID,
		Status:    StatusPresent,
	}}

	var buf bytes.Buffer
	if err := WriteCSV(&buf, sessions, students, records); err != nil {
		t.Fatalf("WriteCSV: %v", err)
	}
	out := buf.String()
	if !strings.HasPrefix(out, utf8BOM) {
		t.Error("missing UTF-8 BOM")
	}
	for _, want := range []string{"'=Pertemuan 1", "'@student1", "'-Budi", "'+budi@example.test", ",present,1,0,0,0,0,100.0"} {
		if !strings.Contains(out, want) {
			t.Errorf("CSV missing %q:\n%s", want, out)
		}
	}
}
