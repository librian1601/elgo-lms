package quiz

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func conflictCode(err error) string {
	var conflict *apperr.ConflictError
	if errors.As(err, &conflict) {
		return conflict.Code
	}
	return ""
}

// invalidField is the field a validation error names.
func invalidField(err error) string {
	var invalid *apperr.ValidationError
	if errors.As(err, &invalid) {
		for field := range invalid.Fields {
			return field
		}
	}
	return ""
}

func ptr[T any](v T) *T { return &v }

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal %+v: %v", v, err)
	}
	return string(raw)
}

func options(ids ...string) []Option {
	list := make([]Option, len(ids))
	for i, id := range ids {
		list[i] = Option{ID: id, Text: "Option " + id}
	}
	return list
}

func TestNormalizePayload(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		kind    string
		payload Payload
		field   string // empty when accepted
		check   func(t *testing.T, p Payload)
	}{
		// mcq
		{name: "mcq", kind: KindMCQ, payload: Payload{Options: options("a", "b"), CorrectOptionID: ptr("b")}},
		{name: "mcq without key", kind: KindMCQ, payload: Payload{Options: options("a", "b")}, field: "payload.correct_option_id"},
		{name: "mcq key is no option", kind: KindMCQ, payload: Payload{Options: options("a", "b"), CorrectOptionID: ptr("c")}, field: "payload.correct_option_id"},
		{name: "mcq with one option", kind: KindMCQ, payload: Payload{Options: options("a"), CorrectOptionID: ptr("a")}, field: "payload.options"},
		{name: "mcq with repeated ids", kind: KindMCQ, payload: Payload{Options: options("a", "a"), CorrectOptionID: ptr("a")}, field: "payload.options"},
		{name: "mcq with a bad id", kind: KindMCQ, payload: Payload{Options: options("a b", "c"), CorrectOptionID: ptr("c")}, field: "payload.options"},
		{name: "mcq with an empty option", kind: KindMCQ, payload: Payload{Options: []Option{{ID: "a", Text: " "}, {ID: "b", Text: "B"}}, CorrectOptionID: ptr("b")}, field: "payload.options"},
		{name: "mcq rejects empty wysiwyg html option", kind: KindMCQ, payload: Payload{Options: []Option{{ID: "a", Text: "<p>   </p><p><br></p>"}, {ID: "b", Text: "<p>Valid</p>"}}, CorrectOptionID: ptr("b")}, field: "payload.options"},
		{name: "multi_select accepts wysiwyg html and rejects blank html option", kind: KindMultiSelect, payload: Payload{Options: []Option{{ID: "a", Text: "<p></p>"}, {ID: "b", Text: "<p><strong>Valid</strong></p>"}}, CorrectOptionIDs: []string{"b"}}, field: "payload.options"},
		{name: "mcq with image-only course media option", kind: KindMCQ,
			payload: Payload{
				Options: []Option{
					{ID: "a", Text: `<img src="/api/v1/course-media/01950000-0000-7000-8000-000000000001.jpg" alt="formula">`},
					{ID: "b", Text: `<strong>42</strong>`},
				},
				CorrectOptionID: ptr("a"),
			},
			check: func(t *testing.T, p Payload) {
				if !strings.Contains(p.Options[0].Text, `/api/v1/course-media/01950000-0000-7000-8000-000000000001.jpg`) {
					t.Errorf("expected course-media img preserved, got %q", p.Options[0].Text)
				}
				if p.Options[1].Text != `<strong>42</strong>` {
					t.Errorf("expected safe html preserved, got %q", p.Options[1].Text)
				}
			}},
		{name: "mcq strips script from option while keeping valid image", kind: KindMCQ,
			payload: Payload{
				Options: []Option{
					{ID: "a", Text: `<script>alert(1)</script><img src="/api/v1/course-media/01950000-0000-7000-8000-000000000002.png" onerror="alert(2)">`},
					{ID: "b", Text: "Plain"},
				},
				CorrectOptionID: ptr("a"),
			},
			check: func(t *testing.T, p Payload) {
				if strings.Contains(p.Options[0].Text, "script") || strings.Contains(p.Options[0].Text, "onerror") {
					t.Errorf("unsafe markup survived in option: %q", p.Options[0].Text)
				}
				if !strings.Contains(p.Options[0].Text, `/api/v1/course-media/01950000-0000-7000-8000-000000000002.png`) {
					t.Errorf("valid image dropped from option: %q", p.Options[0].Text)
				}
			}},
		{name: "mcq rejects option containing only external image or svg", kind: KindMCQ,
			payload: Payload{
				Options: []Option{
					{ID: "a", Text: `<img src="https://evil.example/x.png"><svg onload="alert(1)"></svg>`},
					{ID: "b", Text: "Valid"},
				},
				CorrectOptionID: ptr("b"),
			},
			field: "payload.options"},
		{name: "mcq with many keys", kind: KindMCQ, payload: Payload{Options: options("a", "b"), CorrectOptionID: ptr("a"), CorrectOptionIDs: []string{"a"}}, field: "payload.correct_option_ids"},
		{name: "mcq with 51 options", kind: KindMCQ, payload: func() Payload {
			ids := make([]string, 51)
			for i := range ids {
				ids[i] = strings.Repeat("x", i+1)
			}
			return Payload{Options: options(ids...), CorrectOptionID: ptr("x")}
		}(), field: "payload.options"},

		// multi_select
		{name: "multi_select defaults to all_or_nothing", kind: KindMultiSelect,
			payload: Payload{Options: options("a", "b", "c"), CorrectOptionIDs: []string{"c", "a"}},
			check: func(t *testing.T, p Payload) {
				if *p.Scoring != ScoringAllOrNothing || !slices.Equal(p.CorrectOptionIDs, []string{"a", "c"}) {
					t.Errorf("payload = %+v", p)
				}
			}},
		{name: "multi_select partial", kind: KindMultiSelect, payload: Payload{Options: options("a", "b"), CorrectOptionIDs: []string{"a"}, Scoring: ptr(ScoringPartial)}},
		{name: "multi_select without keys", kind: KindMultiSelect, payload: Payload{Options: options("a", "b"), CorrectOptionIDs: []string{}}, field: "payload.correct_option_ids"},
		{name: "multi_select key is no option", kind: KindMultiSelect, payload: Payload{Options: options("a", "b"), CorrectOptionIDs: []string{"z"}}, field: "payload.correct_option_ids"},
		{name: "multi_select repeated key", kind: KindMultiSelect, payload: Payload{Options: options("a", "b"), CorrectOptionIDs: []string{"a", "a"}}, field: "payload.correct_option_ids"},
		{name: "multi_select unknown scoring", kind: KindMultiSelect, payload: Payload{Options: options("a", "b"), CorrectOptionIDs: []string{"a"}, Scoring: ptr("negative")}, field: "payload.scoring"},
		{name: "multi_select with mcq key", kind: KindMultiSelect, payload: Payload{Options: options("a", "b"), CorrectOptionIDs: []string{"a"}, CorrectOptionID: ptr("a")}, field: "payload.correct_option_id"},

		// true_false
		{name: "true_false", kind: KindTrueFalse, payload: Payload{CorrectAnswer: ptr(false)}},
		{name: "true_false without key", kind: KindTrueFalse, payload: Payload{}, field: "payload.correct_answer"},
		{name: "true_false with options", kind: KindTrueFalse, payload: Payload{CorrectAnswer: ptr(true), Options: []Option{}}, field: "payload.options"},

		// short_answer
		{name: "short_answer is trimmed and case-insensitive by default", kind: KindShortAnswer,
			payload: Payload{AcceptedAnswers: []string{"  New   York ", "new york", "NYC"}},
			check: func(t *testing.T, p Payload) {
				if !slices.Equal(p.AcceptedAnswers, []string{"New York", "new york", "NYC"}) || *p.CaseSensitive {
					t.Errorf("payload = %+v", p)
				}
			}},
		{name: "short_answer without answers", kind: KindShortAnswer, payload: Payload{AcceptedAnswers: []string{}}, field: "payload.accepted_answers"},
		{name: "short_answer blank answer", kind: KindShortAnswer, payload: Payload{AcceptedAnswers: []string{"  "}}, field: "payload.accepted_answers"},
		{name: "short_answer too long", kind: KindShortAnswer, payload: Payload{AcceptedAnswers: []string{strings.Repeat("a", 501)}}, field: "payload.accepted_answers"},
		{name: "short_answer with rubric", kind: KindShortAnswer, payload: Payload{AcceptedAnswers: []string{"a"}, Rubric: ptr("r")}, field: "payload.rubric"},

		// essay
		{name: "essay without anything", kind: KindEssay, payload: Payload{}},
		{name: "essay with guidance and rubric", kind: KindEssay, payload: Payload{Guidance: ptr("300 words"), Rubric: ptr("2 points per argument")}},
		{name: "essay with a NUL", kind: KindEssay, payload: Payload{Rubric: ptr("a\x00b")}, field: "payload.rubric"},
		{name: "essay with a key", kind: KindEssay, payload: Payload{AcceptedAnswers: []string{"a"}}, field: "payload.accepted_answers"},

		{name: "unknown kind", kind: "matching", payload: Payload{}, field: "kind"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := normalizePayload(tt.kind, tt.payload)
			if field := invalidField(err); field != tt.field || (err != nil) != (tt.field != "") {
				t.Fatalf("normalizePayload = %+v, %v; want field %q", got, err, tt.field)
			}
			if tt.check != nil {
				tt.check(t, got)
			}
		})
	}
}

func TestNormalizeQuestion(t *testing.T) {
	t.Parallel()
	valid := Question{Kind: KindTrueFalse, Prompt: "Is water wet?", Payload: Payload{CorrectAnswer: ptr(true)},
		DefaultPoints: 1, Tags: []string{" Physics ", "physics", "Basics"}}
	got, err := normalizeQuestion(valid)
	if err != nil || !slices.Equal(got.Tags, []string{"physics", "basics"}) {
		t.Fatalf("normalizeQuestion = %+v, %v", got, err)
	}

	tests := []struct {
		name  string
		edit  func(q *Question)
		field string
	}{
		{name: "blank prompt", edit: func(q *Question) { q.Prompt = " \n" }, field: "prompt"},
		{name: "long prompt", edit: func(q *Question) { q.Prompt = strings.Repeat("a", maxPromptLen+1) }, field: "prompt"},
		{name: "no points", edit: func(q *Question) { q.DefaultPoints = 0 }, field: "default_points"},
		{name: "three decimals", edit: func(q *Question) { q.DefaultPoints = 1.005 }, field: "default_points"},
		{name: "too many points", edit: func(q *Question) { q.DefaultPoints = 10000 }, field: "default_points"},
		{name: "empty tag", edit: func(q *Question) { q.Tags = []string{" "} }, field: "tags"},
		{name: "long tag", edit: func(q *Question) { q.Tags = []string{strings.Repeat("t", 51)} }, field: "tags"},
		{name: "control in tag", edit: func(q *Question) { q.Tags = []string{"a\tb"} }, field: "tags"},
		{name: "21 tags", edit: func(q *Question) {
			q.Tags = nil
			for i := range 21 {
				q.Tags = append(q.Tags, strings.Repeat("t", i+1))
			}
		}, field: "tags"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			question := valid
			question.Tags = slices.Clone(valid.Tags)
			tt.edit(&question)
			if _, err := normalizeQuestion(question); invalidField(err) != tt.field {
				t.Errorf("normalizeQuestion = %v, want field %q", err, tt.field)
			}
		})
	}
}

// keyFields are the JSON names that give an answer away.
var keyFields = []string{"correct_option_id", "correct_option_ids", "scoring", "correct_answer",
	"accepted_answers", "case_sensitive", "rubric"}

func TestAttemptQuestionHidesAnswerKeys(t *testing.T) {
	t.Parallel()
	questions := []Question{
		{ID: uuid.New(), Kind: KindMCQ, Payload: Payload{Options: options("a", "b", "c"), CorrectOptionID: ptr("a")}},
		{ID: uuid.New(), Kind: KindMultiSelect, Payload: Payload{Options: options("a", "b"), CorrectOptionIDs: []string{"b"}, Scoring: ptr(ScoringPartial)}},
		{ID: uuid.New(), Kind: KindTrueFalse, Payload: Payload{CorrectAnswer: ptr(true)}},
		{ID: uuid.New(), Kind: KindShortAnswer, Payload: Payload{AcceptedAnswers: []string{"Jakarta"}, CaseSensitive: ptr(false)}},
		{ID: uuid.New(), Kind: KindEssay, Payload: Payload{Guidance: ptr("Be brief"), Rubric: ptr("secret rubric")}},
	}
	for _, question := range questions {
		t.Run(question.Kind, func(t *testing.T) {
			t.Parallel()
			slot := Slot{QuestionID: question.ID, Points: 2, Options: []string{"c", "a", "b"}}

			hidden := attemptQuestion(question, slot, false, false)
			raw := mustJSON(t, hidden)
			if hidden.AnswerKey != nil {
				t.Errorf("answer key during the attempt: %s", raw)
			}
			for _, field := range append(keyFields, "secret rubric", "Jakarta") {
				if strings.Contains(raw, field) {
					t.Errorf("%q leaks into %s", field, raw)
				}
			}
			if question.Kind == KindMCQ {
				if ids := []string{hidden.Options[0].ID, hidden.Options[1].ID, hidden.Options[2].ID}; !slices.Equal(ids, slot.Options) {
					t.Errorf("options in order %v, want %v", ids, slot.Options)
				}
			}
			if question.Kind == KindEssay && (hidden.Guidance == nil || *hidden.Guidance != "Be brief") {
				t.Errorf("guidance = %v", hidden.Guidance)
			}

			// With the results a student sees the key but never the rubric.
			student := attemptQuestion(question, slot, true, false)
			if student.AnswerKey == nil || student.AnswerKey.Rubric != nil || student.AnswerKey.Options != nil {
				t.Errorf("student key = %+v", student.AnswerKey)
			}
			staff := attemptQuestion(question, slot, true, true)
			if question.Kind == KindEssay && (staff.AnswerKey == nil || staff.AnswerKey.Rubric == nil) {
				t.Errorf("staff key = %+v", staff.AnswerKey)
			}
		})
	}
}

func TestOrderOptions(t *testing.T) {
	t.Parallel()
	// "d" was added after the attempt started, "b" was removed.
	got := orderOptions(options("a", "c", "d"), []string{"c", "b", "a"})
	ids := make([]string, len(got))
	for i, option := range got {
		ids[i] = option.ID
	}
	if !slices.Equal(ids, []string{"c", "a", "d"}) {
		t.Errorf("order = %v", ids)
	}
	if orderOptions(nil, []string{"a"}) != nil {
		t.Error("a question without options got some")
	}
}

func TestNormalizeAnswer(t *testing.T) {
	t.Parallel()
	mcq := Question{Kind: KindMCQ, Payload: Payload{Options: options("a", "b")}}
	multi := Question{Kind: KindMultiSelect, Payload: Payload{Options: options("a", "b", "c")}}
	trueFalse := Question{Kind: KindTrueFalse}
	short := Question{Kind: KindShortAnswer}
	essay := Question{Kind: KindEssay}

	tests := []struct {
		name     string
		question Question
		answer   Answer
		invalid  bool
		want     Answer
	}{
		{name: "empty clears", question: mcq, answer: Answer{}},
		{name: "mcq", question: mcq, answer: Answer{OptionID: ptr("b")}, want: Answer{OptionID: ptr("b")}},
		{name: "mcq unknown option", question: mcq, answer: Answer{OptionID: ptr("z")}, invalid: true},
		{name: "mcq as text", question: mcq, answer: Answer{Text: ptr("b")}, invalid: true},
		{name: "multi_select is sorted", question: multi, answer: Answer{OptionIDs: []string{"c", "a"}}, want: Answer{OptionIDs: []string{"a", "c"}}},
		{name: "multi_select repeats", question: multi, answer: Answer{OptionIDs: []string{"a", "a"}}, invalid: true},
		{name: "multi_select unknown", question: multi, answer: Answer{OptionIDs: []string{"z"}}, invalid: true},
		{name: "multi_select as option_id", question: multi, answer: Answer{OptionID: ptr("a")}, invalid: true},
		{name: "true_false", question: trueFalse, answer: Answer{Value: ptr(false)}, want: Answer{Value: ptr(false)}},
		{name: "true_false as text", question: trueFalse, answer: Answer{Text: ptr("true")}, invalid: true},
		{name: "short_answer", question: short, answer: Answer{Text: ptr(" Jakarta ")}, want: Answer{Text: ptr(" Jakarta ")}},
		{name: "short_answer too long", question: short, answer: Answer{Text: ptr(strings.Repeat("a", 501))}, invalid: true},
		{name: "essay may be long", question: essay, answer: Answer{Text: ptr(strings.Repeat("a", 50000))}, want: Answer{Text: ptr(strings.Repeat("a", 50000))}},
		{name: "essay too long", question: essay, answer: Answer{Text: ptr(strings.Repeat("a", 50001))}, invalid: true},
		{name: "essay with a NUL", question: essay, answer: Answer{Text: ptr("a\x00")}, invalid: true},
		{name: "essay as value", question: essay, answer: Answer{Value: ptr(true)}, invalid: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := normalizeAnswer(tt.question, tt.answer)
			if (invalidField(err) == "answer_payload") != tt.invalid || (err != nil) != tt.invalid {
				t.Fatalf("normalizeAnswer = %+v, %v; want invalid %v", got, err, tt.invalid)
			}
			if gotJSON, wantJSON := mustJSON(t, got), mustJSON(t, tt.want); !tt.invalid && gotJSON != wantJSON {
				t.Errorf("answer = %s, want %s", gotJSON, wantJSON)
			}
		})
	}
}
