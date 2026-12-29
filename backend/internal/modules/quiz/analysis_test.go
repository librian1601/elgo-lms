package quiz

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
)

func f64(v float64) *float64 { return &v }
func bptr(v bool) *bool      { return &v }
func sptr(v string) *string  { return &v }

func TestComputeAnalysisReportExactPsychometrics(t *testing.T) {
	t.Parallel()

	quizID := uuid.New()
	courseID := uuid.New()
	sec1ID := uuid.New()
	sec2ID := uuid.New()
	cat1ID := uuid.New()
	cat2ID := uuid.New()

	q1ID := uuid.New() // MCQ (positive discrimination)
	q2ID := uuid.New() // Weighted MCQ
	q3ID := uuid.New() // Multi-select partial
	q4ID := uuid.New() // True/False
	q5ID := uuid.New() // Short Answer
	q6ID := uuid.New() // Essay

	questions := map[uuid.UUID]Question{
		q1ID: {
			ID: q1ID, CourseID: courseID, CategoryID: &cat1ID, Kind: KindMCQ,
			Prompt:        "<p>What is <strong>2 + 2</strong>?</p>",
			DefaultPoints: 10,
			Payload: Payload{
				Options:         []Option{{ID: "a", Text: "<p>4</p>"}, {ID: "b", Text: "5"}, {ID: "c", Text: "3"}},
				CorrectOptionID: sptr("a"),
			},
		},
		q2ID: {
			ID: q2ID, CourseID: courseID, CategoryID: &cat1ID, Kind: KindWeightedMCQ,
			Prompt:        "<p>Best response in teamwork?</p>",
			DefaultPoints: 10,
			Payload: Payload{
				Options: []Option{
					{ID: "w1", Text: "Collaborate", Weight: f64(5)},
					{ID: "w2", Text: "Observe", Weight: f64(3)},
					{ID: "w3", Text: "Ignore", Weight: f64(1)},
				},
			},
		},
		q3ID: {
			ID: q3ID, CourseID: courseID, CategoryID: &cat2ID, Kind: KindMultiSelect,
			Prompt:        "<p>Select prime numbers</p>",
			DefaultPoints: 10,
			Payload: Payload{
				Options:          []Option{{ID: "m1", Text: "2"}, {ID: "m2", Text: "3"}, {ID: "m3", Text: "4"}},
				CorrectOptionIDs: []string{"m1", "m2"},
				Scoring:          sptr(ScoringPartial),
			},
		},
		q4ID: {
			ID: q4ID, CourseID: courseID, CategoryID: &cat2ID, Kind: KindTrueFalse,
			Prompt:        "<p>Earth orbits the Sun.</p>",
			DefaultPoints: 10,
			Payload:       Payload{CorrectAnswer: bptr(true)},
		},
		q5ID: {
			ID: q5ID, CourseID: courseID, CategoryID: &cat2ID, Kind: KindShortAnswer,
			Prompt:        "<p>Capital of Indonesia?</p>",
			DefaultPoints: 10,
			Payload:       Payload{AcceptedAnswers: []string{"Jakarta"}},
		},
		q6ID: {
			ID: q6ID, CourseID: courseID, CategoryID: nil, Kind: KindEssay,
			Prompt:        "<p>Explain algorithmic complexity.</p>",
			DefaultPoints: 10,
		},
	}

	sections := []Section{
		{ID: sec1ID, QuizID: quizID, Title: "Part A", Position: 0, MaxScore: f64(30), PassingScore: f64(20)},
		{ID: sec2ID, QuizID: quizID, Title: "Part B", Position: 1, MaxScore: f64(30), PassingScore: f64(15)},
	}
	quizSlots := []QuizQuestion{
		{SlotType: SlotFixed, QuestionID: q1ID, Position: 0, PageNumber: 1, Points: 10, SectionID: &sec1ID},
		{SlotType: SlotFixed, QuestionID: q2ID, Position: 1, PageNumber: 1, Points: 10, SectionID: &sec1ID},
		{SlotType: SlotFixed, QuestionID: q3ID, Position: 2, PageNumber: 1, Points: 10, SectionID: &sec1ID},
		{SlotType: SlotFixed, QuestionID: q4ID, Position: 3, PageNumber: 2, Points: 10, SectionID: &sec2ID},
		{SlotType: SlotFixed, QuestionID: q5ID, Position: 4, PageNumber: 2, Points: 10, SectionID: &sec2ID},
		{SlotType: SlotFixed, QuestionID: q6ID, Position: 5, PageNumber: 2, Points: 10, SectionID: &sec2ID},
	}

	baseTime := time.Date(2026, 5, 1, 9, 0, 0, 0, time.UTC)
	slots := []Slot{
		{QuestionID: q1ID, Points: 10, SectionID: &sec1ID},
		{QuestionID: q2ID, Points: 10, SectionID: &sec1ID},
		{QuestionID: q3ID, Points: 10, SectionID: &sec1ID},
		{QuestionID: q4ID, Points: 10, SectionID: &sec2ID},
		{QuestionID: q5ID, Points: 10, SectionID: &sec2ID},
		{QuestionID: q6ID, Points: 10, SectionID: &sec2ID},
	}
	snapSecs := snapshotSections(sections, slots)

	// 4 graded participants spanning high to low scores:
	// P1: q1=10, q2=10 (w1), q3=10 (m1,m2), q4=10 (true), q5=10 ("Jakarta"), q6=10 => 60 (Sec1=30 pass, Sec2=30 pass)
	// P2: q1=10, q2=6  (w2), q3=5  (m1),    q4=10 (true), q5=10 ("jakarta"), q6=8  => 49 (Sec1=21 pass, Sec2=28 pass)
	// P3: q1=0,  q2=6  (w2), q3=5  (m1),    q4=10 (true), q5=0  ("Bandung"), q6=4  => 25 (Sec1=11 fail, Sec2=14 fail)
	// P4: q1=0,  q2=2  (w3), q3=0  (m3),    q4=0  (false),q5=0  ("Bandung"), q6=2  => 4  (Sec1=2  fail, Sec2=2  fail)
	type spec struct {
		name  string
		durM  int
		resps []Response
	}
	gradedAt := baseTime.Add(30 * time.Minute)
	mkResp := func(qID uuid.UUID, ans Answer, pts float64, correct *bool) Response {
		return Response{
			QuestionID: qID, Seq: 1, Answer: ans, PointsAwarded: f64(pts), IsCorrect: correct, GradedAt: &gradedAt,
		}
	}
	specs := []spec{
		{
			name: "Alice", durM: 10,
			resps: []Response{
				mkResp(q1ID, Answer{OptionID: sptr("a")}, 10, bptr(true)),
				mkResp(q2ID, Answer{OptionID: sptr("w1")}, 10, bptr(true)),
				mkResp(q3ID, Answer{OptionIDs: []string{"m1", "m2"}}, 10, bptr(true)),
				mkResp(q4ID, Answer{Value: bptr(true)}, 10, bptr(true)),
				mkResp(q5ID, Answer{Text: sptr("Jakarta")}, 10, bptr(true)),
				mkResp(q6ID, Answer{Text: sptr("O(n log n)")}, 10, nil),
			},
		},
		{
			name: "Budi", durM: 14,
			resps: []Response{
				mkResp(q1ID, Answer{OptionID: sptr("a")}, 10, bptr(true)),
				mkResp(q2ID, Answer{OptionID: sptr("w2")}, 6, bptr(false)),
				mkResp(q3ID, Answer{OptionIDs: []string{"m1"}}, 5, bptr(false)),
				mkResp(q4ID, Answer{Value: bptr(true)}, 10, bptr(true)),
				mkResp(q5ID, Answer{Text: sptr("  jakarta ")}, 10, bptr(true)),
				mkResp(q6ID, Answer{Text: sptr("Good essay")}, 8, nil),
			},
		},
		{
			name: "Citra", durM: 18,
			resps: []Response{
				mkResp(q1ID, Answer{OptionID: sptr("b")}, 0, bptr(false)),
				mkResp(q2ID, Answer{OptionID: sptr("w2")}, 6, bptr(false)),
				mkResp(q3ID, Answer{OptionIDs: []string{"m1"}}, 5, bptr(false)),
				mkResp(q4ID, Answer{Value: bptr(true)}, 10, bptr(true)),
				mkResp(q5ID, Answer{Text: sptr("Bandung")}, 0, bptr(false)),
				mkResp(q6ID, Answer{Text: sptr("Short essay")}, 4, nil),
			},
		},
		{
			name: "Dedi", durM: 22,
			resps: []Response{
				mkResp(q1ID, Answer{OptionID: sptr("b")}, 0, bptr(false)),
				mkResp(q2ID, Answer{OptionID: sptr("w3")}, 2, bptr(false)),
				mkResp(q3ID, Answer{OptionIDs: []string{"m3"}}, 0, bptr(false)),
				mkResp(q4ID, Answer{Value: bptr(false)}, 0, bptr(false)),
				mkResp(q5ID, Answer{Text: sptr("Bandung")}, 0, bptr(false)),
				mkResp(q6ID, Answer{Text: sptr("Minimal")}, 2, nil),
			},
		},
	}

	summaries := make([]AttemptSummary, len(specs))
	respMap := make(map[uuid.UUID][]Response, len(specs))
	for i, sp := range specs {
		uid := uuid.New()
		aid := uuid.New()
		subAt := baseTime.Add(time.Duration(sp.durM) * time.Minute)
		awarded := make(map[uuid.UUID]float64, len(sp.resps))
		for _, r := range sp.resps {
			awarded[r.QuestionID] = *r.PointsAwarded
		}
		a := Attempt{
			ID: aid, QuizID: quizID, UserID: uid, Number: 1, Status: StatusGraded,
			StartedAt: baseTime, SubmittedAt: &subAt, GradedAt: &gradedAt,
			Slots: slots, Sections: snapSecs, MaxScore: 60,
		}
		score, secScores := scoreAttempt(a, awarded)
		a.Score = &score
		a.SectionScores = secScores
		summaries[i] = AttemptSummary{
			Attempt: a,
			User:    &Participant{ID: uid, Username: sp.name, FullName: sp.name, Email: sp.name + "@example.test"},
		}
		respMap[aid] = sp.resps
	}

	out := computeAnalysisReport(analysisInput{
		Quiz: Quiz{
			Activity: Activity{ID: quizID, CourseID: courseID, Title: "Midterm Exam"},
			Settings: Settings{ActivityID: quizID, MaxScore: 60, GradingMethod: GradingMethodHighest},
		},
		InstitutionName: "Academy",
		CourseTitle:     "Computer Science 101",
		Scope:           ScopeEffective,
		GeneratedAt:     baseTime.Add(time.Hour),
		Sections:        sections,
		QuizQuestions:   quizSlots,
		Attempts:        summaries,
		Responses:       respMap,
		Questions:       questions,
		CategoryNames:   map[uuid.UUID]string{cat1ID: "Foundations", cat2ID: "Applied"},
	})
	rep := out.Report

	// Verify summary metrics: scores = [4, 25, 49, 60]
	// Mean = 138/4 = 34.5, Median = (25+49)/2 = 37
	// Pop variance = ((4-34.5)^2 + (25-34.5)^2 + (49-34.5)^2 + (60-34.5)^2)/4 = (930.25+90.25+210.25+650.25)/4 = 470.25
	// StdDev = sqrt(470.25) = 21.685248... -> 21.69
	if rep.Summary.UniqueParticipants != 4 || rep.Summary.AnalyzedAttempts != 4 || rep.Summary.GradedAttempts != 4 {
		t.Fatalf("unexpected counts: %+v", rep.Summary)
	}
	assertNear(t, "mean", rep.Summary.Mean, 34.5, 0.01)
	assertNear(t, "median", rep.Summary.Median, 37.0, 0.01)
	assertNear(t, "std_dev", rep.Summary.StdDev, 21.69, 0.01)
	assertNear(t, "min", rep.Summary.MinScore, 4.0, 0.01)
	assertNear(t, "max", rep.Summary.MaxAchievedScore, 60.0, 0.01)
	assertNear(t, "passing_score", rep.Summary.PassingScore, 35.0, 0.01)
	assertNear(t, "avg_duration", rep.Summary.AvgDurationSeconds, 960.0, 0.01) // (10+14+18+22)/4 = 16m = 960s
	if rep.Summary.AllSectionsPassedCount == nil || *rep.Summary.AllSectionsPassedCount != 2 {
		t.Fatalf("all_sections_passed_count = %v, want 2", rep.Summary.AllSectionsPassedCount)
	}
	assertNear(t, "all_sections_pass_rate", rep.Summary.AllSectionsPassRate, 50.0, 0.01)

	// Verify 10-bucket histogram sum == 4.
	if len(rep.Histogram) != 10 {
		t.Fatalf("histogram len = %d, want 10", len(rep.Histogram))
	}
	histTotal := 0
	for _, b := range rep.Histogram {
		histTotal += b.Count
	}
	if histTotal != 4 {
		t.Fatalf("histogram total = %d, want 4", histTotal)
	}

	// Verify sections (Part A & Part B).
	if len(rep.Sections) != 2 {
		t.Fatalf("sections len = %d, want 2", len(rep.Sections))
	}
	// Part A scores: [2, 11, 21, 30] -> mean 16, median 16, 2 passed (50%).
	assertNear(t, "sec1 mean", rep.Sections[0].MeanScore, 16.0, 0.01)
	assertNear(t, "sec1 pass_rate", rep.Sections[0].PassRate, 50.0, 0.01)

	// Verify categories (Applied, Foundations, Uncategorized).
	if len(rep.Categories) != 3 {
		t.Fatalf("categories len = %d, want 3", len(rep.Categories))
	}

	// Verify item 1 (MCQ): facility = 50%, D27 = 1.0 - 0.0 = 1.0, strong positive r_it.
	item1 := rep.Items[0]
	if item1.PromptPreview != "What is 2 + 2?" {
		t.Errorf("prompt_preview = %q, want plain text", item1.PromptPreview)
	}
	assertNear(t, "q1 facility", item1.FacilityIndex, 50.0, 0.01)
	assertNear(t, "q1 d27", item1.DiscriminationD27, 1.0, 0.001)
	if item1.DiscriminationR == nil || *item1.DiscriminationR <= 0.8 {
		t.Errorf("q1 r_it = %v, want > 0.8", item1.DiscriminationR)
	}
	if len(item1.Options) != 3 || item1.Options[0].Label != "A" || !item1.Options[0].IsCorrect || item1.Options[0].SelectedCount != 2 {
		t.Fatalf("q1 options = %+v", item1.Options)
	}
	// Upper group (Alice=60) picked A (100%), Lower group (Dedi=4) picked B (100%).
	assertNear(t, "q1 opt A upper_pct", item1.Options[0].UpperPct, 100.0, 0.01)
	assertNear(t, "q1 opt A lower_pct", item1.Options[0].LowerPct, 0.0, 0.01)
	assertNear(t, "q1 opt A avg_total", item1.Options[0].AvgTotalScore, 54.5, 0.01) // (60+49)/2

	// Verify item 2 (Weighted MCQ): facility = (1.0 + 0.6 + 0.6 + 0.2)/4 * 100 = 60%.
	item2 := rep.Items[1]
	assertNear(t, "q2 facility", item2.FacilityIndex, 60.0, 0.01)
	if item2.Options[0].Weight == nil || *item2.Options[0].Weight != 5 || !item2.Options[0].IsCorrect {
		t.Errorf("q2 weighted option 0 = %+v", item2.Options[0])
	}

	// Verify item 5 (Short Answer): top answers Jakarta (2, correct), Bandung (2, incorrect).
	item5 := rep.Items[4]
	if item5.ShortAnswerStats == nil || item5.ShortAnswerStats.CorrectCount != 2 || item5.ShortAnswerStats.IncorrectCount != 2 {
		t.Fatalf("q5 short answer stats = %+v", item5.ShortAnswerStats)
	}
	if len(item5.ShortAnswerStats.TopAnswers) != 2 {
		t.Fatalf("q5 top answers = %+v", item5.ShortAnswerStats.TopAnswers)
	}

	// Verify item 6 (Essay): mean = (10+8+4+2)/4 = 6.
	item6 := rep.Items[5]
	if item6.EssayStats == nil || item6.EssayStats.GradedCount != 4 || item6.EssayStats.UngradedCount != 0 {
		t.Fatalf("q6 essay stats = %+v", item6.EssayStats)
	}
	assertNear(t, "q6 essay mean", item6.EssayStats.MeanScore, 6.0, 0.01)

	// Verify participant ranking order: Alice (1), Budi (2), Citra (3), Dedi (4).
	if len(out.Participants) != 4 || out.Participants[0].User.Username != "Alice" || out.Participants[0].Rank != 1 || out.Participants[3].Rank != 4 {
		t.Fatalf("unexpected ranking: %+v", out.Participants)
	}
}

func TestComputeAnalysisReportEdgeCasesAndZeroVariance(t *testing.T) {
	t.Parallel()

	quizID := uuid.New()
	courseID := uuid.New()
	q1ID := uuid.New()
	q2ID := uuid.New()
	qRandID := uuid.New()
	now := time.Date(2026, 5, 2, 10, 0, 0, 0, time.UTC)

	questions := map[uuid.UUID]Question{
		q1ID:    {ID: q1ID, Kind: KindMCQ, Prompt: "Fixed 1", DefaultPoints: 5, Payload: Payload{Options: []Option{{ID: "a", Text: "Yes"}, {ID: "b", Text: "No"}}, CorrectOptionID: sptr("a")}},
		q2ID:    {ID: q2ID, Kind: KindTrueFalse, Prompt: "Fixed 2", DefaultPoints: 5, Payload: Payload{CorrectAnswer: bptr(true)}},
		qRandID: {ID: qRandID, Kind: KindMCQ, Prompt: "Random drawn", DefaultPoints: 5, Payload: Payload{Options: []Option{{ID: "x", Text: "X"}}, CorrectOptionID: sptr("x")}},
	}
	quizSlots := []QuizQuestion{
		{SlotType: SlotFixed, QuestionID: q1ID, Position: 0, PageNumber: 1, Points: 5},
		{SlotType: SlotFixed, QuestionID: q2ID, Position: 1, PageNumber: 1, Points: 5},
	}

	// Case 1: 0 attempts -> valid JSON, all optional metrics nil.
	empty := computeAnalysisReport(analysisInput{
		Quiz:  Quiz{Activity: Activity{ID: quizID, CourseID: courseID, Title: "Empty"}, Settings: Settings{MaxScore: 100, GradingMethod: GradingMethodHighest}},
		Scope: ScopeEffective, GeneratedAt: now, QuizQuestions: quizSlots, Questions: questions,
	})
	if empty.Report.Summary.Mean != nil || empty.Report.Summary.StdDev != nil || len(empty.Report.Items) != 2 {
		t.Fatalf("empty report invalid: %+v", empty.Report.Summary)
	}
	if empty.Report.Items[0].FacilityIndex != nil || empty.Report.Items[0].DiscriminationR != nil {
		t.Fatalf("empty item stats should be nil: %+v", empty.Report.Items[0])
	}
	if _, err := json.Marshal(empty.Report); err != nil {
		t.Fatalf("marshal empty report: %v", err)
	}

	// Case 2: 1 attempt & 2 attempts -> discrimination_r and discrimination_d27 MUST be nil.
	makeIdenticalAttempts := func(count int, includeRandomOnFirstOnly bool) ReportData {
		sums := make([]AttemptSummary, count)
		rmap := make(map[uuid.UUID][]Response, count)
		for i := 0; i < count; i++ {
			aid := uuid.New()
			uid := uuid.New()
			slots := []Slot{{QuestionID: q1ID, Points: 5}, {QuestionID: q2ID, Points: 5}}
			resps := []Response{
				{QuestionID: q1ID, Seq: 1, Answer: Answer{OptionID: sptr("a")}, PointsAwarded: f64(5), IsCorrect: bptr(true), GradedAt: &now},
				{QuestionID: q2ID, Seq: 1, Answer: Answer{Value: bptr(true)}, PointsAwarded: f64(5), IsCorrect: bptr(true), GradedAt: &now},
			}
			maxSc := 10.0
			if includeRandomOnFirstOnly && i == 0 {
				slots = append(slots, Slot{QuestionID: qRandID, Points: 5})
				resps = append(resps, Response{QuestionID: qRandID, Seq: 1, Answer: Answer{OptionID: sptr("x")}, PointsAwarded: f64(5), IsCorrect: bptr(true), GradedAt: &now})
				maxSc = 15.0
			}
			score := maxSc
			sums[i] = AttemptSummary{
				Attempt: Attempt{
					ID: aid, QuizID: quizID, UserID: uid, Number: 1, Status: StatusGraded,
					StartedAt: now, SubmittedAt: &now, GradedAt: &now, Slots: slots, Score: &score, MaxScore: maxSc,
				},
			}
			rmap[aid] = resps
		}
		return computeAnalysisReport(analysisInput{
			Quiz:  Quiz{Activity: Activity{ID: quizID, CourseID: courseID, Title: "Identical"}, Settings: Settings{MaxScore: 100, GradingMethod: GradingMethodHighest}},
			Scope: ScopeEffective, GeneratedAt: now, QuizQuestions: quizSlots, Attempts: sums, Responses: rmap, Questions: questions,
		})
	}

	for _, n := range []int{1, 2, 5} {
		out := makeIdenticalAttempts(n, n == 5)
		// Zero variance across all 5 identical perfect scores => discrimination_r MUST be nil (no NaN/Inf)!
		if out.Report.Items[0].DiscriminationR != nil {
			t.Errorf("n=%d: expected nil discrimination_r under zero variance, got %v", n, *out.Report.Items[0].DiscriminationR)
		}
		if n < 3 && out.Report.Items[0].DiscriminationD27 != nil {
			t.Errorf("n=%d: expected nil discrimination_d27 when n < 3, got %v", n, *out.Report.Items[0].DiscriminationD27)
		}
		if n == 5 {
			// Random question appeared on only 1 of 5 attempts -> shown_count == 1, no D27 (absent in lower group).
			if len(out.Report.Items) != 3 {
				t.Fatalf("expected 3 items including random draw, got %d", len(out.Report.Items))
			}
			randItem := out.Report.Items[2]
			if randItem.QuestionID != qRandID || randItem.ShownCount != 1 {
				t.Errorf("random item = %+v, want shown_count=1", randItem)
			}
			if randItem.DiscriminationR != nil || randItem.DiscriminationD27 != nil {
				t.Errorf("random item with shown_count=1 must have nil discrimination: %+v", randItem)
			}
		}
		if _, err := json.Marshal(out.Report); err != nil {
			t.Fatalf("n=%d: marshal failed (possible NaN/Inf): %v", n, err)
		}
	}
}

func TestSelectAttemptsByScope(t *testing.T) {
	t.Parallel()

	u1 := uuid.New()
	now := time.Date(2026, 5, 3, 8, 0, 0, 0, time.UTC)
	a1 := Attempt{ID: uuid.New(), UserID: u1, Number: 1, Status: StatusGraded, Score: f64(60), MaxScore: 100, StartedAt: now}
	a2 := Attempt{ID: uuid.New(), UserID: u1, Number: 2, Status: StatusGraded, Score: f64(90), MaxScore: 100, StartedAt: now.Add(time.Minute)}
	a3 := Attempt{ID: uuid.New(), UserID: u1, Number: 3, Status: StatusGraded, Score: f64(75), MaxScore: 100, StartedAt: now.Add(2 * time.Minute)}
	preview := Attempt{ID: uuid.New(), UserID: u1, Number: 4, Status: StatusGraded, Score: f64(100), MaxScore: 100, IsPreview: true, StartedAt: now.Add(3 * time.Minute)}
	active := Attempt{ID: uuid.New(), UserID: u1, Number: 5, Status: StatusInProgress, MaxScore: 100, StartedAt: now.Add(4 * time.Minute)}

	all := []Attempt{a1, a2, a3, preview, active}

	cases := []struct {
		scope  string
		method string
		want   []uuid.UUID
	}{
		{ScopeAll, GradingMethodHighest, []uuid.UUID{a1.ID, a2.ID, a3.ID}},
		{ScopeFirst, GradingMethodHighest, []uuid.UUID{a1.ID}},
		{ScopeLast, GradingMethodHighest, []uuid.UUID{a3.ID}},
		{ScopeEffective, GradingMethodHighest, []uuid.UUID{a2.ID}},
		{ScopeEffective, GradingMethodFirst, []uuid.UUID{a1.ID}},
		{ScopeEffective, GradingMethodLast, []uuid.UUID{a3.ID}},
		{ScopeEffective, GradingMethodAverage, []uuid.UUID{a3.ID}},
	}
	for _, tc := range cases {
		got := selectAttemptsByScope(all, tc.scope, tc.method)
		if len(got) != len(tc.want) {
			t.Fatalf("scope=%s method=%s: len=%d want=%d", tc.scope, tc.method, len(got), len(tc.want))
		}
		for i := range got {
			if got[i].ID != tc.want[i] {
				t.Errorf("scope=%s method=%s[%d] = %s, want %s", tc.scope, tc.method, i, got[i].ID, tc.want[i])
			}
		}
	}
}

func assertNear(t *testing.T, name string, got *float64, want, tol float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s = nil, want %v", name, want)
	}
	if math.Abs(*got-want) > tol {
		t.Errorf("%s = %v, want %v (±%v)", name, *got, want, tol)
	}
}
