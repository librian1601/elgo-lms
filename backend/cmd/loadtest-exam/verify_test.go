package main

import (
	"testing"

	"github.com/google/uuid"
)

// storedAs is the response the server should have stored for a question.
func storedAs(spec questionSpec, state answerState, waves int) storedResponse {
	want := expectResponse(spec, state, waves)
	return storedResponse{Seq: want.Seq, Answer: want.Answer, Correct: ptr(want.Correct), Points: ptr(want.Points)}
}

// TestCheckResponsesDetectsDamage makes sure a run cannot pass by accident:
// every kind of damage to a stored answer must be counted.
func TestCheckResponsesDetectsDamage(t *testing.T) {
	t.Parallel()
	const waves = 3
	specs := buildQuestions(4)
	for i := range specs {
		specs[i].ID = uuid.New()
	}
	st := &student{Index: 0}
	healthy := func() map[uuid.UUID]storedResponse {
		stored := map[uuid.UUID]storedResponse{}
		for _, spec := range specs {
			stored[spec.ID] = storedAs(spec, finalState(st.Index, spec.Index), waves)
		}
		return stored
	}
	// Student 0 answers question 1 (multi-select) correctly; damage that one.
	target := specs[1].ID

	tests := []struct {
		name   string
		damage func(map[uuid.UUID]storedResponse)
		check  func(integrity) bool
	}{
		{"intact", func(map[uuid.UUID]storedResponse) {}, func(r integrity) bool {
			return r.LostAnswers+r.PhantomAnswers+r.MissingResponses+r.WrongGrades == 0
		}},
		{"missing response", func(m map[uuid.UUID]storedResponse) { delete(m, target) },
			func(r integrity) bool { return r.MissingResponses == 1 }},
		{"stale seq won", func(m map[uuid.UUID]storedResponse) {
			r := m[target]
			r.Seq, r.Answer = waves-1, draftFor(specs[1], stateCorrect)
			m[target] = r
		}, func(r integrity) bool { return r.LostAnswers == 1 }},
		{"newest seq with an old payload", func(m map[uuid.UUID]storedResponse) {
			r := m[target]
			r.Answer = draftFor(specs[1], stateCorrect)
			m[target] = r
		}, func(r integrity) bool { return r.LostAnswers == 1 }},
		{"seq never sent", func(m map[uuid.UUID]storedResponse) {
			r := m[target]
			r.Seq = waves + 1
			m[target] = r
		}, func(r integrity) bool { return r.PhantomAnswers == 1 }},
		{"wrong points", func(m map[uuid.UUID]storedResponse) {
			r := m[target]
			r.Points = ptr(0.0)
			m[target] = r
		}, func(r integrity) bool { return r.WrongGrades == 1 }},
		{"never graded", func(m map[uuid.UUID]storedResponse) {
			r := m[target]
			r.Correct, r.Points = nil, nil
			m[target] = r
		}, func(r integrity) bool { return r.WrongGrades == 1 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stored := healthy()
			tt.damage(stored)
			var report integrity
			checkResponses(&report, st, storedAttempt{ID: uuid.New()}, stored, specs, waves)
			if !tt.check(report) {
				t.Errorf("damage not counted as expected: %+v", report)
			}
		})
	}
}

func TestIntegrityOK(t *testing.T) {
	t.Parallel()
	clean := integrity{Students: 2, Graded: 2, Responses: 20, ExpectedResponses: 20}
	if !clean.ok() {
		t.Fatalf("a clean result must pass: %+v", clean)
	}
	stuck := clean
	stuck.Graded, stuck.NotGraded = 1, 1
	short := clean
	short.Responses = 19
	for _, bad := range []integrity{stuck, short} {
		if bad.ok() {
			t.Errorf("%+v passed", bad)
		}
	}
}
