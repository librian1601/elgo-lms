package workshop

import (
	"encoding/csv"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func TestValidatePhaseTransitionRequiresCriteriaForAssessment(t *testing.T) {
	t.Parallel()
	if err := validatePhaseTransition(PhaseAssessment, 0); err == nil {
		t.Fatal("expected conflict when entering assessment with 0 criteria")
	} else {
		var conflict *apperr.ConflictError
		if !errors.As(err, &conflict) || conflict.Code != CodeCriteriaRequired {
			t.Fatalf("err = %v, want conflict %s", err, CodeCriteriaRequired)
		}
	}
	for _, phase := range []string{PhaseSetup, PhaseSubmission, PhaseGrading, PhaseClosed} {
		if err := validatePhaseTransition(phase, 0); err != nil {
			t.Fatalf("phase %q with 0 criteria failed: %v", phase, err)
		}
	}
	if err := validatePhaseTransition(PhaseAssessment, 1); err != nil {
		t.Fatalf("phase assessment with 1 criterion failed: %v", err)
	}
	if err := validatePhaseTransition("unknown", 1); !errors.Is(err, apperr.ErrValidation) {
		t.Fatalf("unknown phase err = %v, want ErrValidation", err)
	}
}

func TestSubmissionAndAssessmentWindows(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)

	s := Settings{Phase: PhaseSubmission, SubmissionStartAt: &future}
	if err := checkSubmissionOpen(s, now); err == nil {
		t.Fatal("expected submission_not_open before start")
	}
	s = Settings{Phase: PhaseSubmission, SubmissionEndAt: &past, AllowLateSubmissions: false}
	if err := checkSubmissionOpen(s, now); err == nil {
		t.Fatal("expected submission_closed after end when late disallowed")
	}
	s.AllowLateSubmissions = true
	if err := checkSubmissionOpen(s, now); err != nil {
		t.Fatalf("expected late submission allowed, got %v", err)
	}
	s.Phase = PhaseAssessment
	if err := checkSubmissionOpen(s, now); err == nil {
		t.Fatal("expected phase_closed outside submission phase")
	}

	a := Settings{Phase: PhaseAssessment, AssessmentStartAt: &future}
	if err := checkAssessmentOpen(a, now); err == nil {
		t.Fatal("expected assessment_not_open")
	}
	a = Settings{Phase: PhaseAssessment, AssessmentEndAt: &past}
	if err := checkAssessmentOpen(a, now); err == nil {
		t.Fatal("expected assessment_closed")
	}
	a = Settings{Phase: PhaseAssessment, AssessmentStartAt: &past, AssessmentEndAt: &future}
	if err := checkAssessmentOpen(a, now); err != nil {
		t.Fatalf("expected assessment open, got %v", err)
	}
}

func TestComputeWeightedRubricScore(t *testing.T) {
	t.Parallel()
	c1 := Criterion{ID: uuid.New(), MaxPoints: 10, Weight: 3}
	c2 := Criterion{ID: uuid.New(), MaxPoints: 20, Weight: 1}

	scores, total, err := validateAndScoreAssessment(
		[]Criterion{c1, c2},
		[]ScoreInput{
			{CriterionID: c1.ID, Points: 10, Comment: "Great"},
			{CriterionID: c2.ID, Points: 12, Comment: "Solid"},
		},
		80,
	)
	if err != nil {
		t.Fatalf("validateAndScoreAssessment: %v", err)
	}
	if len(scores) != 2 {
		t.Fatalf("scores len = %d, want 2", len(scores))
	}
	// Weighted ratio = (1.0*3 + 0.6*1) / 4 = 0.90 -> 0.90 * 80 = 72.00
	if total != 72.0 {
		t.Fatalf("total = %v, want 72.0", total)
	}

	// Missing criterion must be rejected.
	if _, _, err = validateAndScoreAssessment([]Criterion{c1, c2}, []ScoreInput{{CriterionID: c1.ID, Points: 5}}, 80); !errors.Is(err, apperr.ErrValidation) {
		t.Fatalf("missing criterion err = %v, want ErrValidation", err)
	}
	// Exceeding max_points must be rejected.
	if _, _, err = validateAndScoreAssessment([]Criterion{c1, c2}, []ScoreInput{{CriterionID: c1.ID, Points: 11}, {CriterionID: c2.ID, Points: 10}}, 80); !errors.Is(err, apperr.ErrValidation) {
		t.Fatalf("points > max err = %v, want ErrValidation", err)
	}
}

func TestPlanAutoAllocationsBalancedNoSelfReviewAndIdempotent(t *testing.T) {
	t.Parallel()
	// Insufficient submissions (< 2) returns conflict.
	if _, err := planAutoAllocations([]Submission{{ID: uuid.New(), AuthorID: uuid.New()}}, nil, 2, nil); err == nil {
		t.Fatal("expected error with < 2 submissions")
	}

	subs := make([]Submission, 5)
	for i := range subs {
		subs[i] = Submission{ID: uuid.New(), AuthorID: uuid.New()}
	}
	detRand := func(n int) int { return 0 }

	planned, err := planAutoAllocations(subs, nil, 2, detRand)
	if err != nil {
		t.Fatalf("planAutoAllocations: %v", err)
	}
	if len(planned) != 10 {
		t.Fatalf("planned len = %d, want 10 (5 submissions x 2 peers)", len(planned))
	}

	subAuthor := make(map[uuid.UUID]uuid.UUID, len(subs))
	for _, s := range subs {
		subAuthor[s.ID] = s.AuthorID
	}
	seenPair := make(map[[2]uuid.UUID]bool)
	bySub := make(map[uuid.UUID]int)
	byRev := make(map[uuid.UUID]int)
	existing := make([]Assessment, 0, len(planned))
	for _, p := range planned {
		if subAuthor[p.SubmissionID] == p.ReviewerID {
			t.Fatalf("self-review assigned for author %s", p.ReviewerID)
		}
		key := [2]uuid.UUID{p.SubmissionID, p.ReviewerID}
		if seenPair[key] {
			t.Fatalf("duplicate pair assigned: %v", key)
		}
		seenPair[key] = true
		bySub[p.SubmissionID]++
		byRev[p.ReviewerID]++
		existing = append(existing, Assessment{ID: uuid.New(), SubmissionID: p.SubmissionID, ReviewerID: p.ReviewerID})
	}
	for _, s := range subs {
		if bySub[s.ID] != 2 {
			t.Fatalf("submission %s got %d reviewers, want 2", s.ID, bySub[s.ID])
		}
		if byRev[s.AuthorID] != 2 {
			t.Fatalf("reviewer %s got %d assignments, want 2 (balanced)", s.AuthorID, byRev[s.AuthorID])
		}
	}

	// Idempotent re-run must create 0 additional pairs.
	rerun, err := planAutoAllocations(subs, existing, 2, detRand)
	if err != nil {
		t.Fatalf("idempotent rerun: %v", err)
	}
	if len(rerun) != 0 {
		t.Fatalf("idempotent rerun planned %d extra allocations, want 0", len(rerun))
	}

	// Adding a 6th late submission fills only the 2 missing slots for that new submission.
	late := Submission{ID: uuid.New(), AuthorID: uuid.New()}
	subs = append(subs, late)
	latePlan, err := planAutoAllocations(subs, existing, 2, detRand)
	if err != nil {
		t.Fatalf("late rerun: %v", err)
	}
	if len(latePlan) != 2 {
		t.Fatalf("late rerun planned %d allocations, want 2", len(latePlan))
	}
	for _, p := range latePlan {
		if p.SubmissionID != late.ID || p.ReviewerID == late.AuthorID {
			t.Fatalf("unexpected late allocation: %+v", p)
		}
	}
}

func TestComputeWorkshopGradesDualScoringAndConsistency(t *testing.T) {
	t.Parallel()
	settings := Settings{SubmissionMaxScore: 80, AssessmentMaxScore: 20}
	c1 := Criterion{ID: uuid.New(), MaxPoints: 10, Weight: 1}

	uA, uB, uC := uuid.New(), uuid.New(), uuid.New()
	sA := Submission{ID: uuid.New(), AuthorID: uA}
	sB := Submission{ID: uuid.New(), AuthorID: uB}
	sC := Submission{ID: uuid.New(), AuthorID: uC}

	// sA reviewed by B (80/80) and C (64/80) -> mean 72, deviation 8/80 = 0.10 -> factor 0.80 -> grading 16.0 each.
	// sB reviewed solely by A (60/80) -> computed 60, sole reviewer A gets full 20.0.
	// sC allocated to A (pending!) and B (submitted 80/80 -> sole submitted reviewer B gets 20.0).
	aBA := Assessment{ID: uuid.New(), SubmissionID: sA.ID, ReviewerID: uB, Status: StatusAssessmentSubmitted}
	aCA := Assessment{ID: uuid.New(), SubmissionID: sA.ID, ReviewerID: uC, Status: StatusAssessmentSubmitted}
	aAB := Assessment{ID: uuid.New(), SubmissionID: sB.ID, ReviewerID: uA, Status: StatusAssessmentSubmitted}
	aAC := Assessment{ID: uuid.New(), SubmissionID: sC.ID, ReviewerID: uA, Status: StatusAssessmentPending}
	aBC := Assessment{ID: uuid.New(), SubmissionID: sC.ID, ReviewerID: uB, Status: StatusAssessmentSubmitted}

	allScores := []AssessmentScore{
		{AssessmentID: aBA.ID, CriterionID: c1.ID, Points: 10},  // 80
		{AssessmentID: aCA.ID, CriterionID: c1.ID, Points: 8},   // 64
		{AssessmentID: aAB.ID, CriterionID: c1.ID, Points: 7.5}, // 60
		{AssessmentID: aBC.ID, CriterionID: c1.ID, Points: 10},  // 80
	}

	calc := computeWorkshopGrades(
		settings,
		[]Criterion{c1},
		[]Submission{sA, sB, sC},
		[]Assessment{aBA, aCA, aAB, aAC, aBC},
		allScores,
	)

	assertOptFloat := func(name string, got *float64, want float64) {
		t.Helper()
		if got == nil || math.Abs(*got-want) > 0.01 {
			t.Fatalf("%s = %v, want %.2f", name, got, want)
		}
	}

	assertOptFloat("sA computed", calc.SubmissionComputed[sA.ID], 72.0)
	assertOptFloat("sB computed", calc.SubmissionComputed[sB.ID], 60.0)
	assertOptFloat("sC computed", calc.SubmissionComputed[sC.ID], 80.0)

	// Reviewer A: 1 submitted (20.0) + 1 pending (0.0) out of 2 allocations -> 10.00!
	assertOptFloat("reviewer A assessment grade", calc.ReviewerEffective[uA], 10.0)
	// Reviewer B: 16.0 (on sA) + 20.0 (on sC) out of 2 allocations -> 18.00!
	assertOptFloat("reviewer B assessment grade", calc.ReviewerEffective[uB], 18.0)
	// Reviewer C: 16.0 (on sA) out of 1 allocation -> 16.00!
	assertOptFloat("reviewer C assessment grade", calc.ReviewerEffective[uC], 16.0)
}

func TestSafeCellAndGradesCSVExport(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in, want string
	}{
		{"Normal", "Normal"},
		{"=SUM(A1:A2)", "'=SUM(A1:A2)"},
		{"+1+1", "'+1+1"},
		{"-2+3", "'-2+3"},
		{"@cmd", "'@cmd"},
		{"\t=evil", "'\t=evil"},
		{"\r=evil", "'\r=evil"},
		{"  =leadingspace", "'  =leadingspace"},
	} {
		if got := SafeCell(tc.in); got != tc.want {
			t.Errorf("SafeCell(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	subGrade := 74.5
	assGrade := 18.0
	raw, err := renderGradesCSV(GradeReport{
		SubmissionMaxScore: 80,
		AssessmentMaxScore: 20,
		Rows: []GradeRow{{
			User:                     Person{ID: uuid.New(), FullName: "=Evil Name", Email: "student@example.test"},
			SubmissionTitle:          "+Formula Title",
			ReviewsReceivedCount:     2,
			ComputedSubmissionGrade:  &subGrade,
			EffectiveSubmissionGrade: &subGrade,
			AllocationsTotal:         2,
			AllocationsCompleted:     2,
			ComputedAssessmentGrade:  &assGrade,
			EffectiveAssessmentGrade: &assGrade,
			TeacherFeedback:          "@note",
		}},
	})
	if err != nil {
		t.Fatalf("renderGradesCSV: %v", err)
	}
	text := string(raw)
	if !strings.HasPrefix(text, utf8BOM) {
		t.Fatal("CSV missing UTF-8 BOM")
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(text, utf8BOM))).ReadAll()
	if err != nil {
		t.Fatalf("parse CSV: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("CSV rows = %d, want 2", len(rows))
	}
	if rows[1][0] != "'=Evil Name" || rows[1][2] != "'+Formula Title" || rows[1][15] != "'@note" {
		t.Fatalf("formula injection not escaped: %v", rows[1])
	}
}

func TestDualGradeTitlesRespectLengthCap(t *testing.T) {
	t.Parallel()
	if got := SubmissionGradeTitle("Lokakarya Esai"); got != "Lokakarya Esai (Karya)" {
		t.Fatalf("SubmissionGradeTitle = %q", got)
	}
	if got := AssessmentGradeTitle("Lokakarya Esai"); got != "Lokakarya Esai (Penilaian)" {
		t.Fatalf("AssessmentGradeTitle = %q", got)
	}
	longTitle := strings.Repeat("A", 200)
	if len([]rune(SubmissionGradeTitle(longTitle))) > 200 {
		t.Fatalf("SubmissionGradeTitle exceeded 200 runes")
	}
	if len([]rune(AssessmentGradeTitle(longTitle))) > 200 {
		t.Fatalf("AssessmentGradeTitle exceeded 200 runes")
	}
}
