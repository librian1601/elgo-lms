package completion

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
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

func TestCompletedAt(t *testing.T) {
	t.Parallel()
	first, second, untracked := uuid.New(), uuid.New(), uuid.New()
	early := time.Date(2026, time.December, 1, 8, 0, 0, 0, time.UTC)
	late := early.Add(48 * time.Hour)
	rules := []Rule{
		{ActivityID: first, Mode: ModeManual}, {ActivityID: second, Mode: ModeAuto}, {ActivityID: untracked, Mode: ModeNone},
	}
	done := func(id uuid.UUID, at time.Time) State {
		return State{ActivityID: id, Status: StatusCompleted, CompletedAt: &at}
	}
	tests := []struct {
		name   string
		rules  []Rule
		states []State
		want   *time.Time
	}{
		{"nothing is tracked", []Rule{{ActivityID: untracked, Mode: ModeNone}}, nil, nil},
		{"no rules", nil, []State{done(first, early)}, nil},
		{"one is missing", rules, []State{done(first, early)}, nil},
		{"one is incomplete", rules, []State{done(first, early), {ActivityID: second, Status: StatusIncomplete}}, nil},
		{"all are completed", rules, []State{done(first, late), done(second, early)}, &late},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := completedAt(tc.rules, tc.states)
			if (got == nil) != (tc.want == nil) || (got != nil && !got.Equal(*tc.want)) {
				t.Errorf("completedAt = %v, want %v", got, tc.want)
			}
		})
	}
}

// oneActivity is a course with a single activity that is completed by hand. It
// ends the request right before the completion is saved, as a browser does when
// the learner leaves the page.
type oneActivity struct {
	Store
	Activities
	endRequest context.CancelFunc
	activity   ActivityInfo
	saved      []State
	published  []eventbus.Event
}

func (f *oneActivity) Settings(_ context.Context, courseID uuid.UUID) (CourseSettings, error) {
	return CourseSettings{CourseID: courseID, CompletionEnabled: true}, nil
}

func (f *oneActivity) View(context.Context, uuid.UUID, uuid.UUID) (ActivityInfo, bool, error) {
	return f.activity, false, nil
}

func (f *oneActivity) ListVisible(ctx context.Context, _, _ uuid.UUID) ([]ActivityInfo, error) {
	return []ActivityInfo{f.activity}, ctx.Err()
}

func (f *oneActivity) GetRule(context.Context, uuid.UUID) (Rule, error) {
	return Rule{ActivityID: f.activity.ID, Mode: ModeManual}, nil
}

func (f *oneActivity) ListRules(ctx context.Context, _ []uuid.UUID) ([]Rule, error) {
	return []Rule{{ActivityID: f.activity.ID, Mode: ModeManual}}, ctx.Err()
}

func (f *oneActivity) GetCompletion(context.Context, uuid.UUID, uuid.UUID) (State, error) {
	f.endRequest()
	return State{}, apperr.ErrNotFound
}

func (f *oneActivity) UpsertCompletion(ctx context.Context, state State) (State, error) {
	if err := ctx.Err(); err != nil {
		return State{}, err
	}
	f.saved = append(f.saved, state)
	return state, nil
}

func (f *oneActivity) ListUserCompletions(ctx context.Context, _ uuid.UUID, _ []uuid.UUID) ([]State, error) {
	return f.saved, ctx.Err()
}

func (f *oneActivity) PublishAsync(_ context.Context, event eventbus.Event) error {
	f.published = append(f.published, event)
	return nil
}

func TestCompletionOutlivesItsRequest(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	course := &oneActivity{endRequest: cancel, activity: ActivityInfo{ID: uuid.New(), CourseID: uuid.New()}}
	service := NewService(Dependencies{Store: course, Courses: course, Activities: course, Publisher: course})
	learner := uuid.New()

	if _, err := service.SetManualCompletion(ctx, learner, course.activity.ID, StatusCompleted); err != nil {
		t.Fatalf("SetManualCompletion after the request ended: %v", err)
	}
	if len(course.saved) != 1 || len(course.published) != 1 {
		t.Fatalf("saved %d completions and published %d events, want 1 and 1", len(course.saved), len(course.published))
	}
	event, ok := course.published[0].(CourseCompleted)
	if !ok || event.CourseID != course.activity.CourseID || event.UserID != learner {
		t.Errorf("published %#v", course.published[0])
	}
}
