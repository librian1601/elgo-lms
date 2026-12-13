package completion

import (
	"testing"

	"github.com/google/uuid"
)

func TestCreatesCycle(t *testing.T) {
	t.Parallel()
	a, b, c, d := uuid.New(), uuid.New(), uuid.New(), uuid.New()

	tests := []struct {
		name       string
		target     uuid.UUID
		candidates []uuid.UUID
		adj        map[uuid.UUID][]uuid.UUID
		want       bool
	}{
		{
			name:       "self loop",
			target:     a,
			candidates: []uuid.UUID{a},
			adj:        map[uuid.UUID][]uuid.UUID{},
			want:       true,
		},
		{
			name:       "direct two-node cycle A->B->A",
			target:     a,
			candidates: []uuid.UUID{b},
			adj:        map[uuid.UUID][]uuid.UUID{b: {a}},
			want:       true,
		},
		{
			name:       "transitive three-node cycle A->B->C->A",
			target:     a,
			candidates: []uuid.UUID{b},
			adj:        map[uuid.UUID][]uuid.UUID{b: {c}, c: {a}},
			want:       true,
		},
		{
			name:       "diamond DAG is valid",
			target:     a,
			candidates: []uuid.UUID{b, c},
			adj:        map[uuid.UUID][]uuid.UUID{b: {d}, c: {d}},
			want:       false,
		},
		{
			name:       "linear chain A->B->C->D is valid",
			target:     a,
			candidates: []uuid.UUID{b},
			adj:        map[uuid.UUID][]uuid.UUID{b: {c}, c: {d}},
			want:       false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := createsCycle(tc.target, tc.candidates, tc.adj)
			if got != tc.want {
				t.Fatalf("createsCycle = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMeetsAutoRuleAndOutOfOrderSignals(t *testing.T) {
	t.Parallel()
	pct := func(v float64) *float64 { return &v }

	ruleViewSubmitGrade := Rule{
		Mode:            ModeAuto,
		RequireView:     true,
		RequireSubmit:   true,
		RequireGrade:    true,
		MinGradePercent: pct(70),
	}

	// Out-of-order: grade arrives first (below threshold), then submit, then higher grade, then view.
	var sig Signals
	applyGradeSignal(&sig, 50, 100)
	if meetsAutoRule(ruleViewSubmitGrade, sig) {
		t.Fatal("should not complete with only grade 50%")
	}
	sig.Submitted = true
	if meetsAutoRule(ruleViewSubmitGrade, sig) {
		t.Fatal("should not complete with grade 50% and no view")
	}
	applyGradeSignal(&sig, 80, 100)
	// Lower re-delivered event must not regress highest observed grade percentage.
	applyGradeSignal(&sig, 40, 100)
	if sig.GradePercent == nil || *sig.GradePercent != 80 {
		t.Fatalf("grade percent = %v, want 80", sig.GradePercent)
	}
	if meetsAutoRule(ruleViewSubmitGrade, sig) {
		t.Fatal("should still require view")
	}
	sig.Viewed = true
	if !meetsAutoRule(ruleViewSubmitGrade, sig) {
		t.Fatal("expected rule to be satisfied once all 3 signals and >=70% grade met")
	}

	// Boundary check: exact 70.0% meets >= 70.0%.
	exactRule := Rule{Mode: ModeAuto, RequireGrade: true, MinGradePercent: pct(70)}
	if !meetsAutoRule(exactRule, Signals{Graded: true, GradePercent: pct(70)}) {
		t.Fatal("exact threshold 70% should satisfy min_grade_percent 70")
	}
	if meetsAutoRule(exactRule, Signals{Graded: true, GradePercent: pct(69.99)}) {
		t.Fatal("69.99% must not satisfy min_grade_percent 70")
	}
}
