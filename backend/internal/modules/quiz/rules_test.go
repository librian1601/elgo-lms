package quiz

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
)

var start = time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)

func TestDeadline(t *testing.T) {
	t.Parallel()
	hour := int32(3600)
	soon, late := start.Add(30*time.Minute), start.Add(2*time.Hour)
	tests := []struct {
		name    string
		limit   *int32
		closeAt *time.Time
		want    *time.Time
	}{
		{name: "no limit, no close", want: nil},
		{name: "limit only", limit: &hour, want: ptr(start.Add(time.Hour))},
		{name: "close only", closeAt: &late, want: &late},
		{name: "close cuts the limit short", limit: &hour, closeAt: &soon, want: &soon},
		{name: "limit ends before close", limit: &hour, closeAt: &late, want: ptr(start.Add(time.Hour))},
		{name: "both at once", limit: &hour, closeAt: ptr(start.Add(time.Hour)), want: ptr(start.Add(time.Hour))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := deadline(start, tt.limit, tt.closeAt)
			if (got == nil) != (tt.want == nil) || (got != nil && !got.Equal(*tt.want)) {
				t.Errorf("deadline = %v, want %v", got, tt.want)
			}
			if got != nil && tt.closeAt != nil && got == tt.closeAt {
				t.Error("deadline aliases close_at")
			}
		})
	}
}

func TestIsOpen(t *testing.T) {
	t.Parallel()
	end := start.Add(time.Hour)
	tests := []struct {
		name     string
		status   string
		deadline *time.Time
		now      time.Time
		want     bool
	}{
		{name: "no deadline", status: StatusInProgress, now: end.Add(24 * time.Hour), want: true},
		{name: "before the deadline", status: StatusInProgress, deadline: &end, now: end.Add(-time.Second), want: true},
		{name: "within the grace", status: StatusInProgress, deadline: &end, now: end.Add(Grace), want: true},
		{name: "after the grace", status: StatusInProgress, deadline: &end, now: end.Add(Grace + time.Microsecond)},
		{name: "submitted", status: StatusGraded, deadline: &end, now: start},
		{name: "grading", status: StatusGrading, now: start},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := isOpen(Attempt{Status: tt.status, DeadlineAt: tt.deadline}, tt.now); got != tt.want {
				t.Errorf("isOpen = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestResultsVisible(t *testing.T) {
	t.Parallel()
	closeAt := start.Add(time.Hour)
	before, after := closeAt.Add(-time.Second), closeAt.Add(time.Second)
	tests := []struct {
		name    string
		mode    string
		closeAt *time.Time
		status  string
		now     time.Time
		want    bool
	}{
		{name: "immediately once submitted", mode: ResultsImmediately, status: StatusGraded, now: before, want: true},
		{name: "immediately while grading", mode: ResultsImmediately, status: StatusGrading, now: before, want: true},
		{name: "immediately never during the attempt", mode: ResultsImmediately, status: StatusInProgress, now: after},
		{name: "after_close before close", mode: ResultsAfterClose, closeAt: &closeAt, status: StatusGraded, now: before},
		{name: "after_close at close", mode: ResultsAfterClose, closeAt: &closeAt, status: StatusGraded, now: closeAt, want: true},
		{name: "after_close after close", mode: ResultsAfterClose, closeAt: &closeAt, status: StatusGraded, now: after, want: true},
		{name: "after_close without close", mode: ResultsAfterClose, status: StatusGraded, now: after.Add(1000 * time.Hour)},
		{name: "after_close in progress", mode: ResultsAfterClose, closeAt: &closeAt, status: StatusInProgress, now: after},
		{name: "never", mode: ResultsNever, closeAt: &closeAt, status: StatusGraded, now: after},
		{name: "unknown mode", mode: "sometimes", status: StatusGraded, now: after},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := resultsVisible(tt.mode, tt.closeAt, tt.status, tt.now); got != tt.want {
				t.Errorf("resultsVisible = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCheckWindow(t *testing.T) {
	t.Parallel()
	openAt, closeAt := start, start.Add(time.Hour)
	settings := Settings{OpenAt: &openAt, CloseAt: &closeAt}
	for now, code := range map[time.Time]string{
		openAt.Add(-time.Second):  CodeQuizNotOpen,
		openAt:                    "",
		closeAt.Add(-time.Second): "",
		closeAt:                   CodeQuizClosed,
	} {
		if got := conflictCode(checkWindow(settings, now)); got != code {
			t.Errorf("checkWindow at %s = %q, want %q", now, got, code)
		}
	}
	if err := checkWindow(Settings{}, start); err != nil {
		t.Errorf("an always open quiz: %v", err)
	}
}

func TestNormalizeSettings(t *testing.T) {
	t.Parallel()
	valid := Settings{MaxAttempts: 1, ShowResultsMode: ResultsAfterClose, MaxScore: 100}
	wib := time.FixedZone("WIB", 7*3600)
	openAt := time.Date(2026, 12, 10, 15, 0, 0, 1500, wib)
	got, err := normalizeSettings(Settings{
		MaxAttempts: 1, ShowResultsMode: ResultsNever, MaxScore: 10, OpenAt: &openAt,
	})
	if err != nil || got.OpenAt.Location() != time.UTC || got.OpenAt.Nanosecond() != 1000 {
		t.Fatalf("normalizeSettings = %+v, %v", got, err)
	}
	if _, err = normalizeSettings(Settings{MaxAttempts: UnlimitedAttempts, ShowResultsMode: ResultsNever, MaxScore: 10}); err != nil {
		t.Errorf("unlimited attempts: %v", err)
	}

	tests := []struct {
		name  string
		edit  func(s *Settings)
		field string
	}{
		{name: "zero time limit", edit: func(s *Settings) { s.TimeLimitSeconds = ptr(int32(0)) }, field: "time_limit_seconds"},
		{name: "time limit over a year", edit: func(s *Settings) { s.TimeLimitSeconds = ptr(int32(maxTimeLimit + 1)) }, field: "time_limit_seconds"},
		{name: "negative attempts", edit: func(s *Settings) { s.MaxAttempts = -1 }, field: "max_attempts"},
		{name: "101 attempts", edit: func(s *Settings) { s.MaxAttempts = 101 }, field: "max_attempts"},
		{name: "unknown mode", edit: func(s *Settings) { s.ShowResultsMode = "later" }, field: "show_results_mode"},
		{name: "unknown grading method", edit: func(s *Settings) { s.GradingMethod = "median" }, field: "grading_method"},
		{name: "unknown exam mode", edit: func(s *Settings) { s.ExamMode = "kiosk" }, field: "exam_mode"},
		{name: "exam mode in capitals", edit: func(s *Settings) { s.ExamMode = "STRICT" }, field: "exam_mode"},
		{name: "zero max score", edit: func(s *Settings) { s.MaxScore = 0 }, field: "max_score"},
		{name: "close before open", edit: func(s *Settings) {
			s.OpenAt, s.CloseAt = ptr(start), ptr(start.Add(-time.Minute))
		}, field: "close_at"},
		{name: "NUL in instructions", edit: func(s *Settings) { s.Instructions = "\x00" }, field: "instructions"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			settings := valid
			tt.edit(&settings)
			if _, err := normalizeSettings(settings); invalidField(err) != tt.field {
				t.Errorf("normalizeSettings = %v, want field %q", err, tt.field)
			}
		})
	}
}

func TestNormalizeSettingsSanitizesInstructionsAndGradingMethods(t *testing.T) {
	t.Parallel()
	for _, method := range []string{GradingMethodHighest, GradingMethodAverage, GradingMethodFirst, GradingMethodLast} {
		got, err := normalizeSettings(Settings{
			MaxAttempts: 0, GradingMethod: method, ShowResultsMode: ResultsImmediately, MaxScore: 100,
		})
		if err != nil || got.GradingMethod != method {
			t.Fatalf("method %q: got %+v, err %v", method, got, err)
		}
	}

	// Sanitize WYSIWYG HTML: allow safe inline course media, strip scripts/SVG/external images.
	mediaURL := "/api/v1/course-media/01950000-0000-7000-8000-000000000010.png"
	raw := `<p>Bacalah <strong>petunjuk</strong> ini.</p><img src="` + mediaURL + `" alt="diagram"><script>alert(1)</script><img src="https://evil.example/a.png"><svg onload="alert(2)"></svg>`
	got, err := normalizeSettings(Settings{
		Instructions: raw, MaxAttempts: 2, GradingMethod: GradingMethodAverage, ShowResultsMode: ResultsImmediately, MaxScore: 100,
	})
	if err != nil {
		t.Fatalf("normalizeSettings valid html: %v", err)
	}
	if !strings.Contains(got.Instructions, "<strong>petunjuk</strong>") || !strings.Contains(got.Instructions, mediaURL) {
		t.Errorf("safe html/media lost: %q", got.Instructions)
	}
	if strings.Contains(got.Instructions, "script") || strings.Contains(got.Instructions, "evil.example") || strings.Contains(got.Instructions, "<svg") {
		t.Errorf("unsafe markup survived: %q", got.Instructions)
	}

	// Empty HTML paragraphs collapse cleanly to empty string.
	blank, err := normalizeSettings(Settings{
		Instructions: "<p>   </p><p><br></p>", MaxAttempts: 1, ShowResultsMode: ResultsImmediately, MaxScore: 100,
	})
	if err != nil || blank.Instructions != "" {
		t.Errorf("blank html instructions = %q, err %v; want empty", blank.Instructions, err)
	}

	// Legacy Markdown stays intact.
	md := "**Perhatian**\n- Jawab semua soal"
	legacy, err := normalizeSettings(Settings{
		Instructions: md, MaxAttempts: 1, ShowResultsMode: ResultsImmediately, MaxScore: 100,
	})
	if err != nil || legacy.Instructions != md {
		t.Errorf("legacy markdown = %q, err %v", legacy.Instructions, err)
	}
}

func TestNormalizeSettingsExamMode(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		mode string
		want string
	}{
		{name: "omitted defaults to standard", mode: "", want: ExamModeStandard},
		{name: "standard", mode: ExamModeStandard, want: ExamModeStandard},
		{name: "strict", mode: ExamModeStrict, want: ExamModeStrict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := normalizeSettings(Settings{
				MaxAttempts: 1, ExamMode: tt.mode, ShowResultsMode: ResultsAfterClose, MaxScore: 100,
			})
			if err != nil || got.ExamMode != tt.want {
				t.Errorf("normalizeSettings(exam_mode %q) = %q, %v; want %q", tt.mode, got.ExamMode, err, tt.want)
			}
		})
	}
}

func TestNormalizeFilter(t *testing.T) {
	t.Parallel()
	got, err := normalizeFilter(QuestionFilter{Kind: KindEssay, Tag: " Algebra ", Search: ` 100%_\ `})
	if err != nil || got.Tag != "algebra" || got.Search != `100\%\_\\` {
		t.Errorf("normalizeFilter = %+v, %v", got, err)
	}
	if _, err = normalizeFilter(QuestionFilter{Kind: "poll"}); invalidField(err) != "kind" {
		t.Errorf("unknown kind: %v", err)
	}
}

func TestCheckAwarded(t *testing.T) {
	t.Parallel()
	for points, field := range map[float64]string{
		0: "", 2.5: "", 5: "", -0.01: "points_awarded", 5.01: "points_awarded", 1.234: "points_awarded",
	} {
		if got := invalidField(checkAwarded(points, 5)); got != field {
			t.Errorf("checkAwarded(%v) = %q, want %q", points, got, field)
		}
	}
}

// reverse is a deterministic shuffle.
func reverse(n int, swap func(i, j int)) error {
	for i := range n / 2 {
		swap(i, n-1-i)
	}
	return nil
}

func TestBuildSlots(t *testing.T) {
	t.Parallel()
	q1, q2, q3 := uuid.New(), uuid.New(), uuid.New()
	byID := map[uuid.UUID]Question{
		q1: {ID: q1, Kind: KindMCQ, Payload: Payload{Options: options("a", "b", "c")}},
		q2: {ID: q2, Kind: KindEssay},
		// q3 was deleted.
	}
	listed := []QuizQuestion{{QuestionID: q1, Points: 1}, {QuestionID: q2, Points: 2.5}, {QuestionID: q3, Points: 1}}

	plain, err := buildSlots(listed, byID, Settings{}, nil, reverse)
	if err != nil || len(plain) != 2 || plain[0].QuestionID != q1 || plain[1].Points != 2.5 ||
		!slices.Equal(plain[0].Options, []string{"a", "b", "c"}) || plain[1].Options != nil {
		t.Fatalf("slots = %+v, %v", plain, err)
	}

	shuffled, err := buildSlots(listed, byID, Settings{ShuffleQuestions: true, ShuffleOptions: true}, nil, reverse)
	if err != nil || shuffled[0].QuestionID != q2 || shuffled[1].QuestionID != q1 ||
		!slices.Equal(shuffled[1].Options, []string{"c", "b", "a"}) {
		t.Fatalf("shuffled slots = %+v, %v", shuffled, err)
	}
}

func TestCryptoShuffleIsAPermutation(t *testing.T) {
	t.Parallel()
	values := []int{1, 2, 3, 4, 5, 6, 7, 8}
	shuffled := slices.Clone(values)
	if err := cryptoShuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] }); err != nil {
		t.Fatal(err)
	}
	slices.Sort(shuffled)
	if !slices.Equal(shuffled, values) {
		t.Errorf("shuffle lost values: %v", shuffled)
	}
}

func TestRealtimeNames(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	if got, ok := attemptOfRoom(realtime.AttemptRoom(id)); !ok || got != id {
		t.Errorf("attemptOfRoom(%q) = %v, %v", realtime.AttemptRoom(id), got, ok)
	}
	for _, room := range []string{realtime.QuizRoom(id), "attempt:not-a-uuid", ""} {
		if _, ok := attemptOfRoom(room); ok {
			t.Errorf("attemptOfRoom(%q) accepted it", room)
		}
	}
	for reason, want := range map[string]string{
		ReasonStudent: realtime.ReasonSubmitted, ReasonInstructor: realtime.ReasonInstructor,
		ReasonTimeExpired: realtime.ReasonTimeExpired, "": realtime.ReasonTimeExpired,
	} {
		if got := signalReason(reason); got != want {
			t.Errorf("signalReason(%q) = %q, want %q", reason, got, want)
		}
	}
	if SocketPath(id) != "/api/v1/ws/quiz-attempts/"+id.String() {
		t.Errorf("SocketPath = %s", SocketPath(id))
	}
}
