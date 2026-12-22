package api

// Integration tests of the sub-tests of a quiz: authoring, the order and scores
// of an SKD style exam, manual grading, what participants see, and the CSV file.

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
)

func sectionPath(quizID uuid.UUID, rest ...string) string {
	return quizPath(quizID, append([]string{"sections"}, rest...)...)
}

func (it *integration) newSection(t *testing.T, token string, quizID uuid.UUID, body map[string]any) generated.QuizSection {
	t.Helper()
	return decode[generated.QuizSection](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: sectionPath(quizID), token: token, body: body,
	}))
}

func (it *integration) patchSection(t *testing.T, status int, token string, quizID, sectionID uuid.UUID, body map[string]any) reply {
	t.Helper()
	return it.expect(t, status, call{
		method: http.MethodPatch, path: sectionPath(quizID, sectionID.String()), token: token, body: body,
	})
}

func (it *integration) reorderSections(t *testing.T, status int, token string, quizID uuid.UUID, ids ...uuid.UUID) reply {
	t.Helper()
	return it.expect(t, status, call{
		method: http.MethodPut, path: sectionPath(quizID, "reorder"), token: token,
		body: map[string]any{"section_ids": ids},
	})
}

// in puts a slot, worth points, in a sub-test.
func in(section uuid.UUID, points float64, slot generated.QuizSlotInput) generated.QuizSlotInput {
	slot.SectionId, slot.Points = nullable.NewNullableWithValue(section), &points
	return slot
}

// mcq is a question whose right answer is a.
func mcq(prompt string, category *uuid.UUID) generated.CreateQuestionRequest {
	return generated.CreateQuestionRequest{
		Kind: generated.QuestionKindMcq, Prompt: prompt, CategoryId: category,
		Payload: generated.QuestionPayload{Options: choices("a", "b"), CorrectOptionId: refOf("a")},
	}
}

func sectionTitles(sections []generated.QuizSection) []string {
	titles := make([]string, len(sections))
	for i, section := range sections {
		titles[i] = fmt.Sprintf("%d %s", section.Position, section.Title)
	}
	return titles
}

func slotOrder(detail generated.QuizDetail) []uuid.UUID {
	order := []uuid.UUID{}
	for _, slot := range valueOf(detail.Questions) {
		if slot.QuestionId != nil {
			order = append(order, *slot.QuestionId)
		}
	}
	return order
}

func passedOf(value nullable.Nullable[bool]) string {
	if value.IsNull() || !value.IsSpecified() {
		return "null"
	}
	return fmt.Sprint(value.GetOrEmpty())
}

// scoreLine sums up the results of an attempt: every sub-test, then the total.
func scoreLine(attempt generated.Attempt) string {
	parts := make([]string, 0, len(attempt.SectionScores)+1)
	for _, s := range attempt.SectionScores {
		parts = append(parts, fmt.Sprintf("%s %v/%v %s", s.Title, s.Score, s.MaxScore, passedOf(s.Passed)))
	}
	total := "-"
	if attempt.Score != nil {
		total = fmt.Sprint(*attempt.Score)
	}
	return strings.Join(append(parts, fmt.Sprintf("= %s/%v %s", total, attempt.MaxScore, passedOf(attempt.Passed))), " · ")
}

func (it *integration) questionSections(t *testing.T, quizID uuid.UUID) map[string]int {
	t.Helper()
	rows, err := it.pool.Query(t.Context(),
		"SELECT COALESCE(section_id::text, ''), COUNT(*) FROM quiz_questions WHERE quiz_id = $1 GROUP BY 1", quizID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var id string
		var count int
		if err = rows.Scan(&id, &count); err != nil {
			t.Fatal(err)
		}
		counts[id] = count
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	return counts
}

func TestIntegrationQuizSectionAuthoring(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	teacher := c.teacher.token
	q := make([]uuid.UUID, 5)
	for i := range q {
		q[i] = it.newQuestion(t, teacher, c.course.Id, mcq(fmt.Sprintf("Soal %d", i+1), nil)).Id
	}
	created := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "SKD"})
	if created.Sections == nil || len(created.Sections) != 0 {
		t.Fatalf("sections of a new quiz = %v, want []", created.Sections)
	}

	// Only quiz:manage may touch the sub-tests.
	for _, denied := range []call{
		{method: http.MethodPost, path: sectionPath(created.Id), body: map[string]any{"title": "TWK"}},
		{method: http.MethodPatch, path: sectionPath(created.Id, uuid.NewString()), body: map[string]any{"title": "TWK"}},
		{method: http.MethodDelete, path: sectionPath(created.Id, uuid.NewString())},
		{method: http.MethodPut, path: sectionPath(created.Id, "reorder"), body: map[string]any{"section_ids": []string{}}},
	} {
		denied.token = c.student.token
		it.expect(t, http.StatusForbidden, denied)
	}
	for _, invalid := range []map[string]any{
		{"title": "  "}, {"title": "TWK", "max_score": 0}, {"title": "TWK", "max_score": 10, "passing_score": 11},
		{"title": "TWK", "passing_score": -1},
	} {
		it.expect(t, http.StatusBadRequest, call{method: http.MethodPost, path: sectionPath(created.Id), token: teacher, body: invalid})
	}

	twk := it.newSection(t, teacher, created.Id, map[string]any{"title": " TWK ", "passing_score": 65})
	tiu := it.newSection(t, teacher, created.Id, map[string]any{"title": "TIU", "max_score": 175, "shuffle_questions": true})
	tkp := it.newSection(t, teacher, created.Id, map[string]any{"title": "TKP"})
	if twk.Title != "TWK" || twk.Position != 0 || !twk.MaxScore.IsNull() || twk.EffectiveMaxScore != 0 || twk.PassingScore.GetOrEmpty() != 65 {
		t.Errorf("TWK = %+v", twk)
	}
	if tiu.Position != 1 || tiu.EffectiveMaxScore != 175 || !tiu.PassingScore.IsNull() || !tiu.ShuffleQuestions {
		t.Errorf("TIU = %+v", tiu)
	}

	// Slots given out of order are stored sub-test by sub-test, the rest last.
	saved := decode[generated.QuizDetail](t, it.setSlots(t, teacher, created.Id, http.StatusOK,
		generated.QuizSlotInput{QuestionId: &q[4], Points: refOf(7.0)},
		in(tkp.Id, 5, fixedSlot(q[3], 1)), in(twk.Id, 5, fixedSlot(q[0], 1)),
		in(tiu.Id, 1, fixedSlot(q[2], 2)), in(twk.Id, 5, fixedSlot(q[1], 2)),
	))
	if order := slotOrder(saved); !slices.Equal(order, []uuid.UUID{q[0], q[1], q[2], q[3], q[4]}) {
		t.Errorf("order = %v", order)
	}
	for i, slot := range valueOf(saved.Questions) {
		if i > 0 && slot.PageNumber < valueOf(saved.Questions)[i-1].PageNumber {
			t.Errorf("page %d comes after page %d", slot.PageNumber, valueOf(saved.Questions)[i-1].PageNumber)
		}
	}
	if first, last := valueOf(saved.Questions)[0], valueOf(saved.Questions)[4]; first.SectionId.GetOrEmpty() != twk.Id || !last.SectionId.IsNull() {
		t.Errorf("section ids = %v … %v", first.SectionId, last.SectionId)
	}
	// 10 + 175 + 5, and the 7 points outside of any.
	if saved.MaxScore != 197 || saved.Sections[0].QuestionCount != 2 || saved.Sections[0].TotalPoints != 10 || saved.Sections[0].EffectiveMaxScore != 10 {
		t.Errorf("max score = %v, sections = %+v", saved.MaxScore, saved.Sections)
	}

	// A sub-test of another quiz is refused, also by the other operations.
	other := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Lain"})
	foreign := it.newSection(t, teacher, other.Id, map[string]any{"title": "Asing"})
	it.setSlots(t, teacher, created.Id, http.StatusBadRequest, in(foreign.Id, 5, fixedSlot(q[0], 1)))
	it.patchSection(t, http.StatusNotFound, teacher, created.Id, foreign.Id, map[string]any{"title": "X"})
	it.expect(t, http.StatusNotFound, it.deleteCall(sectionPath(created.Id, foreign.Id.String()), teacher))
	for _, ids := range [][]uuid.UUID{
		{twk.Id, tiu.Id}, {twk.Id, tiu.Id, foreign.Id}, {twk.Id, twk.Id, tiu.Id}, {twk.Id, tiu.Id, tkp.Id, tkp.Id},
	} {
		it.reorderSections(t, http.StatusBadRequest, teacher, created.Id, ids...)
	}

	// The maximum of the quiz follows its sub-tests, not the quiz form.
	patched := decode[generated.QuizSection](t, it.patchSection(t, http.StatusOK, teacher, created.Id, tiu.Id,
		map[string]any{"title": "Intelegensia", "max_score": nil, "passing_score": 1}))
	if patched.Title != "Intelegensia" || !patched.MaxScore.IsNull() || patched.EffectiveMaxScore != 1 || patched.QuestionCount != 1 {
		t.Errorf("patched = %+v", patched)
	}
	kept := decode[generated.QuizDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: quizPath(created.Id), token: teacher, body: map[string]any{"max_score": 100},
	}))
	if kept.MaxScore != 23 {
		t.Errorf("max score = %v, want 23", kept.MaxScore)
	}
	// Nor may they add up to more than the gradebook holds.
	it.patchSection(t, http.StatusBadRequest, teacher, created.Id, twk.Id, map[string]any{"max_score": 9999.99})

	// Reordering takes the slots along.
	reordered := decode[generated.QuizSectionList](t, it.reorderSections(t, http.StatusOK, teacher, created.Id, tkp.Id, twk.Id, tiu.Id))
	if titles := sectionTitles(reordered.Items); !slices.Equal(titles, []string{"0 TKP", "1 TWK", "2 Intelegensia"}) {
		t.Errorf("reordered = %v", titles)
	}
	if order := slotOrder(it.quizDetail(t, teacher, created.Id)); !slices.Equal(order, []uuid.UUID{q[3], q[0], q[1], q[2], q[4]}) {
		t.Errorf("order = %v", order)
	}

	// Deleting one frees its slots, which go last, and closes the gap.
	it.expect(t, http.StatusNoContent, it.deleteCall(sectionPath(created.Id, tkp.Id.String()), teacher))
	left := it.quizDetail(t, teacher, created.Id)
	if titles := sectionTitles(left.Sections); !slices.Equal(titles, []string{"0 TWK", "1 Intelegensia"}) {
		t.Errorf("left = %v", titles)
	}
	if order := slotOrder(left); !slices.Equal(order, []uuid.UUID{q[0], q[1], q[2], q[3], q[4]}) || left.MaxScore != 23 {
		t.Errorf("order = %v, max score = %v", order, left.MaxScore)
	}
	if counts := it.questionSections(t, created.Id); counts[""] != 2 || counts[twk.Id.String()] != 2 || counts[tiu.Id.String()] != 1 {
		t.Errorf("slots by sub-test = %v", counts)
	}

	// Participants see the sub-tests, but no questions. Their attempt fixes the
	// structure; titles and scores may still change.
	seen := it.quizDetail(t, c.student.token, created.Id)
	if len(seen.Sections) != 2 || seen.Questions != nil {
		t.Errorf("participant sees %+v", seen)
	}
	it.startAttempt(t, c.student.token, created.Id, http.StatusCreated)
	for _, locked := range []reply{
		it.expect(t, http.StatusConflict, call{method: http.MethodPost, path: sectionPath(created.Id), token: teacher, body: map[string]any{"title": "X"}}),
		it.expect(t, http.StatusConflict, it.deleteCall(sectionPath(created.Id, twk.Id.String()), teacher)),
		it.reorderSections(t, http.StatusConflict, teacher, created.Id, tiu.Id, twk.Id),
	} {
		wantCode(t, locked, quiz.CodeQuizHasAttempts)
	}
	it.patchSection(t, http.StatusOK, teacher, created.Id, twk.Id, map[string]any{"title": "Wawasan"})

	// A purge takes the quiz with its sub-tests.
	it.expect(t, http.StatusNoContent, it.deleteCall("/api/v1/activities/"+other.Id.String(), teacher))
	it.purge(t, http.StatusOK, c.admin.token, generated.TrashEntityActivity, other.Id)
	if it.rowExists(t, "quiz_sections", foreign.Id) {
		t.Error("the sub-test of a purged quiz is still there")
	}
}

// TestIntegrationQuizSectionsSKD runs an SKD exam: TWK 30 × 5 and TIU 35 × 5
// drawn from several categories, TKP 45 weighted questions of 1 to 5 points,
// with the passing scores 65, 80 and 166.
func TestIntegrationQuizSectionsSKD(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	teacher := c.teacher.token
	second := it.enrolStudent(t, c)

	bank := map[uuid.UUID]string{}
	fill := func(name, sub string, count int, weighted bool) uuid.UUID {
		category := it.newQuestionCategory(t, teacher, c.course.Id, name, nil).Id
		for i := range count {
			request := mcq(fmt.Sprintf("%s %d", name, i+1), &category)
			if weighted {
				request = weightedQuestion(fmt.Sprintf("%s %d", name, i+1), 5, false, 1, 2, 3, 4, 5)
				request.CategoryId = &category
			}
			bank[it.newQuestion(t, teacher, c.course.Id, request).Id] = sub
		}
		return category
	}
	nationalism, integrity, pillars := fill("Nasionalisme", "TWK", 11, false), fill("Integritas", "TWK", 11, false), fill("Pilar Negara", "TWK", 11, false)
	verbal, numerical := fill("Verbal", "TIU", 19, false), fill("Numerik", "TIU", 18, false)
	service := fill("Pelayanan Publik", "TKP", 47, true)

	exam := it.newQuiz(t, c, generated.CreateQuizRequest{
		Title: "SKD CPNS", ShuffleQuestions: refOf(true), ShuffleOptions: refOf(true), TimeLimitSeconds: refOf(6000),
		ShowResultsMode: refOf(generated.ShowResultsImmediately),
	})
	twk := it.newSection(t, teacher, exam.Id, map[string]any{"title": "TWK", "passing_score": 65})
	tiu := it.newSection(t, teacher, exam.Id, map[string]any{"title": "TIU", "passing_score": 80})
	tkp := it.newSection(t, teacher, exam.Id, map[string]any{"title": "TKP", "passing_score": 166})
	var slots []generated.QuizSlotInput
	draw := func(section, category uuid.UUID, count int) {
		for range count {
			slots = append(slots, in(section, 5, randomSlot(category, false, 1)))
		}
	}
	draw(twk.Id, nationalism, 10)
	draw(twk.Id, integrity, 10)
	draw(twk.Id, pillars, 10)
	draw(tiu.Id, verbal, 18)
	draw(tiu.Id, numerical, 17)
	draw(tkp.Id, service, 45)
	saved := decode[generated.QuizDetail](t, it.setSlots(t, teacher, exam.Id, http.StatusOK, slots...))
	if saved.MaxScore != 550 || saved.QuestionCount != 110 {
		t.Fatalf("quiz = %v points, %d questions; want 550, 110", saved.MaxScore, saved.QuestionCount)
	}

	want := []string{"TWK", "TIU", "TKP"}
	sizes := []int{30, 35, 45}
	take := func(who member, right [2]int, best int) generated.Attempt {
		t.Helper()
		attempt := decode[generated.Attempt](t, it.startAttempt(t, who.token, exam.Id, http.StatusCreated))
		if attempt.MaxScore != 550 || len(attempt.Sections) != 3 || attempt.Sections[2].MaxScore != 225 || attempt.Sections[0].PassingScore.GetOrEmpty() != 65 {
			t.Fatalf("started with %v points in %+v", attempt.MaxScore, attempt.Sections)
		}
		if len(attempt.SectionScores) != 0 || !attempt.Passed.IsNull() {
			t.Errorf("scores of a running attempt: %+v, %v", attempt.SectionScores, attempt.Passed)
		}
		seen := map[uuid.UUID]bool{}
		answers := make([]generated.AnswerInput, 0, len(attempt.Questions))
		at := 0
		for i, size := range sizes {
			for j := range size {
				question := attempt.Questions[at]
				at++
				if seen[question.QuestionId] {
					t.Fatalf("question %s is asked twice", question.QuestionId)
				}
				seen[question.QuestionId] = true
				if question.SectionTitle == nil || *question.SectionTitle != want[i] || bank[question.QuestionId] != want[i] ||
					question.SectionId.GetOrEmpty() != attempt.Sections[i].Id {
					t.Fatalf("question %d is of %v (%s), want %s", at, question.SectionTitle, bank[question.QuestionId], want[i])
				}
				option := "b"
				switch {
				case i == 2 && j < best:
					option = "o5"
				case i == 2:
					option = "o4"
				case j < right[i]:
					option = "a"
				}
				answers = append(answers, answerTo(question.QuestionId, 1, generated.AnswerPayload{OptionId: &option}))
			}
		}
		it.save(t, who.token, attempt.Id, http.StatusOK, answers[:100]...)
		it.save(t, who.token, attempt.Id, http.StatusOK, answers[100:]...)
		return it.submitAttempt(t, who.token, attempt.Id)
	}

	// 23 and 28 right, and 8 × 5 + 37 × 4: every threshold met.
	passed := take(c.student, [2]int{23, 28}, 8)
	if got := scoreLine(passed); got != "TWK 115/150 true · TIU 140/175 true · TKP 188/225 true · = 443/550 true" {
		t.Errorf("passed attempt = %s", got)
	}
	// A higher total with 12 right in TWK, 60 points, does not pass.
	failed := take(second, [2]int{12, 35}, 45)
	if got := scoreLine(failed); got != "TWK 60/150 false · TIU 175/175 true · TKP 225/225 true · = 460/550 false" {
		t.Errorf("failed attempt = %s", got)
	}

	// The totals reach the gradebook, on the scale of 550.
	eventually(t, "both totals in the gradebook", func() bool {
		m := it.matrix(t, teacher, c.course.Id)
		item := sourceItem(m, exam.Id)
		if item == nil || item.MaxScore != 550 {
			return false
		}
		one, two := cellOf(m, c.student.ID, item.Id), cellOf(m, second.ID, item.Id)
		return one != nil && scoreIs(one.RawScore, 443) && two != nil && scoreIs(two.RawScore, 460)
	})

	// Later edits change neither attempt.
	it.patchSection(t, http.StatusOK, teacher, exam.Id, twk.Id, map[string]any{"title": "Baru", "max_score": 100, "passing_score": 99})
	if after := it.quizDetail(t, teacher, exam.Id); after.MaxScore != 500 {
		t.Errorf("max score = %v, want 500", after.MaxScore)
	}
	frozen, _ := it.getAttempt(t, c.student.token, passed.Id)
	if scoreLine(frozen) != scoreLine(passed) || frozen.Sections[0].Title != "TWK" || frozen.Sections[0].MaxScore != 150 {
		t.Errorf("after the edit = %s, %+v", scoreLine(frozen), frozen.Sections)
	}
	mine := it.quizDetail(t, c.student.token, exam.Id).MyAttempts
	if len(mine) != 1 || len(mine[0].SectionScores) != 3 || passedOf(mine[0].Passed) != "true" {
		t.Errorf("my attempts = %+v", mine)
	}
}

// Random slots of two sub-tests drawing from one category never meet.
func TestIntegrationQuizSectionsDrawUniquely(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	teacher := c.teacher.token
	category := it.newQuestionCategory(t, teacher, c.course.Id, "Bersama", nil).Id
	for i := range 4 {
		it.newQuestion(t, teacher, c.course.Id, mcq(fmt.Sprintf("Soal %d", i+1), &category))
	}
	shared := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Bersama", MaxAttempts: refOf(0)})
	a := it.newSection(t, teacher, shared.Id, map[string]any{"title": "A", "shuffle_questions": true}).Id
	b := it.newSection(t, teacher, shared.Id, map[string]any{"title": "B"}).Id
	random := randomSlot(category, false, 1)
	it.setSlots(t, teacher, shared.Id, http.StatusConflict, in(a, 1, random), in(a, 1, random), in(b, 1, random), in(b, 1, random), random)
	it.setSlots(t, teacher, shared.Id, http.StatusOK, in(a, 1, random), in(a, 1, random), in(b, 1, random), in(b, 1, random))
	for range 5 {
		attempt := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, shared.Id, http.StatusCreated))
		drawn := map[uuid.UUID]bool{}
		for _, question := range attempt.Questions {
			drawn[question.QuestionId] = true
		}
		if len(drawn) != 4 {
			t.Fatalf("drew %d different questions, want 4", len(drawn))
		}
		it.submitAttempt(t, c.student.token, attempt.Id)
	}
}

func TestIntegrationQuizSectionsManualGrading(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	teacher := c.teacher.token
	choice := it.newQuestion(t, teacher, c.course.Id, mcq("Pilihan", nil)).Id
	essay := it.newQuestion(t, teacher, c.course.Id, generated.CreateQuestionRequest{
		Kind: generated.QuestionKindEssay, Prompt: "Uraikan.", DefaultPoints: refOf(8.0),
	}).Id
	exam := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Campuran", ShowResultsMode: refOf(generated.ShowResultsImmediately)})
	objective := it.newSection(t, teacher, exam.Id, map[string]any{"title": "Objektif", "max_score": 50, "passing_score": 50}).Id
	written := it.newSection(t, teacher, exam.Id, map[string]any{"title": "Esai", "max_score": 100, "passing_score": 60}).Id
	it.setSlots(t, teacher, exam.Id, http.StatusOK, in(objective, 2, fixedSlot(choice, 1)), in(written, 8, fixedSlot(essay, 1)))

	attempt := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, exam.Id, http.StatusCreated))
	it.save(t, c.student.token, attempt.Id, http.StatusOK,
		answerTo(choice, 1, generated.AnswerPayload{OptionId: refOf("a")}),
		answerTo(essay, 1, generated.AnswerPayload{Text: refOf("Jawaban")}))
	waiting := it.submitAttempt(t, c.student.token, attempt.Id)
	if waiting.Status != generated.AttemptGrading || len(waiting.SectionScores) != 0 || !waiting.Passed.IsNull() || waiting.Score != nil {
		t.Errorf("before grading = %s, %s", waiting.Status, scoreLine(waiting))
	}

	for _, step := range []struct {
		points float64
		want   string
		total  float64
	}{
		{points: 3, want: "Objektif 50/50 true · Esai 37.5/100 false · = 87.5/150 false", total: 87.5},
		{points: 6.5, want: "Objektif 50/50 true · Esai 81.25/100 true · = 131.25/150 true", total: 131.25},
	} {
		graded := decode[generated.Attempt](t, it.expect(t, http.StatusOK, call{
			method: http.MethodPut, path: attemptPath(attempt.Id, "responses", essay.String(), "grade"), token: teacher,
			body: map[string]any{"points_awarded": step.points},
		}))
		if got := scoreLine(graded); got != step.want {
			t.Errorf("essay graded %v = %s, want %s", step.points, got, step.want)
		}
		if raw := graded.SectionScores[1]; raw.RawPoints != step.points || raw.RawMaxPoints != 8 {
			t.Errorf("raw points = %v of %v", raw.RawPoints, raw.RawMaxPoints)
		}
		eventually(t, "the new total in the gradebook", func() bool {
			m := it.matrix(t, teacher, c.course.Id)
			item := sourceItem(m, exam.Id)
			if item == nil {
				return false
			}
			cell := cellOf(m, c.student.ID, item.Id)
			return cell != nil && scoreIs(cell.RawScore, step.total)
		})
	}
}

// Sub-test scores and the pass status stay with the score: hidden from the
// participant until the quiz shows results, and never hidden from graders.
func TestIntegrationQuizSectionsHiddenResults(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	teacher := c.teacher.token
	question := it.newQuestion(t, teacher, c.course.Id, mcq("Rahasia", nil)).Id
	exam := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Tertutup", ShowResultsMode: refOf(generated.ShowResultsNever)})
	section := it.newSection(t, teacher, exam.Id, map[string]any{"title": "TWK", "passing_score": 5}).Id
	it.setSlots(t, teacher, exam.Id, http.StatusOK, in(section, 5, fixedSlot(question, 1)))

	assertNoScores := func(when string, body []byte) {
		t.Helper()
		assertHidden(t, body)
		for _, leak := range []string{"raw_points", `"passed":true`, `"passed":false`} {
			if strings.Contains(string(body), leak) {
				t.Errorf("%s: %s reaches the participant: %s", when, leak, body)
			}
		}
		if !strings.Contains(string(body), `"section_scores":[]`) || !strings.Contains(string(body), `"passed":null`) {
			t.Errorf("%s: want empty section_scores and a null passed: %s", when, body)
		}
	}
	quizBody := func() []byte {
		return it.expect(t, http.StatusOK, call{method: http.MethodGet, path: quizPath(exam.Id), token: c.student.token}).body
	}

	started := it.startAttempt(t, c.student.token, exam.Id, http.StatusCreated)
	attempt := decode[generated.Attempt](t, started)
	assertNoScores("start", started.body)
	assertNoScores("quiz while running", quizBody())
	it.save(t, c.student.token, attempt.Id, http.StatusOK, answerTo(question, 1, generated.AnswerPayload{OptionId: refOf("a")}))
	submitted := it.expect(t, http.StatusOK, call{method: http.MethodPost, path: attemptPath(attempt.Id, "submit"), token: c.student.token})
	assertNoScores("submit", submitted.body)
	_, body := it.getAttempt(t, c.student.token, attempt.Id)
	assertNoScores("attempt", body)
	assertNoScores("quiz", quizBody())

	staff, _ := it.getAttempt(t, teacher, attempt.Id)
	if got := scoreLine(staff); got != "TWK 5/5 true · = 5/5 true" {
		t.Errorf("staff see %s", got)
	}
	listed := it.quizAttempts(t, teacher, exam.Id, "")
	if len(listed.Items) != 1 || len(listed.Items[0].SectionScores) != 1 || passedOf(listed.Items[0].Passed) != "true" {
		t.Errorf("listed = %+v", listed.Items)
	}

	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: quizPath(exam.Id), token: teacher, body: map[string]any{"show_results_mode": "immediately"},
	})
	shown, _ := it.getAttempt(t, c.student.token, attempt.Id)
	if got := scoreLine(shown); got != "TWK 5/5 true · = 5/5 true" {
		t.Errorf("once shown = %s", got)
	}
}

// A quiz without sub-tests keeps its own maximum score, order and pages.
func TestIntegrationQuizWithoutSections(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	teacher := c.teacher.token
	q := make([]uuid.UUID, 3)
	for i := range q {
		q[i] = it.newQuestion(t, teacher, c.course.Id, mcq(fmt.Sprintf("Soal %d", i+1), nil)).Id
	}
	plain := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Biasa", ShowResultsMode: refOf(generated.ShowResultsImmediately)})
	saved := decode[generated.QuizDetail](t, it.setSlots(t, teacher, plain.Id, http.StatusOK,
		fixedSlot(q[2], 1), fixedSlot(q[0], 2), fixedSlot(q[1], 2)))
	if saved.MaxScore != 100 || len(saved.Sections) != 0 || !valueOf(saved.Questions)[0].SectionId.IsNull() {
		t.Errorf("quiz = %+v", saved)
	}
	attempt := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, plain.Id, http.StatusCreated))
	order := make([]uuid.UUID, len(attempt.Questions))
	for i, question := range attempt.Questions {
		order[i] = question.QuestionId
		if !question.SectionId.IsNull() || question.SectionTitle != nil {
			t.Errorf("question of a sub-test: %+v", question)
		}
	}
	if !slices.Equal(order, []uuid.UUID{q[2], q[0], q[1]}) || !slices.Equal(pagesOf(attempt.Questions), []int{1, 2, 2}) {
		t.Errorf("order = %v on pages %v", order, pagesOf(attempt.Questions))
	}
	it.save(t, c.student.token, attempt.Id, http.StatusOK, answerTo(q[0], 1, generated.AnswerPayload{OptionId: refOf("a")}))
	done := it.submitAttempt(t, c.student.token, attempt.Id)
	if got := scoreLine(done); got != "= 33.33/100 null" || done.Sections == nil || done.SectionScores == nil {
		t.Errorf("result = %s, sections %v, scores %v", got, done.Sections, done.SectionScores)
	}

	// Its maximum score is still set by hand, and its CSV file has no sub-tests.
	it.expect(t, http.StatusOK, call{method: http.MethodPatch, path: quizPath(plain.Id), token: teacher, body: map[string]any{"max_score": 10}})
	if detail := it.quizDetail(t, teacher, plain.Id); detail.MaxScore != 10 {
		t.Errorf("max score = %v, want 10", detail.MaxScore)
	}
	rows := csvRows(t, it.expect(t, http.StatusOK, call{method: http.MethodGet, path: quizPath(plain.Id, "attempts", "export"), token: teacher}).body)
	if len(rows) != 2 || !slices.Equal(rows[0][7:], []string{"Total score", "Max score", "Result"}) || !slices.Equal(rows[1][7:], []string{"33.33", "100", ""}) {
		t.Errorf("rows = %q", rows)
	}
}

func TestIntegrationQuizAttemptsExport(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	teacher := c.teacher.token
	second := it.enrolStudent(t, c)
	if _, err := it.pool.Exec(t.Context(), "UPDATE users SET first_name = '=SUM(A1:A9)' WHERE id = $1", c.student.ID); err != nil {
		t.Fatal(err)
	}
	questions := []uuid.UUID{
		it.newQuestion(t, teacher, c.course.Id, mcq("Satu", nil)).Id, it.newQuestion(t, teacher, c.course.Id, mcq("Dua", nil)).Id,
	}
	exam := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "SKD / Sesi 1"})
	twk := it.newSection(t, teacher, exam.Id, map[string]any{"title": "TWK", "passing_score": 5}).Id
	tiu := it.newSection(t, teacher, exam.Id, map[string]any{"title": "=TIU", "max_score": 20}).Id
	it.setSlots(t, teacher, exam.Id, http.StatusOK, in(twk, 5, fixedSlot(questions[0], 1)), in(tiu, 5, fixedSlot(questions[1], 1)))
	for i, who := range []member{c.student, second} {
		attempt := decode[generated.Attempt](t, it.startAttempt(t, who.token, exam.Id, http.StatusCreated))
		if i == 1 {
			continue // left running
		}
		it.save(t, who.token, attempt.Id, http.StatusOK, answerTo(questions[0], 1, generated.AnswerPayload{OptionId: refOf("a")}))
		it.submitAttempt(t, who.token, attempt.Id)
	}

	export := quizPath(exam.Id, "attempts", "export")
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: export, token: c.student.token})
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: export, token: c.outsider.token})
	it.expect(t, http.StatusBadRequest, call{method: http.MethodGet, path: export + "?group_id=" + uuid.NewString(), token: teacher})
	it.expect(t, http.StatusBadRequest, call{method: http.MethodGet, path: export + "?status=lost", token: teacher})

	result := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: export, token: teacher})
	assertSafeExportHeaders(t, result, "text/csv", "", "")
	rows := csvRows(t, result.body)
	if len(rows) != 3 {
		t.Fatalf("rows = %q", rows)
	}
	if want := []string{"TWK (max 5)", "'=TIU (max 20)", "Total score", "Max score", "TWK result", "Result"}; !slices.Equal(rows[0][7:], want) {
		t.Errorf("header = %q, want %q", rows[0][7:], want)
	}
	if rows[1][0] != c.student.Username || !strings.HasPrefix(rows[1][1], "'=SUM(A1:A9)") || rows[1][4] != "graded" ||
		!slices.Equal(rows[1][7:], []string{"5", "0", "5", "25", "Passed", "Passed"}) {
		t.Errorf("graded row = %q", rows[1])
	}
	if rows[2][0] != second.Username || rows[2][4] != "in_progress" || !slices.Equal(rows[2][7:], []string{"", "", "", "25", "", ""}) {
		t.Errorf("running row = %q", rows[2])
	}

	only := func(query string) []string {
		t.Helper()
		names := []string{}
		for _, row := range csvRows(t, it.expect(t, http.StatusOK, call{method: http.MethodGet, path: export + query, token: teacher}).body)[1:] {
			names = append(names, row[0])
		}
		return names
	}
	if names := only("?status=graded"); !slices.Equal(names, []string{c.student.Username}) {
		t.Errorf("graded = %v", names)
	}
	it.setGroupMode(t, teacher, c.course.Id, generated.CourseGroupModeSeparate)
	group := it.newGroup(t, teacher, c.course.Id, "Kelas B", second.ID)
	if names := only("?group_id=" + group.Id.String()); !slices.Equal(names, []string{second.Username}) {
		t.Errorf("group = %v", names)
	}
	if names := only("?status=graded&group_id=" + group.Id.String()); len(names) != 0 {
		t.Errorf("graded of the group = %v", names)
	}
}
