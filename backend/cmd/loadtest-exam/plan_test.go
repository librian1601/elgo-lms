package main

import (
	"slices"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
)

func TestBuildQuestionsCyclesKindsPointsAndScoring(t *testing.T) {
	t.Parallel()
	specs := buildQuestions(8)
	wantKinds := []generated.QuestionKind{
		kindMCQ, kindMultiSelect, kindTrueFalse, kindShortAnswer,
		kindMCQ, kindMultiSelect, kindTrueFalse, kindShortAnswer,
	}
	for i, spec := range specs {
		if spec.Kind != wantKinds[i] {
			t.Errorf("question %d kind = %s, want %s", i, spec.Kind, wantKinds[i])
		}
		if spec.Points != float64(1+i%3) {
			t.Errorf("question %d points = %v, want %v", i, spec.Points, 1+i%3)
		}
	}
	if got := *specs[1].Payload.Scoring; got != scoringAllOrNothing {
		t.Errorf("first multi-select scoring = %s, want all_or_nothing", got)
	}
	if got := *specs[5].Payload.Scoring; got != scoringPartial {
		t.Errorf("second multi-select scoring = %s, want partial", got)
	}
}

func TestAnswersAreValidAndDistinct(t *testing.T) {
	t.Parallel()
	for _, spec := range buildQuestions(8) {
		right, wrong := answerFor(spec, stateCorrect), answerFor(spec, stateWrong)
		if sameAnswer(right, wrong) {
			t.Errorf("%s: the wrong answer equals the right one", spec.Kind)
		}
		if spec.Kind == kindMCQ {
			ids := make([]string, 0, len(*spec.Payload.Options))
			for _, option := range *spec.Payload.Options {
				ids = append(ids, option.Id)
			}
			if !slices.Contains(ids, *wrong.OptionId) || *wrong.OptionId == *spec.Payload.CorrectOptionId {
				t.Errorf("mcq wrong answer %q must be another option of %v", *wrong.OptionId, ids)
			}
		}
		if draft := draftFor(spec, stateCorrect); !sameAnswer(draft, wrong) {
			t.Errorf("%s: the draft of a correct answer must be the wrong one", spec.Kind)
		}
	}
}

func TestExpectResponse(t *testing.T) {
	t.Parallel()
	specs := buildQuestions(8)
	tests := []struct {
		name        string
		spec        questionSpec
		state       answerState
		wantSeq     int64
		wantCorrect bool
		wantPoints  float64
	}{
		{"correct mcq earns its points", specs[0], stateCorrect, 3, true, 1},
		{"wrong mcq earns nothing", specs[0], stateWrong, 3, false, 0},
		{"half a multi-select is wrong under all_or_nothing", specs[1], stateWrong, 3, false, 0},
		{"half a multi-select earns half under partial", specs[5], stateWrong, 3, false, 1.5},
		{"correct short answer despite case and spaces", specs[3], stateCorrect, 3, true, 1},
		{"a blank answer is never sent", specs[2], stateBlank, 0, false, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := expectResponse(tt.spec, tt.state, 3)
			if got.Seq != tt.wantSeq || got.Correct != tt.wantCorrect || !samePoints(got.Points, tt.wantPoints) {
				t.Errorf("expectResponse = seq %d correct %v points %v, want seq %d correct %v points %v",
					got.Seq, got.Correct, got.Points, tt.wantSeq, tt.wantCorrect, tt.wantPoints)
			}
		})
	}
}

func TestExpectedScore(t *testing.T) {
	t.Parallel()
	// Student 0 on four questions worth 1, 2, 3 and 1 points answers the first
	// wrong and the rest right: 6 of 7 points.
	specs := buildQuestions(4)
	for q, want := range []answerState{stateWrong, stateCorrect, stateCorrect, stateCorrect} {
		if got := finalState(0, q); got != want {
			t.Fatalf("finalState(0, %d) = %d, want %d", q, got, want)
		}
	}
	if got := expectedScore(specs, 0, 3); got != 85.71 {
		t.Errorf("expectedScore = %v, want 85.71", got)
	}
}

func TestFinalStatesVary(t *testing.T) {
	t.Parallel()
	seen := map[answerState]int{}
	scores := map[float64]bool{}
	specs := buildQuestions(10)
	for student := range 200 {
		for q := range 10 {
			seen[finalState(student, q)]++
		}
		scores[expectedScore(specs, student, 3)] = true
	}
	for _, state := range []answerState{stateCorrect, stateWrong, stateBlank} {
		if seen[state] == 0 {
			t.Errorf("no answer in state %d", state)
		}
	}
	if len(scores) < 5 {
		t.Errorf("only %d distinct scores; grading would barely be checked", len(scores))
	}
}

func TestSameAnswer(t *testing.T) {
	t.Parallel()
	ids := func(v ...string) generated.AnswerPayload { return generated.AnswerPayload{OptionIds: &v} }
	tests := []struct {
		name string
		a, b generated.AnswerPayload
		want bool
	}{
		{"option ids in another order", ids("c", "a"), ids("a", "c"), true},
		{"different option ids", ids("a"), ids("a", "c"), false},
		{"text must match exactly", generated.AnswerPayload{Text: ptr(" x")}, generated.AnswerPayload{Text: ptr("x")}, false},
		{"empty answers", generated.AnswerPayload{}, generated.AnswerPayload{}, true},
		{"empty against a value", generated.AnswerPayload{}, generated.AnswerPayload{Value: ptr(false)}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := sameAnswer(tt.a, tt.b); got != tt.want {
				t.Errorf("sameAnswer = %v, want %v", got, tt.want)
			}
		})
	}
}
