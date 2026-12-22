package api

// Integration tests of quizzes that show their sub-tests as one list
// (mix_sections): the order of the questions, what participants may know of
// the sub-tests, and scores that do not depend on the mode.

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
)

func (it *integration) patchQuiz(t *testing.T, status int, token string, quizID uuid.UUID, body map[string]any) reply {
	t.Helper()
	return it.expect(t, status, call{method: http.MethodPatch, path: quizPath(quizID), token: token, body: body})
}

// questionOrder lists the questions of an attempt, each of which it must ask
// only once.
func questionOrder(t *testing.T, attempt generated.Attempt) []uuid.UUID {
	t.Helper()
	order := make([]uuid.UUID, len(attempt.Questions))
	for i, question := range attempt.Questions {
		if slices.Contains(order[:i], question.QuestionId) {
			t.Fatalf("question %s is asked twice", question.QuestionId)
		}
		order[i] = question.QuestionId
	}
	return order
}

// switches counts how often neighbouring questions are of different sub-tests,
// by what the test knows of each question.
func switches(order []uuid.UUID, home map[uuid.UUID]string) int {
	count := 0
	for i := 1; i < len(order); i++ {
		if home[order[i]] != home[order[i-1]] {
			count++
		}
	}
	return count
}

// assertNoSections fails when a participant could tell the sub-test of a
// question from the body of an attempt.
func assertNoSections(t *testing.T, when string, body []byte, titles ...string) {
	t.Helper()
	for _, leak := range append([]string{`"section_id"`, `"section_title"`}, titles...) {
		if strings.Contains(string(body), leak) {
			t.Errorf("%s: %s reaches the participant: %s", when, leak, body)
		}
	}
	for _, want := range []string{`"mix_sections":true`, `"sections":[]`, `"section_scores":[]`, `"passed":null`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("%s: want %s: %s", when, want, body)
		}
	}
}

// assertSections fails unless every question names the sub-test the test knows
// it to be of.
func assertSections(t *testing.T, when string, attempt generated.Attempt, home map[uuid.UUID]string) {
	t.Helper()
	titles := map[uuid.UUID]string{}
	for _, section := range attempt.Sections {
		titles[section.Id] = section.Title
	}
	for _, question := range attempt.Questions {
		title := home[question.QuestionId]
		if valueOr(question.SectionTitle, "") != title || question.SectionId.IsNull() != (title == "") ||
			titles[question.SectionId.GetOrEmpty()] != title {
			t.Errorf("%s: question %s is of %v (%v), want %q", when, question.QuestionId, question.SectionId, question.SectionTitle, title)
		}
	}
}

func TestIntegrationQuizMixedSections(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	teacher, student := c.teacher.token, c.student.token
	const first, second = "Bagian Satu", "Bagian Dua"

	home := map[uuid.UUID]string{}
	ask := func(title, prompt string, category *uuid.UUID) uuid.UUID {
		id := it.newQuestion(t, teacher, c.course.Id, mcq(prompt, category)).Id
		home[id] = title
		return id
	}
	category := it.newQuestionCategory(t, teacher, c.course.Id, "Kumpulan", nil).Id
	for i := range 24 {
		ask(first, fmt.Sprintf("Acak %d", i+1), &category)
	}
	exam := it.newQuiz(t, c, generated.CreateQuizRequest{
		Title: "Gabungan", ShuffleQuestions: refOf(true), MixSections: refOf(true), MaxAttempts: refOf(0),
		ShowResultsMode: refOf(generated.ShowResultsImmediately),
	})
	if !exam.MixSections {
		t.Error("mix_sections is not stored with a new quiz")
	}
	one := it.newSection(t, teacher, exam.Id, map[string]any{"title": first, "passing_score": 60}).Id
	two := it.newSection(t, teacher, exam.Id, map[string]any{"title": second, "max_score": 50, "passing_score": 30}).Id
	slots := make([]generated.QuizSlotInput, 0, 42)
	for i := range 20 {
		slots = append(slots, in(one, 5, randomSlot(category, false, 1+i/10)))
	}
	for i := range 20 {
		slots = append(slots, in(two, 1, fixedSlot(ask(second, fmt.Sprintf("Tetap %d", i+1), nil), 3)))
	}
	for i := range 2 {
		slot := fixedSlot(ask("", fmt.Sprintf("Lain %d", i+1), nil), 4)
		slot.Points = refOf(3.0)
		slots = append(slots, slot)
	}
	saved := decode[generated.QuizDetail](t, it.setSlots(t, teacher, exam.Id, http.StatusOK, slots...))
	if saved.MaxScore != 156 || !saved.MixSections {
		t.Fatalf("quiz = %v points, mixed %v; want 156, true", saved.MaxScore, saved.MixSections)
	}

	right := map[string]int{first: 13, second: 11, "": 1}
	var before []uuid.UUID
	for round := range 3 {
		started := it.startAttempt(t, student, exam.Id, http.StatusCreated)
		assertNoSections(t, "start", started.body, first, second)
		attempt := decode[generated.Attempt](t, started)
		order := questionOrder(t, attempt)
		if len(order) != 42 || attempt.MaxScore != 156 {
			t.Fatalf("%d questions for %v points, want 42 for 156", len(order), attempt.MaxScore)
		}
		// One sub-test after the other would switch twice.
		if got := switches(order, home); got <= 2 {
			t.Errorf("round %d: the sub-tests are not mixed, %d switches", round, got)
		}
		if slices.Equal(order, before) {
			t.Errorf("round %d: the order did not change", round)
		}
		before = order
		// The pages keep their order and sizes, so none is empty.
		if pages := pagesOf(attempt.Questions); !slices.Equal(pages, slices.Concat(
			slices.Repeat([]int{1}, 10), slices.Repeat([]int{2}, 10), slices.Repeat([]int{3}, 20), slices.Repeat([]int{4}, 2))) {
			t.Errorf("round %d: pages = %v", round, pages)
		}

		// Reading the running attempt again tells no more, in the same order.
		again, body := it.getAttempt(t, student, attempt.Id)
		assertNoSections(t, "attempt", body, first, second)
		if !slices.Equal(questionOrder(t, again), order) {
			t.Error("the order changed between two reads")
		}
		mine := it.quizDetail(t, student, exam.Id).MyAttempts
		if running := mine[len(mine)-1]; running.Id != attempt.Id || len(running.Sections) != 0 {
			t.Errorf("the quiz lists the running attempt with sub-tests: %+v", running)
		}
		staff, _ := it.getAttempt(t, teacher, attempt.Id)
		if len(staff.Sections) != 2 {
			t.Errorf("staff see the sub-tests %+v", staff.Sections)
		}
		assertSections(t, "staff", staff, home)

		answered := map[string]int{}
		answers := make([]generated.AnswerInput, len(order))
		for i, id := range order {
			option := "b"
			if answered[home[id]] < right[home[id]] {
				option = "a"
			}
			answered[home[id]]++
			answers[i] = answerTo(id, 1, generated.AnswerPayload{OptionId: &option})
		}
		it.save(t, student, attempt.Id, http.StatusOK, answers...)

		done := it.submitAttempt(t, student, attempt.Id)
		if got := scoreLine(done); got != "Bagian Satu 65/100 true · Bagian Dua 27.5/50 false ·  3/6 null · = 95.5/156 false" {
			t.Errorf("result = %s", got)
		}
		if !done.MixSections || len(done.Sections) != 2 || !slices.Equal(questionOrder(t, done), order) {
			t.Errorf("mixed %v with sub-tests %+v once submitted", done.MixSections, done.Sections)
		}
		assertSections(t, "result", done, home)
	}

	eventually(t, "the total in the gradebook", func() bool {
		m := it.matrix(t, teacher, c.course.Id)
		item := sourceItem(m, exam.Id)
		if item == nil || item.MaxScore != 156 {
			return false
		}
		cell := cellOf(m, c.student.ID, item.Id)
		return cell != nil && scoreIs(cell.RawScore, 95.5)
	})

	// The file has the columns it has without mixing.
	rows := csvRows(t, it.expect(t, http.StatusOK, call{method: http.MethodGet, path: quizPath(exam.Id, "attempts", "export"), token: teacher}).body)
	if len(rows) != 4 || !strings.HasPrefix(rows[0][7], first) || !strings.HasPrefix(rows[0][8], second) {
		t.Fatalf("rows = %q", rows)
	}
	for _, row := range rows[1:] {
		if row[7] != "65" || row[8] != "27.5" || !slices.Contains(row, "95.5") || !slices.Contains(row, "Not passed") {
			t.Errorf("row = %q", row)
		}
	}
}

// An attempt keeps the mode it started with, whatever becomes of the quiz.
func TestIntegrationQuizMixSectionsFrozen(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	teacher := c.teacher.token
	other, third := it.enrolStudent(t, c), it.enrolStudent(t, c)
	const first, second = "Bagian Satu", "Bagian Dua"

	exam := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Beku", ShowResultsMode: refOf(generated.ShowResultsNever)})
	if exam.MixSections {
		t.Error("a new quiz mixes its sub-tests")
	}
	home := map[uuid.UUID]string{}
	var listed []uuid.UUID
	var slots []generated.QuizSlotInput
	for _, title := range []string{first, second} {
		section := it.newSection(t, teacher, exam.Id, map[string]any{"title": title}).Id
		for i := range 20 {
			id := it.newQuestion(t, teacher, c.course.Id, mcq(fmt.Sprintf("Soal %d", i+1), nil)).Id
			home[id] = title
			listed = append(listed, id)
			slots = append(slots, in(section, 1, fixedSlot(id, 1)))
		}
	}
	it.setSlots(t, teacher, exam.Id, http.StatusOK, slots...)
	it.patchQuiz(t, http.StatusForbidden, c.student.token, exam.Id, map[string]any{"mix_sections": true})

	// Mixed without a shuffle: the order of the quiz, but no sub-tests.
	mixed := decode[generated.QuizDetail](t, it.patchQuiz(t, http.StatusOK, teacher, exam.Id, map[string]any{"mix_sections": true}))
	if !mixed.MixSections || mixed.ShuffleQuestions {
		t.Errorf("mix_sections = %v, shuffle_questions = %v; want true, false", mixed.MixSections, mixed.ShuffleQuestions)
	}
	started := it.startAttempt(t, c.student.token, exam.Id, http.StatusCreated)
	assertNoSections(t, "start", started.body, first, second)
	flat := decode[generated.Attempt](t, started)
	if !slices.Equal(questionOrder(t, flat), listed) {
		t.Error("an attempt that is not shuffled leaves the order of the quiz")
	}

	// The next participant starts grouped, shuffled within the sub-tests.
	it.patchQuiz(t, http.StatusOK, teacher, exam.Id, map[string]any{"mix_sections": false, "shuffle_questions": true})
	grouped := decode[generated.Attempt](t, it.startAttempt(t, other.token, exam.Id, http.StatusCreated))
	order := questionOrder(t, grouped)
	if grouped.MixSections || len(grouped.Sections) != 2 || switches(order, home) != 1 || home[order[0]] != first || slices.Equal(order, listed) {
		t.Errorf("mixed %v, sub-tests %+v, %d switches; want a shuffle within each sub-test", grouped.MixSections, grouped.Sections, switches(order, home))
	}
	assertSections(t, "grouped", grouped, home)

	// And the one after that mixed again, now shuffled.
	it.patchQuiz(t, http.StatusOK, teacher, exam.Id, map[string]any{"mix_sections": true})
	last := decode[generated.Attempt](t, it.startAttempt(t, third.token, exam.Id, http.StatusCreated))
	if !last.MixSections || switches(questionOrder(t, last), home) <= 1 {
		t.Errorf("mixed %v, %d switches; want a shuffle across the sub-tests", last.MixSections, switches(questionOrder(t, last), home))
	}

	// Each keeps its own, resumed or read, whatever the quiz says now.
	for _, mix := range []bool{true, false} {
		it.patchQuiz(t, http.StatusOK, teacher, exam.Id, map[string]any{"mix_sections": mix})
		resumed := it.startAttempt(t, c.student.token, exam.Id, http.StatusOK)
		assertNoSections(t, "resume", resumed.body, first, second)
		if !slices.Equal(questionOrder(t, decode[generated.Attempt](t, resumed)), listed) {
			t.Error("the order of a running attempt changed")
		}
		kept, _ := it.getAttempt(t, other.token, grouped.Id)
		if kept.MixSections || len(kept.Sections) != 2 || !slices.Equal(questionOrder(t, kept), order) {
			t.Errorf("a grouped attempt became mixed %v with sub-tests %+v", kept.MixSections, kept.Sections)
		}
		assertSections(t, "kept", kept, home)
	}

	// Submitting shows nothing while the quiz hides its results.
	submitted := it.expect(t, http.StatusOK, call{method: http.MethodPost, path: attemptPath(flat.Id, "submit"), token: c.student.token})
	assertNoSections(t, "submit", submitted.body, first, second)
	if mine := it.quizDetail(t, c.student.token, exam.Id).MyAttempts; len(mine) != 1 || len(mine[0].Sections) != 0 {
		t.Errorf("my attempts = %+v", mine)
	}
	if staff, _ := it.getAttempt(t, teacher, flat.Id); !staff.MixSections || len(staff.SectionScores) != 2 || len(staff.Sections) != 2 {
		t.Errorf("staff see %s of %+v", scoreLine(staff), staff.Sections)
	}
	it.patchQuiz(t, http.StatusOK, teacher, exam.Id, map[string]any{"show_results_mode": "immediately"})
	shown, _ := it.getAttempt(t, c.student.token, flat.Id)
	if got := scoreLine(shown); got != "Bagian Satu 0/20 null · Bagian Dua 0/20 null · = 0/40 null" || !shown.MixSections {
		t.Errorf("once shown = %s", got)
	}
	assertSections(t, "once shown", shown, home)
}
