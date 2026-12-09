package main

import (
	"fmt"
	"math"
	"slices"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
)

// The question set, what every simulated student answers, and what the grader
// must make of it. The expectations are computed here independently of the
// server's grader, so that a grading bug shows up as a mismatch.

const (
	kindMCQ         generated.QuestionKind = "mcq"
	kindMultiSelect generated.QuestionKind = "multi_select"
	kindTrueFalse   generated.QuestionKind = "true_false"
	kindShortAnswer generated.QuestionKind = "short_answer"

	scoringAllOrNothing generated.MultiSelectScoring = "all_or_nothing"
	scoringPartial      generated.MultiSelectScoring = "partial"

	// quizMaxScore is the scale of attempt scores.
	quizMaxScore = 100.0
)

// objectiveKinds are cycled through, so every auto-graded kind is exercised.
var objectiveKinds = []generated.QuestionKind{kindMCQ, kindMultiSelect, kindTrueFalse, kindShortAnswer}

// questionSpec is one question of the load test quiz and its answer key.
type questionSpec struct {
	Index   int
	ID      uuid.UUID
	Kind    generated.QuestionKind
	Points  float64
	Prompt  string
	Payload generated.QuestionPayload
}

func optionList(ids ...string) *[]generated.QuestionOption {
	list := make([]generated.QuestionOption, len(ids))
	for i, id := range ids {
		list[i] = generated.QuestionOption{Id: id, Text: "Option " + id}
	}
	return &list
}

// buildQuestions returns n questions: the kinds in turn, worth 1, 2 or 3
// points, and multi-select questions alternately scored all-or-nothing and
// partially.
func buildQuestions(n int) []questionSpec {
	specs := make([]questionSpec, n)
	for i := range specs {
		spec := questionSpec{
			Index:  i,
			Kind:   objectiveKinds[i%len(objectiveKinds)],
			Points: float64(1 + i%3),
			Prompt: fmt.Sprintf("Load test question %d", i+1),
		}
		switch spec.Kind {
		case kindMCQ:
			correct := []string{"a", "b", "c", "d"}[i%4]
			spec.Payload = generated.QuestionPayload{Options: optionList("a", "b", "c", "d"), CorrectOptionId: &correct}
		case kindMultiSelect:
			scoring := scoringAllOrNothing
			if (i/len(objectiveKinds))%2 == 1 {
				scoring = scoringPartial
			}
			spec.Payload = generated.QuestionPayload{
				Options: optionList("a", "b", "c", "d", "e"), CorrectOptionIds: &[]string{"a", "c"}, Scoring: &scoring,
			}
		case kindTrueFalse:
			correct := i%2 == 0
			spec.Payload = generated.QuestionPayload{CorrectAnswer: &correct}
		default:
			caseSensitive := false
			spec.Payload = generated.QuestionPayload{
				AcceptedAnswers: &[]string{"Jakarta", "DKI Jakarta"}, CaseSensitive: &caseSensitive,
			}
		}
		specs[i] = spec
	}
	return specs
}

// answerState is how a student finally answers a question.
type answerState int

const (
	stateCorrect answerState = iota
	stateWrong
	// stateBlank is never saved: the submit fills in an empty response.
	stateBlank
)

// finalState spreads correct, wrong and blank answers over the students, so
// that scores differ and every grading path is checked.
func finalState(student, question int) answerState {
	switch {
	case (student+question)%11 == 10:
		return stateBlank
	case (student*7+question*3)%4 == 0:
		return stateWrong
	default:
		return stateCorrect
	}
}

func ptr[T any](v T) *T { return &v }

// answerFor is the payload of an answer in the given state. The forms vary on
// purpose: multi-select ids out of order and a short answer with odd spacing
// and case, which the server must normalize or accept.
func answerFor(spec questionSpec, state answerState) generated.AnswerPayload {
	correct := state == stateCorrect
	switch spec.Kind {
	case kindMCQ:
		id := *spec.Payload.CorrectOptionId
		if !correct {
			// The next option round the four: a real option, but not the key.
			id = map[string]string{"a": "b", "b": "c", "c": "d", "d": "a"}[id]
		}
		return generated.AnswerPayload{OptionId: &id}
	case kindMultiSelect:
		if correct {
			return generated.AnswerPayload{OptionIds: &[]string{"c", "a"}}
		}
		// Half of the correct set: half credit under partial scoring.
		return generated.AnswerPayload{OptionIds: &[]string{"a"}}
	case kindTrueFalse:
		value := *spec.Payload.CorrectAnswer
		if !correct {
			value = !value
		}
		return generated.AnswerPayload{Value: &value}
	default:
		if correct {
			return generated.AnswerPayload{Text: ptr("  jaKARTA ")}
		}
		return generated.AnswerPayload{Text: ptr("Bandung")}
	}
}

// draftFor is an earlier answer that the final one replaces: the opposite of
// the final state, so a stale write that wins would change the grade.
func draftFor(spec questionSpec, final answerState) generated.AnswerPayload {
	if final == stateCorrect {
		return answerFor(spec, stateWrong)
	}
	return answerFor(spec, stateCorrect)
}

// waveAnswer is what a student sends for a question in a wave: drafts first,
// the final answer in the last wave.
func waveAnswer(spec questionSpec, final answerState, wave, waves int) generated.AnswerPayload {
	if wave < waves {
		return draftFor(spec, final)
	}
	return answerFor(spec, final)
}

// expectedResponse is what quiz_responses must hold for one question after
// the submit.
type expectedResponse struct {
	Seq     int64
	Answer  generated.AnswerPayload
	Correct bool
	Points  float64
}

// expectResponse grades the final answer the way the quiz rules say:
// all-or-nothing unless partial multi-select scoring gives credit for each
// right choice minus each wrong one.
func expectResponse(spec questionSpec, final answerState, waves int) expectedResponse {
	if final == stateBlank {
		return expectedResponse{Seq: 0}
	}
	expected := expectedResponse{Seq: int64(waves), Answer: normalizedAnswer(answerFor(spec, final))}
	if final == stateCorrect {
		expected.Correct, expected.Points = true, spec.Points
		return expected
	}
	if spec.Kind == kindMultiSelect && *spec.Payload.Scoring == scoringPartial {
		// One of two correct options and nothing wrong.
		expected.Points = round2(spec.Points * 0.5)
	}
	return expected
}

// expectedScore scales the expected points of an attempt to quizMaxScore.
func expectedScore(specs []questionSpec, student, waves int) float64 {
	earned, total := 0.0, 0.0
	for _, spec := range specs {
		total += spec.Points
		earned += expectResponse(spec, finalState(student, spec.Index), waves).Points
	}
	if total == 0 {
		return 0
	}
	return min(max(round2(earned/total*quizMaxScore), 0), quizMaxScore)
}

// normalizedAnswer is an answer as the server stores it: multi-select ids
// sorted.
func normalizedAnswer(answer generated.AnswerPayload) generated.AnswerPayload {
	if answer.OptionIds != nil {
		sorted := slices.Clone(*answer.OptionIds)
		slices.Sort(sorted)
		answer.OptionIds = &sorted
	}
	return answer
}

// sameAnswer compares a stored answer with the expected one.
func sameAnswer(stored, expected generated.AnswerPayload) bool {
	stored, expected = normalizedAnswer(stored), normalizedAnswer(expected)
	return equalPtr(stored.OptionId, expected.OptionId) &&
		equalPtr(stored.Value, expected.Value) &&
		equalPtr(stored.Text, expected.Text) &&
		equalSlicePtr(stored.OptionIds, expected.OptionIds)
}

func equalPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func equalSlicePtr(a, b *[]string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return slices.Equal(*a, *b)
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// samePoints compares amounts stored as NUMERIC(6,2).
func samePoints(a, b float64) bool {
	return math.Abs(a-b) < 0.005
}
