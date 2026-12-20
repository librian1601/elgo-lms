package api

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
)

func fixedSlot(id uuid.UUID, page int) generated.QuizSlotInput {
	return generated.QuizSlotInput{QuestionId: &id, PageNumber: &page}
}

func randomSlot(category uuid.UUID, subtree bool, page int) generated.QuizSlotInput {
	kind := generated.QuizSlotRandom
	return generated.QuizSlotInput{
		SlotType: &kind, RandomCategoryId: &category, RandomIncludeSubcategories: &subtree, PageNumber: &page,
	}
}

func (it *integration) setSlots(t *testing.T, token string, quizID uuid.UUID, status int, slots ...generated.QuizSlotInput) reply {
	t.Helper()
	return it.expect(t, status, call{
		method: http.MethodPut, path: quizPath(quizID, "questions"), token: token,
		body: generated.SetQuizQuestionsRequest{Questions: slots},
	})
}

func (it *integration) submitAttempt(t *testing.T, token string, attemptID uuid.UUID) generated.Attempt {
	t.Helper()
	return decode[generated.Attempt](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: attemptPath(attemptID, "submit"), token: token,
	}))
}

func (it *integration) quizAttempts(t *testing.T, token string, quizID uuid.UUID, query string) generated.AttemptList {
	t.Helper()
	return decode[generated.AttemptList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: quizPath(quizID, "attempts") + query, token: token,
	}))
}

func (it *integration) quizStats(t *testing.T, token string, quizID uuid.UUID, query string) generated.QuizAttemptStats {
	t.Helper()
	return decode[generated.QuizAttemptStats](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: quizPath(quizID, "attempt-stats") + query, token: token,
	}))
}

func (it *integration) quizDetail(t *testing.T, token string, quizID uuid.UUID) generated.QuizDetail {
	t.Helper()
	return decode[generated.QuizDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: quizPath(quizID), token: token,
	}))
}

func (it *integration) newQuestionCategory(t *testing.T, token string, courseID uuid.UUID, name string, parent *uuid.UUID) generated.QuestionCategory {
	t.Helper()
	body := map[string]any{"name": name}
	if parent != nil {
		body["parent_id"] = *parent
	}
	return decode[generated.QuestionCategory](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: questionCategoryPath(courseID), token: token, body: body,
	}))
}

func pagesOf(questions []generated.AttemptQuestion) []int {
	pages := make([]int, len(questions))
	for i, question := range questions {
		pages[i] = valueOr(question.PageNumber, 0)
	}
	return pages
}

func valueOr[T any](v *T, fallback T) T {
	if v == nil {
		return fallback
	}
	return *v
}

func TestIntegrationQuizPreview(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	graded := it.events(quiz.EventQuizGraded)

	truth := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("Is water wet?", true))
	other := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("Is fire cold?", false))
	opens := time.Now().Add(time.Hour)
	created := it.newQuiz(t, c, generated.CreateQuizRequest{
		Title: "Not yet open", OpenAt: &opens, TimeLimitSeconds: refOf(600),
		ShowResultsMode: refOf(generated.ShowResultsImmediately),
	})
	preview := quizPath(created.Id, "preview")

	// A quiz without questions has nothing to preview.
	wantCode(t, it.expect(t, http.StatusConflict, call{method: http.MethodPost, path: preview, token: c.teacher.token}),
		quiz.CodeQuizEmpty)
	it.setSlots(t, c.teacher.token, created.Id, http.StatusOK, fixedSlot(truth.Id, 1), fixedSlot(other.Id, 2))

	// Only managers preview; a student cannot start the quiz before it opens.
	it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: preview, token: c.student.token})
	it.expect(t, http.StatusForbidden, call{method: http.MethodDelete, path: preview, token: c.student.token})
	it.startAttempt(t, c.student.token, created.Id, http.StatusConflict)

	// Before open_at the teacher previews, and resumes the same preview.
	started := decode[generated.Attempt](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: preview, token: c.teacher.token,
	}))
	if !valueOr(started.IsPreview, false) || started.Status != generated.AttemptInProgress || len(started.Questions) != 2 ||
		started.DeadlineAt == nil {
		t.Fatalf("preview = %+v", started)
	}
	if pages := pagesOf(started.Questions); pages[0] != 1 || pages[1] != 2 {
		t.Errorf("preview pages = %v, want [1 2]", pages)
	}
	resumed := decode[generated.Attempt](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: preview, token: c.teacher.token,
	}))
	if resumed.Id != started.Id {
		t.Errorf("resumed preview %s, want %s", resumed.Id, started.Id)
	}
	if detail := it.quizDetail(t, c.teacher.token, created.Id); detail.PreviewAttempt == nil ||
		detail.PreviewAttempt.Id != started.Id || valueOr(detail.QuestionsLocked, true) {
		t.Errorf("teacher's quiz = %+v", detail)
	}

	// The preview is graded for the teacher, and nowhere else: no event for the
	// gradebook or completion, no row in results, stats or proctoring.
	it.save(t, c.teacher.token, started.Id, http.StatusOK, answerTo(truth.Id, 1, generated.AnswerPayload{Value: refOf(true)}))
	submitted := it.submitAttempt(t, c.teacher.token, started.Id)
	if submitted.Status != generated.AttemptGraded || submitted.Score == nil || *submitted.Score != 50 {
		t.Errorf("submitted preview = %+v", submitted)
	}
	assertNoEvent(t, graded)
	if list := it.quizAttempts(t, c.teacher.token, created.Id, ""); list.Total != 0 || len(list.Items) != 0 {
		t.Errorf("attempts = %+v, want none", list)
	}
	if stats := it.quizStats(t, c.teacher.token, created.Id, ""); stats.FinishedAttempts != 0 || stats.FinishedParticipants != 0 {
		t.Errorf("stats = %+v, want none", stats)
	}
	snapshot := decode[generated.QuizProctorSnapshot](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: quizPath(created.Id, "proctor"), token: c.teacher.token,
	}))
	if len(snapshot.Attempts) != 0 {
		t.Errorf("proctor attempts = %+v, want none", snapshot.Attempts)
	}
	var entries int
	if err := it.pool.QueryRow(t.Context(), `
		SELECT count(*) FROM grade_entries AS e JOIN grade_items AS i ON i.id = e.grade_item_id
		WHERE i.source_id = $1`, created.Id).Scan(&entries); err != nil || entries != 0 {
		t.Errorf("grade entries = %d, %v", entries, err)
	}

	// A finished preview is restarted fresh, as a new attempt.
	restarted := decode[generated.Attempt](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: preview, token: c.teacher.token,
	}))
	if restarted.Id == started.Id || restarted.Status != generated.AttemptInProgress {
		t.Errorf("restarted preview = %+v", restarted)
	}

	// Previews never lock the questions: saving them discards the preview.
	it.setSlots(t, c.teacher.token, created.Id, http.StatusOK, fixedSlot(truth.Id, 1))
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: attemptPath(restarted.Id), token: c.teacher.token})

	// Discarding is idempotent.
	it.expect(t, http.StatusCreated, call{method: http.MethodPost, path: preview, token: c.teacher.token})
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: preview, token: c.teacher.token})
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: preview, token: c.teacher.token})
	if detail := it.quizDetail(t, c.teacher.token, created.Id); detail.PreviewAttempt != nil {
		t.Errorf("preview after discard = %+v", detail.PreviewAttempt)
	}
}

func TestIntegrationQuizRepaginate(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)

	slots := make([]generated.QuizSlotInput, 5)
	for i := range slots {
		question := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("Statement", true))
		slots[i] = generated.QuizSlotInput{QuestionId: &question.Id}
	}
	created := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Paged", MaxAttempts: refOf(quiz.UnlimitedAttempts)})
	if created.MaxAttempts != 0 {
		t.Fatalf("max_attempts = %d, want 0 for unlimited", created.MaxAttempts)
	}
	set := decode[generated.QuizDetail](t, it.setSlots(t, c.teacher.token, created.Id, http.StatusOK, slots...))
	for _, slot := range valueOf(set.Questions) {
		if slot.PageNumber != 1 || slot.SlotType != generated.QuizSlotFixed {
			t.Fatalf("slot = %+v, want fixed on page 1", slot)
		}
	}

	repaginate := func(perPage, status int) reply {
		t.Helper()
		return it.expect(t, status, call{
			method: http.MethodPost, path: quizPath(created.Id, "repaginate"), token: c.teacher.token,
			body: generated.RepaginateQuizRequest{QuestionsPerPage: perPage},
		})
	}
	pages := func(detail generated.QuizDetail) []int {
		listed := valueOf(detail.Questions)
		got := make([]int, len(listed))
		for i, slot := range listed {
			got[i] = slot.PageNumber
		}
		return got
	}
	if got := pages(decode[generated.QuizDetail](t, repaginate(2, http.StatusOK))); !slices.Equal(got, []int{1, 1, 2, 2, 3}) {
		t.Errorf("2 per page = %v", got)
	}
	if got := pages(decode[generated.QuizDetail](t, repaginate(0, http.StatusOK))); !slices.Equal(got, []int{1, 1, 1, 1, 1}) {
		t.Errorf("all on one page = %v", got)
	}
	repaginate(quiz.MaxQuestionsPerPage+1, http.StatusBadRequest)
	repaginate(-1, http.StatusBadRequest)
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: quizPath(created.Id, "repaginate"), token: c.student.token,
		body: generated.RepaginateQuizRequest{QuestionsPerPage: 1},
	})
	repaginate(1, http.StatusOK)

	// The student's attempt keeps the pages, and then fixes them. With no
	// limit, the attempts go on past the old maximum of the form.
	for number := 1; number <= 3; number++ {
		attempt := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, created.Id, http.StatusCreated))
		if attempt.AttemptNumber != number || !slices.Equal(pagesOf(attempt.Questions), []int{1, 2, 3, 4, 5}) {
			t.Fatalf("attempt %d = %+v (pages %v)", number, attempt, pagesOf(attempt.Questions))
		}
		it.submitAttempt(t, c.student.token, attempt.Id)
	}
	wantCode(t, repaginate(2, http.StatusConflict), quiz.CodeQuizHasAttempts)
	if detail := it.quizDetail(t, c.teacher.token, created.Id); !valueOr(detail.QuestionsLocked, false) {
		t.Error("questions are not locked after a student's attempt")
	}
	if student := it.quizDetail(t, c.student.token, created.Id); student.QuestionsLocked != nil || student.PreviewAttempt != nil {
		t.Errorf("student's quiz carries author fields: %+v", student)
	}
}

func TestIntegrationQuizRandomSlots(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	foreign := newQuizClassroom(t, it)

	// Algebra holds q1..q3, and its child Matrices holds q4.
	algebra := it.newQuestionCategory(t, c.teacher.token, c.course.Id, "Algebra", nil)
	matrices := it.newQuestionCategory(t, c.teacher.token, c.course.Id, "Matrices", &algebra.Id)
	alien := it.newQuestionCategory(t, foreign.teacher.token, foreign.course.Id, "Elsewhere", nil)
	inCategory := func(prompt string, category uuid.UUID) generated.Question {
		request := trueFalse(prompt, true)
		request.CategoryId = &category
		return it.newQuestion(t, c.teacher.token, c.course.Id, request)
	}
	q1 := inCategory("One", algebra.Id)
	q2 := inCategory("Two", algebra.Id)
	q3 := inCategory("Three", algebra.Id)
	q4 := inCategory("Four", matrices.Id)

	created := it.newQuiz(t, c, generated.CreateQuizRequest{
		Title: "Random", MaxAttempts: refOf(0), ShuffleQuestions: refOf(true),
	})

	// A category of another course, or a pool too small once the fixed question
	// is set aside, is refused.
	if got := it.setSlots(t, c.teacher.token, created.Id, http.StatusBadRequest, randomSlot(alien.Id, false, 1)); !containsField(got, "random_category_id") {
		t.Errorf("foreign category = %s", got.body)
	}
	wantCode(t, it.setSlots(t, c.teacher.token, created.Id, http.StatusConflict,
		fixedSlot(q1.Id, 1), randomSlot(algebra.Id, false, 2), randomSlot(algebra.Id, false, 2),
		randomSlot(algebra.Id, false, 2)), quiz.CodeRandomShortage)
	// Nested pools share questions: Matrices' slot leaves Algebra's subtree two.
	wantCode(t, it.setSlots(t, c.teacher.token, created.Id, http.StatusConflict,
		fixedSlot(q1.Id, 1), randomSlot(matrices.Id, false, 1), randomSlot(algebra.Id, true, 2),
		randomSlot(algebra.Id, true, 2), randomSlot(algebra.Id, true, 2)), quiz.CodeRandomShortage)

	set := decode[generated.QuizDetail](t, it.setSlots(t, c.teacher.token, created.Id, http.StatusOK,
		fixedSlot(q1.Id, 1), randomSlot(matrices.Id, false, 1), randomSlot(algebra.Id, true, 2),
		randomSlot(algebra.Id, true, 2)))
	listed := valueOf(set.Questions)
	if len(listed) != 4 || set.QuestionCount != 4 || set.TotalPoints != 4 {
		t.Fatalf("quiz = %+v", set)
	}
	if random := listed[2]; random.SlotType != generated.QuizSlotRandom || random.QuestionId != nil ||
		random.RandomCategory == nil || random.RandomCategory.Name != "Algebra" || !random.RandomIncludeSubcategories ||
		valueOr(random.AvailableCount, 0) != 3 || random.PageNumber != 2 || random.Points != 1 {
		t.Errorf("random slot = %+v", random)
	}
	if leaf := listed[1]; valueOr(leaf.AvailableCount, 0) != 1 || leaf.RandomCategory == nil ||
		leaf.RandomCategory.ParentId == nil || *leaf.RandomCategory.ParentId != algebra.Id {
		t.Errorf("leaf slot = %+v", leaf)
	}

	// A category behind a live quiz cannot be deleted.
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodDelete, path: questionCategoryPath(c.course.Id, matrices.Id.String()), token: c.teacher.token,
	}), quiz.CodeQuestionCategoryInUse)

	// Every attempt draws distinct questions, never the fixed one again, and
	// keeps Matrices' slot on q4.
	drawn := map[uuid.UUID]bool{}
	for range 6 {
		attempt := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, created.Id, http.StatusCreated))
		seen := map[uuid.UUID]bool{}
		for _, question := range attempt.Questions {
			if seen[question.QuestionId] {
				t.Fatalf("attempt %d draws %s twice", attempt.AttemptNumber, question.QuestionId)
			}
			seen[question.QuestionId] = true
			drawn[question.QuestionId] = true
		}
		if len(seen) != 4 || !seen[q1.Id] || !seen[q4.Id] || !slices.Equal(pagesOf(attempt.Questions), []int{1, 1, 2, 2}) {
			t.Fatalf("attempt %d = %v (pages %v)", attempt.AttemptNumber, seen, pagesOf(attempt.Questions))
		}
		// Reloading shows the frozen draw.
		reloaded, _ := it.getAttempt(t, c.student.token, attempt.Id)
		for i, question := range reloaded.Questions {
			if question.QuestionId != attempt.Questions[i].QuestionId {
				t.Fatalf("reloaded attempt differs at %d", i)
			}
		}
		it.submitAttempt(t, c.student.token, attempt.Id)
	}
	if !drawn[q2.Id] || !drawn[q3.Id] || len(drawn) != 4 {
		t.Errorf("drawn over all attempts = %v", drawn)
	}
}

func containsField(result reply, field string) bool {
	return strings.Contains(string(result.body), `"`+field+`"`)
}

func TestIntegrationQuizResultsFilterAndStats(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	foreign := newQuizClassroom(t, it)
	classmate := it.enrolStudent(t, c)
	group := it.newGroup(t, c.teacher.token, c.course.Id, "Kelompok A", c.student.ID)
	foreignGroup := it.newGroup(t, foreign.teacher.token, foreign.course.Id, "Asing")

	truth := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("True?", true))
	lie := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("False?", false))
	created := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Stats", MaxScore: refOf(10.0)})
	it.setSlots(t, c.teacher.token, created.Id, http.StatusOK, fixedSlot(truth.Id, 1), fixedSlot(lie.Id, 1))

	take := func(token string, answers ...generated.AnswerInput) {
		t.Helper()
		attempt := decode[generated.Attempt](t, it.startAttempt(t, token, created.Id, http.StatusCreated))
		it.save(t, token, attempt.Id, http.StatusOK, answers...)
		it.submitAttempt(t, token, attempt.Id)
	}
	take(c.student.token,
		answerTo(truth.Id, 1, generated.AnswerPayload{Value: refOf(true)}),
		answerTo(lie.Id, 1, generated.AnswerPayload{Value: refOf(false)}))
	take(classmate.token, answerTo(truth.Id, 1, generated.AnswerPayload{Value: refOf(true)}))
	// A preview stays out of both.
	it.expect(t, http.StatusCreated, call{method: http.MethodPost, path: quizPath(created.Id, "preview"), token: c.teacher.token})

	all := it.quizStats(t, c.teacher.token, created.Id, "")
	if all.FinishedParticipants != 2 || all.FinishedAttempts != 2 || all.InProgressAttempts != 0 || all.MaxScore != 10 ||
		all.AverageScore != 7.5 || all.HighestScore != 10 || all.LowestScore != 5 {
		t.Errorf("stats = %+v", all)
	}
	byGroup := "?group_id=" + group.Id.String()
	if stats := it.quizStats(t, c.teacher.token, created.Id, byGroup); stats.FinishedParticipants != 1 || stats.AverageScore != 10 {
		t.Errorf("group stats = %+v", stats)
	}
	if list := it.quizAttempts(t, c.teacher.token, created.Id, byGroup); list.Total != 1 || len(list.Items) != 1 ||
		list.Items[0].User == nil || list.Items[0].User.Id != c.student.ID {
		t.Errorf("group attempts = %+v", list)
	}
	if list := it.quizAttempts(t, c.teacher.token, created.Id, ""); list.Total != 2 {
		t.Errorf("attempts = %+v", list)
	}

	foreignFilter := "?group_id=" + foreignGroup.Id.String()
	it.expect(t, http.StatusBadRequest, call{method: http.MethodGet, path: quizPath(created.Id, "attempts") + foreignFilter, token: c.teacher.token})
	it.expect(t, http.StatusBadRequest, call{method: http.MethodGet, path: quizPath(created.Id, "attempt-stats") + foreignFilter, token: c.teacher.token})
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: quizPath(created.Id, "attempt-stats"), token: c.student.token})
}
