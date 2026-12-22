package api

// Integration tests of deleting bank questions, one at a time and in bulk, on
// the harness of iam_integration_test.go.

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
)

func (it *integration) deleteQuestion(t *testing.T, status int, token string, id uuid.UUID) reply {
	t.Helper()
	return it.expect(t, status, call{method: http.MethodDelete, path: questionPath(id), token: token})
}

func bulkDeleteCall(token string, courseID uuid.UUID, ids ...uuid.UUID) call {
	return call{
		method: http.MethodPost, path: coursePath(courseID, "questions", "bulk-delete"), token: token,
		body: generated.BulkDeleteQuestionsRequest{QuestionIds: ids},
	}
}

func (it *integration) bulkDelete(t *testing.T, token string, courseID uuid.UUID, ids ...uuid.UUID) generated.BulkDeleteQuestionsResponse {
	t.Helper()
	result := decode[generated.BulkDeleteQuestionsResponse](t, it.expect(t, http.StatusOK, bulkDeleteCall(token, courseID, ids...)))
	if int(result.DeletedCount) != len(result.DeletedIds) || int(result.SkippedCount) != len(result.Skipped) {
		t.Errorf("counts do not match the lists: %+v", result)
	}
	return result
}

// questionsIn writes count questions into a category.
func (it *integration) questionsIn(t *testing.T, c classroom, category uuid.UUID, count int) []uuid.UUID {
	t.Helper()
	ids := make([]uuid.UUID, count)
	for i := range ids {
		request := trueFalse(fmt.Sprintf("Question %d", i+1), true)
		request.CategoryId = &category
		ids[i] = it.newQuestion(t, c.teacher.token, c.course.Id, request).Id
	}
	return ids
}

// bankCounts is the total of the question list and the count of the category.
func (it *integration) bankCounts(t *testing.T, c classroom, category uuid.UUID) (listed, counted int64) {
	t.Helper()
	query := url.Values{"category_id": {category.String()}}
	list := decode[generated.QuestionList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: coursePath(c.course.Id, "questions") + "?" + query.Encode(), token: c.teacher.token,
	}))
	categories := decode[generated.QuestionCategoryList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: questionCategoryPath(c.course.Id), token: c.teacher.token,
	}))
	i := slices.IndexFunc(categories.Items, func(item generated.QuestionCategory) bool { return item.Id == category })
	if i < 0 {
		t.Fatalf("category %s is not listed", category)
	}
	return list.Total, categories.Items[i].QuestionCount
}

func (it *integration) assertBank(t *testing.T, c classroom, category uuid.UUID, want int64) {
	t.Helper()
	if listed, counted := it.bankCounts(t, c, category); listed != want || counted != want {
		t.Errorf("bank lists %d questions and the category counts %d, want %d", listed, counted, want)
	}
}

func skipReasons(result generated.BulkDeleteQuestionsResponse) map[uuid.UUID]string {
	reasons := make(map[uuid.UUID]string, len(result.Skipped))
	for _, question := range result.Skipped {
		reasons[question.QuestionId] = string(question.Reason)
	}
	return reasons
}

// Only live quizzes hold a question back: neither one in the recycle bin nor
// the answers of past attempts do, and the attempts stay as they were.
func TestIntegrationDeleteQuestionOfPastQuizzes(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	category := it.newQuestionCategory(t, c.teacher.token, c.course.Id, "Past", nil)
	ids := it.questionsIn(t, c, category.Id, 3)
	binned, detached, kept := ids[0], ids[1], ids[2]

	answer := func(quizID uuid.UUID, questions ...uuid.UUID) uuid.UUID {
		t.Helper()
		attempt := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, quizID, http.StatusCreated))
		for _, id := range questions {
			it.save(t, c.student.token, attempt.Id, http.StatusOK, answerTo(id, 1, generated.AnswerPayload{Value: refOf(true)}))
		}
		it.submitAttempt(t, c.student.token, attempt.Id)
		return attempt.Id
	}
	// assertIntact reads an attempt back with every question it was given.
	assertIntact := func(attemptID uuid.UUID, questions ...uuid.UUID) {
		t.Helper()
		attempt, _ := it.getAttempt(t, c.teacher.token, attemptID)
		if len(attempt.Questions) != len(questions) {
			t.Fatalf("attempt has %d questions, want %d", len(attempt.Questions), len(questions))
		}
		for i, question := range attempt.Questions {
			if question.QuestionId != questions[i] || question.Prompt == "" {
				t.Errorf("question %d of the attempt = %+v, want %s", i, question, questions[i])
			}
		}
		if valueOr(attempt.Score, 0) == 0 {
			t.Errorf("attempt lost its score: %+v", attempt)
		}
	}

	// A quiz that was answered, then deleted.
	old := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Old"})
	it.setSlots(t, c.teacher.token, old.Id, http.StatusOK, fixedSlot(binned, 1))
	oldAttempt := answer(old.Id, binned)
	wantCode(t, it.deleteQuestion(t, http.StatusConflict, c.teacher.token, binned), quiz.CodeQuestionInUse)
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: activityPath(old.Id), token: c.teacher.token})
	it.deleteQuestion(t, http.StatusNoContent, c.teacher.token, binned)
	it.assertBank(t, c, category.Id, 2)

	// A question that was answered in a live quiz, but is not in it anymore. The
	// API refuses to change an answered quiz, so the slot is removed directly.
	current := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Current"})
	it.setSlots(t, c.teacher.token, current.Id, http.StatusOK, fixedSlot(detached, 1), fixedSlot(kept, 1))
	currentAttempt := answer(current.Id, detached, kept)
	wantCode(t, it.deleteQuestion(t, http.StatusConflict, c.teacher.token, detached), quiz.CodeQuestionInUse)
	if _, err := it.pool.Exec(t.Context(),
		"DELETE FROM quiz_questions WHERE quiz_id = $1 AND question_id = $2", current.Id, detached); err != nil {
		t.Fatal(err)
	}
	it.deleteQuestion(t, http.StatusNoContent, c.teacher.token, detached)
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: questionPath(detached), token: c.teacher.token})
	it.assertBank(t, c, category.Id, 1)
	assertIntact(currentAttempt, detached, kept)

	// A quiz back from the recycle bin still shows what was answered.
	it.restore(t, http.StatusNoContent, c.admin.token, generated.TrashEntityActivity, old.Id)
	assertIntact(oldAttempt, binned)
}

// Random slots hold back only as many questions as they need.
func TestIntegrationDeleteQuestionOfRandomSlots(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	parent := it.newQuestionCategory(t, c.teacher.token, c.course.Id, "Parent", nil)
	child := it.newQuestionCategory(t, c.teacher.token, c.course.Id, "Child", &parent.Id)
	above := it.questionsIn(t, c, parent.Id, 2)
	below := it.questionsIn(t, c, child.Id, 2)

	exam := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Drawn", MaxAttempts: refOf(0)})
	it.setSlots(t, c.teacher.token, exam.Id, http.StatusOK, randomSlot(parent.Id, true, 1), randomSlot(parent.Id, true, 1))

	// Two of four can go, one of them although an attempt was given it.
	attempt := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, exam.Id, http.StatusCreated))
	drawn := attempt.Questions[0].QuestionId
	it.save(t, c.student.token, attempt.Id, http.StatusOK, answerTo(drawn, 1, generated.AnswerPayload{Value: refOf(true)}))
	it.deleteQuestion(t, http.StatusNoContent, c.teacher.token, drawn)
	it.submitAttempt(t, c.student.token, attempt.Id)
	reloaded, _ := it.getAttempt(t, c.teacher.token, attempt.Id)
	if len(reloaded.Questions) != 2 || reloaded.Questions[0].QuestionId != drawn || reloaded.Questions[0].Prompt == "" {
		t.Errorf("attempt after the delete = %+v", reloaded.Questions)
	}
	rest := slices.DeleteFunc(slices.Concat(above, below), func(id uuid.UUID) bool { return id == drawn })
	it.deleteQuestion(t, http.StatusNoContent, c.teacher.token, rest[0])
	for _, id := range rest[1:] {
		wantCode(t, it.deleteQuestion(t, http.StatusConflict, c.teacher.token, id), quiz.CodeRandomPoolShortage)
	}

	// New attempts still find a question for every slot.
	if again := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, exam.Id, http.StatusCreated)); len(again.Questions) != 2 {
		t.Errorf("next attempt = %+v", again.Questions)
	}

	// A deleted quiz needs nothing.
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: activityPath(exam.Id), token: c.teacher.token})
	it.deleteQuestion(t, http.StatusNoContent, c.teacher.token, rest[1])
}

func TestIntegrationBulkDeleteQuestions(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	foreign := newQuizClassroom(t, it)
	deletions := it.events(quiz.EventQuestionsDeleted)
	free := it.newQuestionCategory(t, c.teacher.token, c.course.Id, "Free", nil)
	pool := it.newQuestionCategory(t, c.teacher.token, c.course.Id, "Pool", nil)
	freeIDs := it.questionsIn(t, c, free.Id, 6)
	poolIDs := it.questionsIn(t, c, pool.Id, 8)
	alien := it.newQuestion(t, foreign.teacher.token, foreign.course.Id, trueFalse("Elsewhere?", true)).Id

	// Refused as a whole: nothing goes.
	it.expect(t, http.StatusForbidden, bulkDeleteCall(c.student.token, c.course.Id, freeIDs[0]))
	it.expect(t, http.StatusForbidden, bulkDeleteCall(foreign.teacher.token, c.course.Id, freeIDs[0]))
	it.expect(t, http.StatusUnauthorized, bulkDeleteCall("", c.course.Id, freeIDs[0]))
	it.expect(t, http.StatusNotFound, bulkDeleteCall(c.admin.token, uuid.New(), freeIDs[0]))
	for name, ids := range map[string][]uuid.UUID{
		"none": {}, "too many": slices.Repeat([]uuid.UUID{freeIDs[0]}, 501),
		"of another course": {freeIDs[0], alien}, "unknown": {freeIDs[0], uuid.New()},
	} {
		if got := it.expect(t, http.StatusBadRequest, bulkDeleteCall(c.teacher.token, c.course.Id, ids...)); !containsField(got, "question_ids") {
			t.Errorf("%s = %s", name, got.body)
		}
	}
	it.assertBank(t, c, free.Id, 6)

	// A clean batch; a repeated id counts once.
	clean := it.bulkDelete(t, c.teacher.token, c.course.Id, freeIDs[0], freeIDs[1], freeIDs[0])
	if !slices.Equal(clean.DeletedIds, freeIDs[:2]) || clean.SkippedCount != 0 {
		t.Errorf("clean batch = %+v", clean)
	}
	for {
		event, ok := nextEvent(t, deletions).(quiz.QuestionsDeleted)
		if !ok || event.CourseID != c.course.Id {
			continue
		}
		if !slices.Equal(event.QuestionIDs, freeIDs[:2]) || event.ActorID != c.teacher.ID {
			t.Errorf("event = %+v", event)
		}
		break
	}
	it.assertBank(t, c, free.Id, 4)

	// Partial success: one question is listed, and three slots draw from the
	// other seven of the pool.
	exam := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Active"})
	it.setSlots(t, c.teacher.token, exam.Id, http.StatusOK, fixedSlot(freeIDs[2], 1), fixedSlot(poolIDs[0], 1),
		randomSlot(pool.Id, false, 1), randomSlot(pool.Id, false, 1), randomSlot(pool.Id, false, 1))
	partial := it.bulkDelete(t, c.teacher.token, c.course.Id, slices.Concat(freeIDs[2:4], poolIDs)...)
	if want := slices.Concat(freeIDs[3:4], poolIDs[1:5]); !slices.Equal(partial.DeletedIds, want) {
		t.Errorf("partial batch deleted %v, want %v", partial.DeletedIds, want)
	}
	reasons := skipReasons(partial)
	want := map[uuid.UUID]string{
		freeIDs[2]: quiz.CodeQuestionInUse, poolIDs[0]: quiz.CodeQuestionInUse, poolIDs[5]: quiz.CodeRandomPoolShortage,
		poolIDs[6]: quiz.CodeRandomPoolShortage, poolIDs[7]: quiz.CodeRandomPoolShortage,
	}
	if len(reasons) != len(want) {
		t.Errorf("skipped = %v, want %v", reasons, want)
	}
	for id, reason := range want {
		if reasons[id] != reason {
			t.Errorf("reason of %s = %q, want %q", id, reasons[id], reason)
		}
	}
	it.assertBank(t, c, free.Id, 3)
	it.assertBank(t, c, pool.Id, 4)
	attempt := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, exam.Id, http.StatusCreated))
	if len(attempt.Questions) != 5 {
		t.Errorf("attempt has %d questions, want 5", len(attempt.Questions))
	}

	// 200 even when nothing can go.
	if none := it.bulkDelete(t, c.teacher.token, c.course.Id, poolIDs[5:]...); none.DeletedCount != 0 || none.SkippedCount != 3 {
		t.Errorf("batch of needed questions = %+v", none)
	}
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: questionPath(alien), token: foreign.teacher.token})
}

// Deletes and saved random slots count on the same pool, so at most as many of
// them succeed as the pool can serve.
func TestIntegrationDeleteQuestionsConcurrently(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)

	both := func(first, second call) (a, b reply) {
		t.Helper()
		var wg sync.WaitGroup
		var errA, errB error
		wg.Go(func() { a, errA = it.send(t.Context(), first) })
		wg.Go(func() { b, errB = it.send(t.Context(), second) })
		wg.Wait()
		if errA != nil || errB != nil {
			t.Fatalf("send: %v, %v", errA, errB)
		}
		return a, b
	}

	for round := range 5 {
		category := it.newQuestionCategory(t, c.teacher.token, c.course.Id, fmt.Sprintf("Round %d", round), nil)
		ids := it.questionsIn(t, c, category.Id, 4)
		exam := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Race"})
		slots := call{
			method: http.MethodPut, path: quizPath(exam.Id, "questions"), token: c.teacher.token,
			body: generated.SetQuizQuestionsRequest{Questions: []generated.QuizSlotInput{
				randomSlot(category.Id, false, 1), randomSlot(category.Id, false, 1), randomSlot(category.Id, false, 1),
			}},
		}

		// Three slots and two deletes do not both fit in a pool of four.
		saved, deleted := both(slots, bulkDeleteCall(c.teacher.token, c.course.Id, ids[:2]...))
		if deleted.status != http.StatusOK {
			t.Fatalf("round %d: delete = %d %s", round, deleted.status, deleted.body)
		}
		gone := decode[generated.BulkDeleteQuestionsResponse](t, deleted).DeletedCount
		if fits := saved.status == http.StatusOK && gone == 1; !fits && (saved.status != http.StatusConflict || gone != 2) {
			t.Fatalf("round %d: slots = %d, deleted = %d", round, saved.status, gone)
		}

		// Two deletes at once leave what one slot needs.
		it.setSlots(t, c.teacher.token, exam.Id, http.StatusOK, randomSlot(category.Id, false, 1))
		one, two := both(bulkDeleteCall(c.teacher.token, c.course.Id, ids[2]), bulkDeleteCall(c.teacher.token, c.course.Id, ids[3]))
		if one.status != http.StatusOK || two.status != http.StatusOK {
			t.Fatalf("round %d: deletes = %d %s, %d %s", round, one.status, one.body, two.status, two.body)
		}
		left := 4 - gone - decode[generated.BulkDeleteQuestionsResponse](t, one).DeletedCount -
			decode[generated.BulkDeleteQuestionsResponse](t, two).DeletedCount
		if left < 1 {
			t.Fatalf("round %d: %d questions left for one random slot", round, left)
		}
		it.assertBank(t, c, category.Id, left)
	}
}
