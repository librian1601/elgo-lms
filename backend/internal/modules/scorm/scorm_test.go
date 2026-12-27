package scorm

import (
	"errors"
	"maps"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imsmanifest"
)

func ptr[T any](v T) *T { return &v }

func TestCheckValues(t *testing.T) {
	t.Parallel()
	many := map[string]string{}
	for i := range maxCommitKeys + 1 {
		many["cmi.interactions."+strconv.Itoa(i)+".id"] = "x"
	}
	for name, tt := range map[string]struct {
		version string
		values  map[string]string
		ok      bool
	}{
		"nothing": {Version12, nil, true},
		"1.2 session": {Version12, map[string]string{
			"cmi.core.lesson_status": "not attempted", "cmi.core.score.raw": "85.5", "cmi.core.score.min": "", "cmi.core.score.max": "100",
			"cmi.core.session_time": "0000:05:30.25", "cmi.core.lesson_location": "=slide-3", "cmi.core.exit": "suspend",
			"cmi.suspend_data": strings.Repeat("x", maxSuspendData), "cmi.comments": "Bagus 🙂",
			"cmi.interactions.0.id": "q1", "cmi.interactions.0.correct_responses.0.pattern": "a", "cmi.objectives.12.score.raw": "3",
			"cmi.student_preference.audio": "-1",
		}, true},
		"2004 session": {Version2004, map[string]string{
			"cmi.completion_status": "incomplete", "cmi.success_status": "unknown", "cmi.score.scaled": "-0.25", "cmi.score.raw": ".5",
			"cmi.session_time": "P1DT2H3M4.5S", "cmi.location": "", "cmi.exit": "normal", "cmi.progress_measure": "1.0",
			"cmi.comments_from_learner.0.comment": "x", "cmi.learner_preference.language": "id", "cmi.objectives.0.success_status": "passed",
		}, true},
		"1.2 status":        {Version12, map[string]string{"cmi.core.lesson_status": "done"}, false},
		"1.2 exit":          {Version12, map[string]string{"cmi.core.exit": "normal"}, false},
		"1.2 score":         {Version12, map[string]string{"cmi.core.score.raw": "80%"}, false},
		"1.2 exponent":      {Version12, map[string]string{"cmi.core.score.raw": "1e3"}, false},
		"1.2 NaN":           {Version12, map[string]string{"cmi.core.score.raw": "NaN"}, false},
		"1.2 huge score":    {Version12, map[string]string{"cmi.core.score.raw": "99999999999"}, false},
		"1.2 time":          {Version12, map[string]string{"cmi.core.session_time": "PT5M"}, false},
		"1.2 other version": {Version12, map[string]string{"cmi.score.scaled": "1"}, false},
		"2004 completion":   {Version2004, map[string]string{"cmi.completion_status": "passed"}, false},
		"2004 success":      {Version2004, map[string]string{"cmi.success_status": "completed"}, false},
		"2004 scaled":       {Version2004, map[string]string{"cmi.score.scaled": "1.01"}, false},
		"2004 blank score":  {Version2004, map[string]string{"cmi.score.raw": ""}, false},
		"2004 time":         {Version2004, map[string]string{"cmi.session_time": "00:05:30"}, false},
		"2004 empty time":   {Version2004, map[string]string{"cmi.session_time": "PT"}, false},
		"2004 progress":     {Version2004, map[string]string{"cmi.progress_measure": "-0.1"}, false},
		"identity":          {Version12, map[string]string{"cmi.core.student_id": "someone"}, false},
		"total time":        {Version2004, map[string]string{"cmi.total_time": "PT9H"}, false},
		"credit":            {Version2004, map[string]string{"cmi.credit": "no-credit"}, false},
		"keyword":           {Version12, map[string]string{"cmi.interactions._count": "3"}, false},
		"navigation":        {Version2004, map[string]string{"adl.nav.request": "continue"}, false},
		"not an element":    {Version12, map[string]string{"cmi.interactions.0.<script>": "x"}, false},
		"leading zero":      {Version12, map[string]string{"cmi.interactions.007.id": "x"}, false},
		"long key":          {Version12, map[string]string{"cmi.interactions." + strings.Repeat("a", 300): "x"}, false},
		"long suspend data": {Version12, map[string]string{"cmi.suspend_data": strings.Repeat("x", maxSuspendData+1)}, false},
		"long value":        {Version12, map[string]string{"cmi.core.lesson_location": strings.Repeat("ü", maxValueBytes/2+1)}, false},
		"NUL":               {Version12, map[string]string{"cmi.suspend_data": "a\x00b"}, false},
		"broken UTF-8":      {Version12, map[string]string{"cmi.suspend_data": "a\xff"}, false},
		"too many":          {Version12, many, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := checkValues(tt.version, tt.values)
			if tt.ok != (err == nil) || (err != nil && !errors.Is(err, apperr.ErrValidation)) {
				t.Errorf("checkValues = %v, want ok %t", err, tt.ok)
			}
			if err != nil && strings.Contains(err.Error(), "<script>") {
				t.Errorf("the message repeats what the content sent: %v", err)
			}
		})
	}
}

func TestTimes(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		m       model
		value   string
		seconds float64
	}{
		{model12, "00:05:30", 330},
		{model12, "0100:00:00.5", 360000.5},
		{model12, "9999:59:59", maxTotalSeconds},
		{model2004, "PT5M30S", 330},
		{model2004, "PT1H0.25S", 3600.25},
		{model2004, "P1Y2M3DT4H", 365*86400 + 60*86400 + 3*86400 + 4*3600},
		{model2004, "P999999999Y", maxTotalSeconds},
	} {
		if got, ok := tt.m.parseTime(tt.value); !ok || got != min(tt.seconds, maxTotalSeconds) {
			t.Errorf("parseTime(%q) = %v, %t, want %v", tt.value, got, ok, tt.seconds)
		}
	}
	for _, bad := range []string{"", "P", "PT", "P1DT", "5M", "PT-5M", "PT5M30", "P1W"} {
		if got, ok := model2004.parseTime(bad); ok {
			t.Errorf("parseTime(%q) = %v", bad, got)
		}
	}
	// A total is written as the content can read it back.
	for _, m := range []model{model12, model2004} {
		entries := map[string]string{m.sessionTime: m.formatTime(330), m.totalTime: m.formatTime(3725)}
		added := m.addTime(entries)
		total, ok := m.parseTime(entries[m.totalTime])
		if added != 330 || !ok || total != 4055 || len(entries) != 1 {
			t.Errorf("addTime = %d, entries %v", added, entries)
		}
		if added = m.addTime(entries); added != 0 {
			t.Errorf("the session was counted twice: %d", added)
		}
	}
	if got := formatClock(3661); got != "1:01:01" {
		t.Errorf("formatClock = %q", got)
	}
}

func itemOf(sco imsmanifest.SCO) imsmanifest.SCORMItem {
	return imsmanifest.SCORMItem{ID: "a", Title: "A", Href: "a.html", SCO: &sco}
}

func TestReadState(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		m                   model
		sco                 imsmanifest.SCO
		entries             map[string]string
		completion, success string
		score               *float64
	}{
		"1.2 untouched":  {model12, imsmanifest.SCO{}, nil, "not attempted", "unknown", nil},
		"1.2 passed":     {model12, imsmanifest.SCO{}, map[string]string{model12.status: "passed", model12.raw: "85", model12.max: "100"}, "completed", "passed", ptr(42.5)},
		"1.2 failed":     {model12, imsmanifest.SCO{}, map[string]string{model12.status: "failed", model12.raw: "20", model12.max: "100"}, "incomplete", "failed", ptr(10.0)},
		"1.2 completed":  {model12, imsmanifest.SCO{}, map[string]string{model12.status: "completed", model12.raw: ""}, "completed", "unknown", nil},
		"1.2 browsed":    {model12, imsmanifest.SCO{}, map[string]string{model12.status: "browsed"}, "incomplete", "unknown", nil},
		"2004 untouched": {model2004, imsmanifest.SCO{}, nil, "not attempted", "unknown", nil},
		"2004 as reported": {model2004, imsmanifest.SCO{}, map[string]string{
			model2004.completion: "completed", model2004.success: "failed", model2004.scaled: "0.333",
		}, "completed", "failed", ptr(16.65)},
		"2004 negative": {model2004, imsmanifest.SCO{}, map[string]string{model2004.scaled: "-0.5"}, "not attempted", "unknown", ptr(0.0)},
		"2004 passing score reached": {model2004, imsmanifest.SCO{PassingScore: ptr(0.8)}, map[string]string{
			model2004.completion: "incomplete", model2004.scaled: "0.8",
		}, "incomplete", "passed", ptr(40.0)},
		"2004 passing score missed": {model2004, imsmanifest.SCO{PassingScore: ptr(0.8)}, map[string]string{
			model2004.completion: "completed", model2004.success: "passed", model2004.scaled: "0.79",
		}, "completed", "failed", ptr(39.5)},
		"2004 score still growing": {model2004, imsmanifest.SCO{PassingScore: ptr(0.8)}, map[string]string{
			model2004.completion: "incomplete", model2004.scaled: "0.1",
		}, "incomplete", "unknown", ptr(5.0)},
		"2004 threshold reached": {model2004, imsmanifest.SCO{CompletionThreshold: ptr(0.5)}, map[string]string{
			model2004.completion: "incomplete", model2004.progress: "0.5",
		}, "completed", "unknown", nil},
		"2004 threshold missed": {model2004, imsmanifest.SCO{CompletionThreshold: ptr(0.5)}, map[string]string{
			model2004.completion: "completed", model2004.progress: "0.4",
		}, "incomplete", "unknown", nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := tt.m.readState(itemOf(tt.sco), tt.entries, 50)
			if got.Completion != tt.completion || got.Success != tt.success || number(got.Score) != number(tt.score) {
				t.Errorf("readState = %s, %s, %s", got.Completion, got.Success, number(got.Score))
			}
		})
	}
}

func TestNormalize(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		state SCOState
		want  *float64
	}{
		"nothing":          {SCOState{}, nil},
		"scaled first":     {SCOState{Scaled: ptr(0.5), Raw: ptr(9.0), Min: ptr(0.0), Max: ptr(10.0)}, ptr(100.0)},
		"range":            {SCOState{Raw: ptr(15.0), Min: ptr(10.0), Max: ptr(20.0)}, ptr(100.0)},
		"range from 0":     {SCOState{Raw: ptr(15.0), Max: ptr(20.0)}, ptr(150.0)},
		"above the range":  {SCOState{Raw: ptr(30.0), Min: ptr(10.0), Max: ptr(20.0)}, ptr(200.0)},
		"below the range":  {SCOState{Raw: ptr(5.0), Min: ptr(10.0), Max: ptr(20.0)}, ptr(0.0)},
		"empty range":      {SCOState{Raw: ptr(5.0), Min: ptr(10.0), Max: ptr(10.0)}, ptr(5.0)},
		"raw":              {SCOState{Raw: ptr(85.0)}, ptr(85.0)},
		"raw, too much":    {SCOState{Raw: ptr(850.0)}, ptr(200.0)},
		"raw, negative":    {SCOState{Raw: ptr(-3.0)}, ptr(0.0)},
		"rounded to 1e-4s": {SCOState{Raw: ptr(1.0), Max: ptr(3.0)}, ptr(66.6667)},
	} {
		if got := normalize(tt.state, 200); number(got) != number(tt.want) {
			t.Errorf("%s: normalize = %s, want %s", name, number(got), number(tt.want))
		}
	}
}

func TestSettle(t *testing.T) {
	t.Parallel()
	mastery := imsmanifest.SCO{MasteryScore: ptr(80.0)}
	for name, tt := range map[string]struct {
		m       model
		sco     imsmanifest.SCO
		entries map[string]string
		bySCO   bool
		want    string
	}{
		"1.2 finished without a status": {model12, imsmanifest.SCO{}, map[string]string{}, true, "completed"},
		"1.2 suspended":                 {model12, imsmanifest.SCO{}, map[string]string{model12.exit: "suspend"}, true, "incomplete"},
		"1.2 closed by the learner":     {model12, imsmanifest.SCO{}, map[string]string{model12.status: "not attempted"}, false, "incomplete"},
		"1.2 keeps its status":          {model12, imsmanifest.SCO{}, map[string]string{model12.status: "incomplete"}, true, "incomplete"},
		"1.2 mastered":                  {model12, mastery, map[string]string{model12.status: "completed", model12.raw: "80"}, true, "passed"},
		"1.2 not mastered":              {model12, mastery, map[string]string{model12.raw: "79.9"}, true, "failed"},
		"1.2 no score to compare":       {model12, mastery, map[string]string{model12.status: "completed"}, true, "completed"},
		"1.2 decided by the content":    {model12, mastery, map[string]string{model12.status: "passed", model12.raw: "10"}, true, "passed"},
		"2004 finished, unknown":        {model2004, imsmanifest.SCO{}, map[string]string{model2004.completion: "unknown", model2004.exit: "normal"}, true, "completed"},
		"2004 suspended":                {model2004, imsmanifest.SCO{}, map[string]string{model2004.exit: "suspend"}, true, "incomplete"},
		"2004 keeps its status":         {model2004, imsmanifest.SCO{}, map[string]string{model2004.completion: "completed"}, false, "completed"},
	} {
		tt.m.settle(tt.sco, tt.entries, tt.bySCO)
		if got := tt.entries[tt.m.status] + tt.entries[tt.m.completion]; got != tt.want {
			t.Errorf("%s: status = %q, want %q", name, got, tt.want)
		}
	}
}

func TestRollUp(t *testing.T) {
	t.Parallel()
	state := func(completion, success string, score *float64) SCOState {
		return SCOState{Completion: completion, Success: success, Raw: score, Score: score}
	}
	done, passed, failed := state("completed", "unknown", nil), state("completed", "passed", ptr(80.0)), state("incomplete", "failed", ptr(20.0))
	untouched, begun := state("not attempted", "unknown", nil), state("incomplete", "unknown", ptr(5.0))
	for name, tt := range map[string]struct {
		states              []SCOState
		completion, success string
		score, raw          string
		finished            bool
	}{
		"one passed":           {[]SCOState{passed}, "completed", "passed", "80", "80", true},
		"one failed":           {[]SCOState{failed}, "incomplete", "failed", "20", "20", true},
		"one begun":            {[]SCOState{begun}, "incomplete", "unknown", "5", "5", false},
		"one unknown":          {[]SCOState{state("unknown", "unknown", nil)}, "unknown", "unknown", "", "", false},
		"none touched":         {[]SCOState{untouched, untouched}, "not attempted", "unknown", "", "", false},
		"one of two":           {[]SCOState{passed, untouched}, "incomplete", "unknown", "80", "80", false},
		"failed, one is left":  {[]SCOState{failed, begun}, "incomplete", "unknown", "12.5", "", false},
		"both done":            {[]SCOState{done, passed}, "completed", "passed", "80", "80", true},
		"both without results": {[]SCOState{done, done}, "completed", "unknown", "", "", true},
		"one failed of two":    {[]SCOState{passed, failed}, "incomplete", "failed", "50", "", true},
	} {
		var a Attempt
		if finished := a.rollUp(tt.states); finished != tt.finished || a.Completion != tt.completion || a.Success != tt.success ||
			number(a.Score) != tt.score || number(a.Raw) != tt.raw {
			t.Errorf("%s: %s, %s, score %s of raw %s, finished %t", name, a.Completion, a.Success, number(a.Score), number(a.Raw), finished)
		}
	}
}

func TestGrades(t *testing.T) {
	t.Parallel()
	attempts := []Attempt{
		{Status: StatusCompleted, Completion: "completed", Success: "passed", Score: ptr(90.0)},
		{Status: StatusCompleted, Completion: "incomplete", Success: "failed", Score: ptr(33.3333)},
		{Status: StatusCompleted, Completion: "completed", Success: "unknown"},                    // no score
		{Status: StatusInProgress, Completion: "completed", Success: "unknown", Score: ptr(60.0)}, // finished, not closed
		{Status: StatusInProgress, Completion: "incomplete", Success: "unknown", Score: ptr(99.0)},
	}
	for method, want := range map[string]string{GradingHighest: "90", GradingLatest: "60", GradingAverage: "61.11"} {
		if got := number((Settings{GradingMethod: method}).finalScore(attempts)); got != want {
			t.Errorf("finalScore by %s = %s, want %s", method, got, want)
		}
	}
	if got := (Settings{GradingMethod: GradingLatest}).finalScore(attempts[4:]); got != nil {
		t.Errorf("an attempt under way was graded: %v", *got)
	}

	by := func(s Settings) (success []string, achieved []bool) {
		for _, attempt := range attempts {
			success, achieved = append(success, s.success(attempt)), append(achieved, s.achieved(attempt))
		}
		return success, achieved
	}
	success, achieved := by(Settings{})
	if !reflect.DeepEqual(success, []string{"passed", "failed", "unknown", "unknown", "unknown"}) ||
		!reflect.DeepEqual(achieved, []bool{true, false, true, true, false}) {
		t.Errorf("as reported: %v, %v", success, achieved)
	}
	// A passing score replaces the verdict of the content, and needs a score.
	success, achieved = by(Settings{PassingScore: ptr(33.33)})
	if !reflect.DeepEqual(success, []string{"passed", "passed", "unknown", "passed", "unknown"}) ||
		!reflect.DeepEqual(achieved, []bool{true, true, false, true, false}) {
		t.Errorf("by the passing score: %v, %v", success, achieved)
	}
}

func TestSettings(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 8, 0, 0, 0, time.UTC)
	base := Settings{MaxScore: 100, GradingMethod: GradingHighest, PassingScore: ptr(70.0)}
	for name, tt := range map[string]struct {
		changes Changes
		field   string
	}{
		"nothing":           {Changes{}, ""},
		"max score":         {Changes{MaxScore: ptr(9999.99)}, ""},
		"zero":              {Changes{MaxScore: ptr(0.0)}, "max_score"},
		"three decimals":    {Changes{MaxScore: ptr(80.125)}, "max_score"},
		"no passing score":  {Changes{MaxScore: ptr(50.0), PassingScore: Optional[float64]{Set: true}}, ""},
		"above the maximum": {Changes{MaxScore: ptr(50.0)}, "passing_score"},
		"negative pass":     {Changes{PassingScore: Optional[float64]{Set: true, Value: ptr(-1.0)}}, "passing_score"},
		"no attempts":       {Changes{MaxAttempts: Optional[int32]{Set: true, Value: ptr(int32(0))}}, "max_attempts"},
		"unlimited":         {Changes{MaxAttempts: Optional[int32]{Set: true}}, ""},
		"method":            {Changes{GradingMethod: ptr("first")}, "grading_method"},
		"closes before it opens": {Changes{
			OpenAt: Optional[time.Time]{Set: true, Value: &now}, CloseAt: Optional[time.Time]{Set: true, Value: &now},
		}, "close_at"},
	} {
		_, err := base.apply(tt.changes)
		var invalid *apperr.ValidationError
		if tt.field == "" != (err == nil) || (err != nil && (!errors.As(err, &invalid) || invalid.Fields[tt.field] == "")) {
			t.Errorf("%s: apply = %v, want a problem with %q", name, err, tt.field)
		}
	}

	window := Settings{OpenAt: ptr(now), CloseAt: ptr(now.Add(time.Hour))}
	for at, code := range map[time.Duration]string{
		-time.Second: CodeNotOpen, 0: "", 59 * time.Minute: "", time.Hour: "", time.Hour + 59*time.Second: "", time.Hour + time.Minute: CodeClosed,
	} {
		err := window.checkOpen(now.Add(at), trackingGrace)
		var conflict *apperr.ConflictError
		if code == "" != (err == nil) || (err != nil && (!errors.As(err, &conflict) || conflict.Code != code)) {
			t.Errorf("checkOpen after %v = %v, want %q", at, err, code)
		}
	}
	if err := window.checkOpen(now.Add(time.Hour), 0); err == nil {
		t.Error("an attempt can start after the package closed")
	}
}

func TestInitialValues(t *testing.T) {
	t.Parallel()
	learner := Person{ID: uuid.New(), FullName: "Siti Aminah", Email: "siti@example.com"}
	entryOf := func(version string, entries map[string]string) string {
		values := initialValues(version, itemOf(imsmanifest.SCO{}), learner, ModeNormal, entries)
		return values["cmi.core.entry"] + values["cmi.entry"]
	}
	for name, tt := range map[string]struct {
		entries map[string]string
		want    string
	}{
		"first time": {nil, "ab-initio"},
		"suspended":  {map[string]string{"cmi.exit": "suspend", "cmi.core.exit": "suspend"}, "resume"},
		"cut off":    {map[string]string{"cmi.suspend_data": "x"}, "resume"},
		"ended":      {map[string]string{"cmi.exit": "", "cmi.core.exit": ""}, ""},
	} {
		for _, version := range []string{Version12, Version2004} {
			if got := entryOf(version, tt.entries); got != tt.want {
				t.Errorf("%s in %s: entry = %q, want %q", name, version, got, tt.want)
			}
		}
	}

	sco := imsmanifest.SCO{LaunchData: "x=1", MasteryScore: ptr(80.0), PassingScore: ptr(0.8), CompletionThreshold: ptr(0.5), MaxTimeAllowed: "PT1H"}
	saved := map[string]string{"cmi.core.exit": "", "cmi.core.session_time": "00:01:00", "cmi.core.total_time": "01:00:00", "cmi.suspend_data": "s"}
	got := initialValues(Version12, itemOf(sco), learner, ModeBrowse, saved)
	want := map[string]string{
		"cmi.core.student_id": learner.ID.String(), "cmi.core.student_name": "Siti Aminah", "cmi.core.credit": "no-credit",
		"cmi.core.entry": "", "cmi.core.lesson_mode": "browse", "cmi.core.total_time": "01:00:00", "cmi.suspend_data": "s",
		"cmi.launch_data": "x=1", "cmi.student_data.mastery_score": "80", "cmi.student_data.max_time_allowed": "PT1H",
	}
	if !maps.Equal(got, want) {
		t.Errorf("1.2 = %v", got)
	}
	got = initialValues(Version2004, itemOf(sco), learner, ModeNormal, nil)
	want = map[string]string{
		"cmi.learner_id": learner.ID.String(), "cmi.learner_name": "Siti Aminah", "cmi.credit": "credit", "cmi.entry": "ab-initio",
		"cmi.mode": "normal", "cmi.total_time": "PT0H0M0S", "cmi.launch_data": "x=1", "cmi.scaled_passing_score": "0.8",
		"cmi.completion_threshold": "0.5", "cmi.max_time_allowed": "PT1H", "cmi.time_limit_action": "continue,no message",
	}
	if !maps.Equal(got, want) {
		t.Errorf("2004 = %v", got)
	}
}

func TestRenderCSVIsFormulaSafe(t *testing.T) {
	t.Parallel()
	started := time.Date(2026, 12, 27, 8, 0, 0, 0, time.UTC)
	rows := []AttemptRow{}
	for _, name := range []string{"=1+1", "+1", "-1", "@SUM(A1)", "\tx", "\rx", "Budi"} {
		rows = append(rows, AttemptRow{
			Attempt: Attempt{
				Number: 1, Status: StatusCompleted, Completion: "completed", Success: "passed", Score: ptr(85.0),
				Raw: ptr(-3.0), TotalTimeSeconds: 330, StartedAt: started, LastAccessedAt: started, CompletedAt: &started,
			},
			Participant: Person{FullName: name, Email: "a@example.com"}, FinalScore: ptr(85.0),
		})
	}
	raw, err := renderCSV(Settings{MaxScore: 100, GradingMethod: GradingLatest}, rows)
	if err != nil {
		t.Fatalf("renderCSV: %v", err)
	}
	content := string(raw)
	for _, want := range []string{
		"\xef\xbb\xbfFull name,", "\n'=1+1,", "\n'+1,", "\n'-1,", "\n'@SUM(A1),", "\n'\tx,", "\n\"'\rx\",", "\nBudi,a@example.com,1,completed,completed,passed,85,100,'-3,",
		",0:05:30,330,2026-12-27T08:00:00Z,", "Final grade (latest)",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("the CSV lacks %q:\n%s", want, content)
		}
	}
}

func TestLaunchContext(t *testing.T) {
	t.Parallel()
	want := launchContext{attemptID: uuid.New(), nonce: "N", scoID: "modul/1 \"é\""}
	if got, err := parseLaunchContext(want.String()); err != nil || got != want {
		t.Errorf("parseLaunchContext = %+v, %v", got, err)
	}
	for _, bad := range []string{"", "x\ny\nz", "a\nb"} {
		if _, err := parseLaunchContext(bad); err == nil {
			t.Errorf("parseLaunchContext(%q) succeeded", bad)
		}
	}
}
