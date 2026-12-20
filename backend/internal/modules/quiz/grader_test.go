package quiz

import (
	"testing"
)

func TestGradeAnswer(t *testing.T) {
	t.Parallel()
	mcq := Question{Kind: KindMCQ, Payload: Payload{Options: options("a", "b", "c"), CorrectOptionID: ptr("b")}}
	allOrNothing := Question{Kind: KindMultiSelect, Payload: Payload{
		Options: options("a", "b", "c", "d"), CorrectOptionIDs: []string{"a", "c"}, Scoring: ptr(ScoringAllOrNothing),
	}}
	partial := Question{Kind: KindMultiSelect, Payload: Payload{
		Options: options("a", "b", "c", "d"), CorrectOptionIDs: []string{"a", "b", "c"}, Scoring: ptr(ScoringPartial),
	}}
	trueFalse := Question{Kind: KindTrueFalse, Payload: Payload{CorrectAnswer: ptr(false)}}
	short := Question{Kind: KindShortAnswer, Payload: Payload{AcceptedAnswers: []string{"New York", "NYC"}, CaseSensitive: ptr(false)}}
	shortCase := Question{Kind: KindShortAnswer, Payload: Payload{AcceptedAnswers: []string{"pH"}, CaseSensitive: ptr(true)}}
	essay := Question{Kind: KindEssay}

	tests := []struct {
		name     string
		question Question
		answer   Answer
		points   float64
		correct  *bool
		manual   bool
	}{
		{name: "mcq right", question: mcq, answer: Answer{OptionID: ptr("b")}, points: 2, correct: ptr(true)},
		{name: "mcq wrong", question: mcq, answer: Answer{OptionID: ptr("a")}, correct: ptr(false)},
		{name: "mcq unanswered", question: mcq, correct: ptr(false)},

		{name: "all_or_nothing exact", question: allOrNothing, answer: Answer{OptionIDs: []string{"c", "a"}}, points: 2, correct: ptr(true)},
		{name: "all_or_nothing missing one", question: allOrNothing, answer: Answer{OptionIDs: []string{"a"}}, correct: ptr(false)},
		{name: "all_or_nothing one too many", question: allOrNothing, answer: Answer{OptionIDs: []string{"a", "b", "c"}}, correct: ptr(false)},
		{name: "all_or_nothing unanswered", question: allOrNothing, correct: ptr(false)},

		{name: "partial exact", question: partial, answer: Answer{OptionIDs: []string{"a", "b", "c"}}, points: 2, correct: ptr(true)},
		// 2 of 3 right: 2 × 2/3 = 1.333…, stored as 1.33.
		{name: "partial two of three", question: partial, answer: Answer{OptionIDs: []string{"a", "b"}}, points: 1.33, correct: ptr(false)},
		// (2 right − 1 wrong) / 3.
		{name: "partial with a wrong choice", question: partial, answer: Answer{OptionIDs: []string{"a", "b", "d"}}, points: 0.67, correct: ptr(false)},
		// Choosing everything is not rewarded: (3 − 1) / 3.
		{name: "partial choosing all", question: partial, answer: Answer{OptionIDs: []string{"a", "b", "c", "d"}}, points: 1.33, correct: ptr(false)},
		// Never below 0.
		{name: "partial only wrong", question: partial, answer: Answer{OptionIDs: []string{"d"}}, points: 0, correct: ptr(false)},
		{name: "partial unanswered", question: partial, points: 0, correct: ptr(false)},

		{name: "true_false right", question: trueFalse, answer: Answer{Value: ptr(false)}, points: 2, correct: ptr(true)},
		{name: "true_false wrong", question: trueFalse, answer: Answer{Value: ptr(true)}, correct: ptr(false)},
		{name: "true_false unanswered is not false", question: trueFalse, correct: ptr(false)},

		{name: "short_answer exact", question: short, answer: Answer{Text: ptr("NYC")}, points: 2, correct: ptr(true)},
		{name: "short_answer ignores case", question: short, answer: Answer{Text: ptr("new york")}, points: 2, correct: ptr(true)},
		{name: "short_answer trims and squashes", question: short, answer: Answer{Text: ptr("  New \t York\n")}, points: 2, correct: ptr(true)},
		{name: "short_answer wrong", question: short, answer: Answer{Text: ptr("Newark")}, correct: ptr(false)},
		{name: "short_answer blank", question: short, answer: Answer{Text: ptr("   ")}, correct: ptr(false)},
		{name: "short_answer case-sensitive right", question: shortCase, answer: Answer{Text: ptr(" pH ")}, points: 2, correct: ptr(true)},
		{name: "short_answer case-sensitive wrong", question: shortCase, answer: Answer{Text: ptr("PH")}, correct: ptr(false)},

		{name: "essay answered waits for a grader", question: essay, answer: Answer{Text: ptr("My essay")}, manual: true},
		{name: "essay blank scores 0", question: essay, answer: Answer{Text: ptr(" \n ")}},
		{name: "essay unanswered scores 0", question: essay},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := gradeAnswer(tt.question, 2, tt.answer)
			if got.Manual != tt.manual || got.Points != tt.points || !samePointer(got.Correct, tt.correct) {
				t.Errorf("grade = {points %v correct %v manual %v}, want {points %v correct %v manual %v}",
					got.Points, deref(got.Correct), got.Manual, tt.points, deref(tt.correct), tt.manual)
			}
		})
	}
}

func samePointer[T comparable](a, b *T) bool {
	return (a == nil) == (b == nil) && (a == nil || *a == *b)
}

func deref(b *bool) any {
	if b == nil {
		return nil
	}
	return *b
}

func TestScaleScore(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                    string
		earned, total, maxScore float64
		want                    float64
	}{
		{name: "full marks", earned: 7, total: 7, maxScore: 100, want: 100},
		{name: "rounded to cents", earned: 1, total: 3, maxScore: 100, want: 33.33},
		{name: "rounded half up", earned: 2, total: 3, maxScore: 10, want: 6.67},
		{name: "nothing", earned: 0, total: 5, maxScore: 100, want: 0},
		{name: "no points at all", earned: 0, total: 0, maxScore: 100, want: 0},
		{name: "never above max", earned: 9.999, total: 9.99, maxScore: 50, want: 50},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := scaleScore(tt.earned, tt.total, tt.maxScore); got != tt.want {
				t.Errorf("scaleScore = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTotalPoints(t *testing.T) {
	t.Parallel()
	if got := totalPoints([]Slot{{Points: 0.1}, {Points: 0.2}, {Points: 1.5}}); got != 1.8 {
		t.Errorf("totalPoints = %v, want 1.8", got)
	}
}

func TestAggregateQuizScore(t *testing.T) {
	t.Parallel()
	attempts := []GradedAttempt{
		{Number: 2, Score: 100, MaxScore: 100},
		{Number: 1, Score: 50, MaxScore: 100},
		{Number: 3, Score: 25, MaxScore: 100},
	}
	tests := []struct {
		name      string
		method    string
		targetMax float64
		attempts  []GradedAttempt
		want      float64
		wantOK    bool
	}{
		{name: "empty returns false", method: GradingMethodHighest, targetMax: 100, want: 0, wantOK: false},
		{name: "highest", method: GradingMethodHighest, targetMax: 100, attempts: attempts, want: 100, wantOK: true},
		{name: "average rounded to two decimals", method: GradingMethodAverage, targetMax: 100, attempts: attempts, want: 58.33, wantOK: true},
		{name: "first by lowest attempt_number", method: GradingMethodFirst, targetMax: 100, attempts: attempts, want: 50, wantOK: true},
		{name: "last by highest attempt_number", method: GradingMethodLast, targetMax: 100, attempts: attempts, want: 25, wantOK: true},
		{
			name: "rescales attempts taken under older max_score", method: GradingMethodAverage, targetMax: 100,
			attempts: []GradedAttempt{
				{Number: 1, Score: 40, MaxScore: 50},  // 80/100
				{Number: 2, Score: 60, MaxScore: 100}, // 60/100
			},
			want: 70, wantOK: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := aggregateQuizScore(tt.method, tt.targetMax, tt.attempts)
			if ok != tt.wantOK || got != tt.want {
				t.Errorf("aggregateQuizScore(%q) = (%v, %v), want (%v, %v)", tt.method, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}
