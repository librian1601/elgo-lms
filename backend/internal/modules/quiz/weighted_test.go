package quiz

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// weightedOptions builds options a…, weighing them as given.
func weightedOptions(weights ...float64) []Option {
	list := make([]Option, len(weights))
	for i, w := range weights {
		id := string(rune('a' + i))
		list[i] = Option{ID: id, Text: "Option " + id, Weight: ptr(w)}
	}
	return list
}

func TestNormalizeWeightedPayload(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		kind    string
		payload Payload
		field   string // empty when accepted
	}{
		{name: "five weights", kind: KindWeightedMCQ, payload: Payload{Options: weightedOptions(5, 4, 3, 2, 1)}},
		{name: "zero weights allowed beside a positive one", kind: KindWeightedMCQ, payload: Payload{Options: weightedOptions(0, 0, 1)}},
		{name: "decimal weight", kind: KindWeightedMCQ, payload: Payload{Options: weightedOptions(0.5, 1000)}},
		{name: "lock and explanation", kind: KindWeightedMCQ, payload: Payload{
			Options: weightedOptions(1, 2), LockOptionOrder: ptr(true), Explanation: ptr("<p>Why</p>"),
		}},
		{name: "one option", kind: KindWeightedMCQ, payload: Payload{Options: weightedOptions(5)}, field: "payload.options"},
		{name: "too many options", kind: KindWeightedMCQ, payload: Payload{Options: weightedOptions(make([]float64, maxOptions+1)...)}, field: "payload.options"},
		{name: "duplicate ids", kind: KindWeightedMCQ, payload: Payload{Options: []Option{
			{ID: "a", Text: "A", Weight: ptr(1.0)}, {ID: "a", Text: "B", Weight: ptr(2.0)},
		}}, field: "payload.options"},
		{name: "blank text", kind: KindWeightedMCQ, payload: Payload{Options: []Option{
			{ID: "a", Text: "<p> </p>", Weight: ptr(1.0)}, {ID: "b", Text: "B", Weight: ptr(2.0)},
		}}, field: "payload.options"},
		{name: "missing weight", kind: KindWeightedMCQ, payload: Payload{Options: []Option{
			{ID: "a", Text: "A", Weight: ptr(1.0)}, {ID: "b", Text: "B"},
		}}, field: "payload.options"},
		{name: "negative weight", kind: KindWeightedMCQ, payload: Payload{Options: weightedOptions(-1, 2)}, field: "payload.options"},
		{name: "weight above 1000", kind: KindWeightedMCQ, payload: Payload{Options: weightedOptions(1000.5, 2)}, field: "payload.options"},
		{name: "NaN weight", kind: KindWeightedMCQ, payload: Payload{Options: weightedOptions(math.NaN(), 2)}, field: "payload.options"},
		{name: "infinite weight", kind: KindWeightedMCQ, payload: Payload{Options: weightedOptions(math.Inf(1), 2)}, field: "payload.options"},
		{name: "all zero", kind: KindWeightedMCQ, payload: Payload{Options: weightedOptions(0, 0)}, field: "payload.options"},
		{name: "correct_option_id refused", kind: KindWeightedMCQ, payload: Payload{Options: weightedOptions(1, 2), CorrectOptionID: ptr("a")}, field: "payload.correct_option_id"},
		{name: "correct_option_ids refused", kind: KindWeightedMCQ, payload: Payload{Options: weightedOptions(1, 2), CorrectOptionIDs: []string{"a"}}, field: "payload.correct_option_ids"},
		{name: "correct_answer refused", kind: KindWeightedMCQ, payload: Payload{Options: weightedOptions(1, 2), CorrectAnswer: ptr(true)}, field: "payload.correct_answer"},
		{name: "accepted_answers refused", kind: KindWeightedMCQ, payload: Payload{Options: weightedOptions(1, 2), AcceptedAnswers: []string{"x"}}, field: "payload.accepted_answers"},
		{name: "scoring refused", kind: KindWeightedMCQ, payload: Payload{Options: weightedOptions(1, 2), Scoring: ptr(ScoringPartial)}, field: "payload.scoring"},
		{name: "guidance refused", kind: KindWeightedMCQ, payload: Payload{Options: weightedOptions(1, 2), Guidance: ptr("x")}, field: "payload.guidance"},
		{name: "rubric refused", kind: KindWeightedMCQ, payload: Payload{Options: weightedOptions(1, 2), Rubric: ptr("x")}, field: "payload.rubric"},
		{name: "mcq refuses weights", kind: KindMCQ, payload: Payload{Options: weightedOptions(1, 2), CorrectOptionID: ptr("a")}, field: "payload.options"},
		{name: "multi_select refuses weights", kind: KindMultiSelect, payload: Payload{Options: weightedOptions(1, 2), CorrectOptionIDs: []string{"a"}}, field: "payload.options"},
		{name: "mcq refuses lock", kind: KindMCQ, payload: Payload{Options: options("a", "b"), CorrectOptionID: ptr("a"), LockOptionOrder: ptr(true)}, field: "payload.lock_option_order"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := normalizePayload(tt.kind, tt.payload)
			if tt.field != "" {
				if invalidField(err) != tt.field {
					t.Fatalf("err = %v, want a validation error on %s", err, tt.field)
				}
				return
			}
			if err != nil {
				t.Fatalf("normalizePayload: %v", err)
			}
			if got.LockOptionOrder == nil {
				t.Errorf("lock_option_order not filled in: %+v", got)
			}
			for i, option := range got.Options {
				if option.Weight == nil || *option.Weight != *tt.payload.Options[i].Weight {
					t.Errorf("option %d weight = %v, want %v", i, option.Weight, *tt.payload.Options[i].Weight)
				}
			}
		})
	}
}

func TestNormalizeWeightedPayloadSanitizes(t *testing.T) {
	t.Parallel()
	got, err := normalizePayload(KindWeightedMCQ, Payload{
		Options: []Option{
			{ID: "a", Text: `<p>Ok</p><script>alert(1)</script>`, Weight: ptr(1.0)},
			{ID: "b", Text: `<img src="/api/v1/course-media/0197a3b2-1111-7000-8000-000000000001.png" alt="x" onerror="alert(1)">`, Weight: ptr(2.0)},
		},
		Explanation: ptr(`<p onclick="x()">Because</p>`),
	})
	if err != nil {
		t.Fatalf("normalizePayload: %v", err)
	}
	raw := mustJSON(t, got)
	for _, bad := range []string{"<script", "onerror", "onclick"} {
		if strings.Contains(raw, bad) {
			t.Errorf("%q survives sanitizing: %s", bad, raw)
		}
	}
	if !strings.Contains(got.Options[1].Text, "/api/v1/course-media/") {
		t.Errorf("course media image dropped: %q", got.Options[1].Text)
	}
	if got.LockOptionOrder == nil || *got.LockOptionOrder {
		t.Errorf("lock_option_order = %v, want false", got.LockOptionOrder)
	}
}

func TestGradeWeighted(t *testing.T) {
	t.Parallel()
	tkp := Question{Kind: KindWeightedMCQ, Payload: Payload{Options: weightedOptions(5, 4, 3, 2, 1)}}
	// Out of 5 points every weight scores itself.
	for i, want := range []float64{5, 4, 3, 2, 1} {
		id := string(rune('a' + i))
		got := gradeAnswer(tkp, 5, Answer{OptionID: ptr(id)})
		if got.Points != want || got.Correct == nil || *got.Correct != (want == 5) || got.Manual {
			t.Errorf("option %s: grade = %+v (correct %v), want %v", id, got, deref(got.Correct), want)
		}
	}

	shuffledWeights := Question{Kind: KindWeightedMCQ, Payload: Payload{Options: weightedOptions(3, 5, 1, 4, 2)}}
	tests := []struct {
		name     string
		question Question
		points   float64
		answer   Answer
		want     float64
		correct  bool
	}{
		{name: "highest anywhere", question: shuffledWeights, points: 5, answer: Answer{OptionID: ptr("b")}, want: 5, correct: true},
		{name: "proportional", question: shuffledWeights, points: 10, answer: Answer{OptionID: ptr("d")}, want: 8},
		// 2 × 1/3 = 0.666…, stored to the cent.
		{name: "rounded", question: Question{Kind: KindWeightedMCQ, Payload: Payload{Options: weightedOptions(1, 3)}}, points: 2, answer: Answer{OptionID: ptr("a")}, want: 0.67},
		{name: "zero weight", question: Question{Kind: KindWeightedMCQ, Payload: Payload{Options: weightedOptions(0, 3)}}, points: 2, answer: Answer{OptionID: ptr("a")}, want: 0},
		{name: "ties are all correct", question: Question{Kind: KindWeightedMCQ, Payload: Payload{Options: weightedOptions(4, 4, 1)}}, points: 2, answer: Answer{OptionID: ptr("b")}, want: 2, correct: true},
		{name: "unanswered", question: tkp, points: 5, want: 0},
		{name: "unknown option", question: tkp, points: 5, answer: Answer{OptionID: ptr("zz")}, want: 0},
		{name: "no positive weight left", question: Question{Kind: KindWeightedMCQ, Payload: Payload{Options: weightedOptions(0, 0)}}, points: 5, answer: Answer{OptionID: ptr("a")}, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := gradeAnswer(tt.question, tt.points, tt.answer)
			if got.Points != tt.want || got.Correct == nil || *got.Correct != tt.correct || got.Manual {
				t.Errorf("grade = {points %v correct %v}, want {points %v correct %v}", got.Points, deref(got.Correct), tt.want, tt.correct)
			}
		})
	}
}

func TestNormalizeWeightedAnswer(t *testing.T) {
	t.Parallel()
	question := Question{Kind: KindWeightedMCQ, Payload: Payload{Options: weightedOptions(1, 2)}}
	if got, err := normalizeAnswer(question, Answer{OptionID: ptr("b")}); err != nil || got.OptionID == nil || *got.OptionID != "b" {
		t.Errorf("normalizeAnswer(b) = %+v, %v", got, err)
	}
	for _, bad := range []Answer{
		{OptionID: ptr("zz")},
		{OptionIDs: []string{"a"}},
		{OptionID: ptr("a"), Text: ptr("x")},
		{Value: ptr(true)},
	} {
		if _, err := normalizeAnswer(question, bad); invalidField(err) != "answer_payload" {
			t.Errorf("normalizeAnswer(%+v) err = %v, want answer_payload", bad, err)
		}
	}
	if got, err := normalizeAnswer(question, Answer{}); err != nil || got.OptionID != nil {
		t.Errorf("clearing = %+v, %v", got, err)
	}
}

func TestAttemptQuestionHidesWeights(t *testing.T) {
	t.Parallel()
	question := Question{ID: uuid.New(), Kind: KindWeightedMCQ, Payload: Payload{
		Options: weightedOptions(5, 4, 3), Explanation: ptr("secret explanation"), LockOptionOrder: ptr(false),
	}}
	slot := Slot{QuestionID: question.ID, Points: 5, Options: []string{"c", "a", "b"}}

	hidden := attemptQuestion(question, slot, false, false)
	raw := mustJSON(t, hidden)
	if hidden.AnswerKey != nil {
		t.Errorf("answer key during the attempt: %s", raw)
	}
	for _, leak := range []string{`"weight"`, "secret explanation", "lock_option_order"} {
		if strings.Contains(raw, leak) {
			t.Errorf("%q leaks into %s", leak, raw)
		}
	}
	if ids := []string{hidden.Options[0].ID, hidden.Options[1].ID, hidden.Options[2].ID}; !slices.Equal(ids, slot.Options) {
		t.Errorf("options in order %v, want %v", ids, slot.Options)
	}
	// The stored question keeps its weights.
	if question.Payload.Options[0].Weight == nil {
		t.Error("stripping the view changed the question")
	}

	for _, staff := range []bool{false, true} {
		shown := attemptQuestion(question, slot, true, staff)
		if shown.AnswerKey == nil || len(shown.AnswerKey.Options) != 3 {
			t.Fatalf("staff=%v key = %+v", staff, shown.AnswerKey)
		}
		for i, want := range []float64{5, 4, 3} {
			if w := shown.AnswerKey.Options[i].Weight; w == nil || *w != want {
				t.Errorf("staff=%v key option %d weight = %v, want %v", staff, i, w, want)
			}
		}
		if shown.AnswerKey.Explanation == nil {
			t.Errorf("staff=%v key has no explanation", staff)
		}
		if strings.Contains(mustJSON(t, shown.Options), `"weight"`) {
			t.Errorf("staff=%v attempt options carry weights", staff)
		}
	}
}

func TestBuildSlotsLockOptionOrder(t *testing.T) {
	t.Parallel()
	free, locked, plain := uuid.New(), uuid.New(), uuid.New()
	byID := map[uuid.UUID]Question{
		free:   {ID: free, Kind: KindWeightedMCQ, Payload: Payload{Options: weightedOptions(1, 2, 3), LockOptionOrder: ptr(false)}},
		locked: {ID: locked, Kind: KindWeightedMCQ, Payload: Payload{Options: weightedOptions(1, 2, 3), LockOptionOrder: ptr(true)}},
		plain:  {ID: plain, Kind: KindMCQ, Payload: Payload{Options: options("a", "b", "c")}},
	}
	listed := []QuizQuestion{{QuestionID: free, Points: 1}, {QuestionID: locked, Points: 1}, {QuestionID: plain, Points: 1}}

	shuffled, err := buildSlots(listed, byID, Settings{ShuffleOptions: true}, nil, reverse)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"c", "b", "a"}, {"a", "b", "c"}, {"c", "b", "a"}}
	for i, slot := range shuffled {
		if !slices.Equal(slot.Options, want[i]) {
			t.Errorf("slot %d options = %v, want %v", i, slot.Options, want[i])
		}
	}

	unshuffled, err := buildSlots(listed, byID, Settings{}, nil, reverse)
	if err != nil {
		t.Fatal(err)
	}
	for i, slot := range unshuffled {
		if !slices.Equal(slot.Options, []string{"a", "b", "c"}) {
			t.Errorf("unshuffled slot %d options = %v", i, slot.Options)
		}
	}
}
