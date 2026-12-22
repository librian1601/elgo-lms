package api

// Integration tests of what takes questions out of a category that the random
// slots of a live quiz draw from, but for deletes, which are tested in
// question_delete_integration_test.go.

import (
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
)

func moveCall(token string, courseID, target uuid.UUID, ids ...uuid.UUID) call {
	return call{
		method: http.MethodPost, path: coursePath(courseID, "questions", "move"), token: token,
		body: generated.MoveQuestionsRequest{QuestionIds: ids, TargetCategoryId: target},
	}
}

func patchQuestionCall(token string, id uuid.UUID, body map[string]any) call {
	return call{method: http.MethodPatch, path: questionPath(id), token: token, body: body}
}

func patchCategoryCall(token string, courseID, id uuid.UUID, body map[string]any) call {
	return call{method: http.MethodPatch, path: questionCategoryPath(courseID, id.String()), token: token, body: body}
}

func deleteCategoryCall(token string, courseID, id, moveTo uuid.UUID) call {
	return call{
		method: http.MethodDelete, token: token,
		path: questionCategoryPath(courseID, id.String()) + "?move_to_category_id=" + moveTo.String(),
	}
}

func (it *integration) moveQuestions(t *testing.T, c classroom, target uuid.UUID, ids ...uuid.UUID) {
	t.Helper()
	moved := decode[generated.MoveQuestionsResponse](t, it.expect(t, http.StatusOK, moveCall(c.teacher.token, c.course.Id, target, ids...)))
	if moved.MovedCount != int64(len(ids)) || moved.TargetCategoryId != target {
		t.Errorf("moved = %+v, want %d to %s", moved, len(ids), target)
	}
}

// poolShortage expects the request to be refused for the sake of random slots.
func (it *integration) poolShortage(t *testing.T, request call) {
	t.Helper()
	wantCode(t, it.expect(t, http.StatusConflict, request), quiz.CodeRandomPoolShortage)
}

// drawnQuiz is a new quiz of random slots, all drawing from one category.
func (it *integration) drawnQuiz(t *testing.T, c classroom, category uuid.UUID, subtree bool, slots int) uuid.UUID {
	t.Helper()
	exam := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Drawn"})
	it.setSlots(t, c.teacher.token, exam.Id, http.StatusOK, slices.Repeat([]generated.QuizSlotInput{randomSlot(category, subtree, 1)}, slots)...)
	return exam.Id
}

func (it *integration) binQuiz(t *testing.T, c classroom, quizID uuid.UUID) {
	t.Helper()
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: activityPath(quizID), token: c.teacher.token})
}

func (it *integration) categoryOf(t *testing.T, c classroom, questionID uuid.UUID) uuid.UUID {
	t.Helper()
	question := decode[generated.Question](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: questionPath(questionID), token: c.teacher.token,
	}))
	return valueOr(question.CategoryId, uuid.Nil)
}

func TestIntegrationMoveQuestionsOfRandomSlots(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	pool := it.newQuestionCategory(t, c.teacher.token, c.course.Id, "Pool", nil)
	other := it.newQuestionCategory(t, c.teacher.token, c.course.Id, "Other", nil)
	ids := it.questionsIn(t, c, pool.Id, 6)

	// Two slots draw from the five questions that the quiz does not list.
	exam := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Active"})
	it.setSlots(t, c.teacher.token, exam.Id, http.StatusOK, fixedSlot(ids[0], 1), randomSlot(pool.Id, false, 1), randomSlot(pool.Id, false, 1))

	it.moveQuestions(t, c, other.Id, ids[1])
	it.assertBank(t, c, pool.Id, 5)

	// Four are left to draw. Three of them are one too many, and none moves.
	it.poolShortage(t, moveCall(c.teacher.token, c.course.Id, other.Id, ids[2:5]...))
	it.assertBank(t, c, pool.Id, 5)
	it.assertBank(t, c, other.Id, 1)

	// Staying is no move, and the listed question is not drawn.
	it.moveQuestions(t, c, pool.Id, ids[2:]...)
	it.moveQuestions(t, c, other.Id, ids[0])
	it.moveQuestions(t, c, other.Id, ids[2], ids[3])
	it.poolShortage(t, moveCall(c.teacher.token, c.course.Id, other.Id, ids[4]))
	it.assertBank(t, c, pool.Id, 2)
	if attempt := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, exam.Id, http.StatusCreated)); len(attempt.Questions) != 3 {
		t.Errorf("attempt has %d questions, want 3", len(attempt.Questions))
	}

	// A question that comes back frees another one.
	it.moveQuestions(t, c, pool.Id, ids[3])
	it.moveQuestions(t, c, other.Id, ids[4])

	// A deleted quiz holds nothing back.
	it.poolShortage(t, moveCall(c.teacher.token, c.course.Id, other.Id, ids[3], ids[5]))
	it.binQuiz(t, c, exam.Id)
	it.moveQuestions(t, c, other.Id, ids[3], ids[5])
	it.assertBank(t, c, pool.Id, 0)
}

func TestIntegrationMoveQuestionsWithinTree(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	parent := it.newQuestionCategory(t, c.teacher.token, c.course.Id, "P", nil)
	a := it.newQuestionCategory(t, c.teacher.token, c.course.Id, "A", &parent.Id)
	b := it.newQuestionCategory(t, c.teacher.token, c.course.Id, "B", &parent.Id)
	outside := it.newQuestionCategory(t, c.teacher.token, c.course.Id, "X", nil)
	ids := it.questionsIn(t, c, a.Id, 4)
	it.drawnQuiz(t, c, parent.Id, true, 3)

	// The parent's pool keeps its size, whichever subcategory holds them.
	it.moveQuestions(t, c, b.Id, ids...)
	it.assertBank(t, c, a.Id, 0)
	it.assertBank(t, c, b.Id, 4)

	it.poolShortage(t, moveCall(c.teacher.token, c.course.Id, outside.Id, ids[:2]...))
	it.assertBank(t, c, b.Id, 4)
	it.moveQuestions(t, c, outside.Id, ids[0])
	it.poolShortage(t, moveCall(c.teacher.token, c.course.Id, outside.Id, ids[1]))

	// Slots that name the subcategory need its own questions as well.
	onlyB := it.drawnQuiz(t, c, b.Id, false, 2)
	it.moveQuestions(t, c, a.Id, ids[1])
	it.poolShortage(t, moveCall(c.teacher.token, c.course.Id, a.Id, ids[2]))
	it.binQuiz(t, c, onlyB)
	it.moveQuestions(t, c, a.Id, ids[2], ids[3])
	it.assertBank(t, c, a.Id, 3)
}

func TestIntegrationUpdateQuestionCategoryOfRandomSlots(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	pool := it.newQuestionCategory(t, c.teacher.token, c.course.Id, "Pool", nil)
	other := it.newQuestionCategory(t, c.teacher.token, c.course.Id, "Other", nil)
	ids := it.questionsIn(t, c, pool.Id, 3)
	exam := it.drawnQuiz(t, c, pool.Id, false, 2)

	it.expect(t, http.StatusOK, patchQuestionCall(c.teacher.token, ids[0], map[string]any{"category_id": other.Id}))
	it.poolShortage(t, patchQuestionCall(c.teacher.token, ids[1], map[string]any{"category_id": other.Id, "prompt": "Reworded?"}))
	kept := decode[generated.Question](t, it.expect(t, http.StatusOK, call{method: http.MethodGet, path: questionPath(ids[1]), token: c.teacher.token}))
	if valueOr(kept.CategoryId, uuid.Nil) != pool.Id || kept.Prompt != "Question 2" {
		t.Errorf("refused update changed the question: %+v", kept)
	}

	// Everything else can change, also when the form sends the category along.
	for i, body := range []map[string]any{
		{"prompt": "Reworded 0?"},
		{"prompt": "Reworded 1?", "category_id": pool.Id, "payload": generated.QuestionPayload{CorrectAnswer: refOf(false)}},
	} {
		updated := decode[generated.Question](t, it.expect(t, http.StatusOK, patchQuestionCall(c.teacher.token, ids[1], body)))
		if updated.Prompt != fmt.Sprintf("Reworded %d?", i) || valueOr(updated.CategoryId, uuid.Nil) != pool.Id {
			t.Errorf("updated = %+v", updated)
		}
	}
	// A bad request is reported as such first.
	it.expect(t, http.StatusBadRequest, patchQuestionCall(c.teacher.token, ids[1], map[string]any{"category_id": uuid.New()}))
	it.expect(t, http.StatusBadRequest, patchQuestionCall(c.teacher.token, ids[1], map[string]any{"category_id": other.Id, "prompt": ""}))

	it.binQuiz(t, c, exam)
	it.expect(t, http.StatusOK, patchQuestionCall(c.teacher.token, ids[1], map[string]any{"category_id": other.Id}))
	it.assertBank(t, c, pool.Id, 1)
}

func TestIntegrationQuestionCategoryTreeOfRandomSlots(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	category := func(name string, parent *uuid.UUID) uuid.UUID {
		t.Helper()
		return it.newQuestionCategory(t, c.teacher.token, c.course.Id, name, parent).Id
	}
	patch := func(id uuid.UUID, body map[string]any) call {
		return patchCategoryCall(c.teacher.token, c.course.Id, id, body)
	}
	remove := func(id, moveTo uuid.UUID) call {
		return deleteCategoryCall(c.teacher.token, c.course.Id, id, moveTo)
	}
	parent, outside := category("P", nil), category("X", nil)
	a, b := category("A", &parent), category("B", &parent)
	deep := category("Deep", &a)
	inA, inB, inDeep := it.questionsIn(t, c, a, 1), it.questionsIn(t, c, b, 2), it.questionsIn(t, c, deep, 2)

	// Four of the five questions below the parent are needed.
	exam := it.drawnQuiz(t, c, parent, true, 4)

	// A leaves with the two questions of Deep, so neither A nor Deep can go.
	for _, to := range []any{nil, outside} {
		it.poolShortage(t, patch(a, map[string]any{"parent_id": to, "name": "Renamed"}))
		it.poolShortage(t, patch(deep, map[string]any{"parent_id": to}))
	}
	it.poolShortage(t, remove(a, outside))
	it.poolShortage(t, remove(deep, outside))
	it.poolShortage(t, remove(b, outside))
	list := decode[generated.QuestionCategoryList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: questionCategoryPath(c.course.Id), token: c.teacher.token,
	}))
	for _, item := range list.Items {
		if want, ok := map[uuid.UUID]uuid.UUID{a: parent, b: parent, deep: a}[item.Id]; ok && valueOr(item.ParentId, uuid.Nil) != want {
			t.Errorf("category %s is under %v, want %s", item.Name, item.ParentId, want)
		}
		if item.Name == "Renamed" {
			t.Error("refused update renamed the category")
		}
	}
	for id, want := range map[uuid.UUID]int64{a: 1, b: 2, deep: 2} {
		it.assertBank(t, c, id, want)
	}

	// Changes that keep the questions below the parent, or keep the parent.
	it.expect(t, http.StatusOK, patch(a, map[string]any{"parent_id": parent, "name": "Renamed"}))
	it.expect(t, http.StatusOK, patch(deep, map[string]any{"parent_id": b}))
	it.expect(t, http.StatusNoContent, remove(b, parent))
	if got := it.categoryOf(t, c, inB[0]); got != parent {
		t.Errorf("question of the deleted category is in %s, want %s", got, parent)
	}
	// The one spare question may leave with its category, no more.
	it.expect(t, http.StatusNoContent, remove(a, outside))
	if got := it.categoryOf(t, c, inA[0]); got != outside {
		t.Errorf("question of the deleted category is in %s, want %s", got, outside)
	}
	it.poolShortage(t, patch(deep, map[string]any{"parent_id": nil}))
	it.poolShortage(t, patch(deep, map[string]any{"parent_id": outside}))

	// Slots of a category itself still keep it from being deleted at all.
	itself := it.drawnQuiz(t, c, deep, false, 1)
	wantCode(t, it.expect(t, http.StatusConflict, remove(deep, parent)), quiz.CodeQuestionCategoryInUse)

	it.binQuiz(t, c, exam)
	it.expect(t, http.StatusOK, patch(deep, map[string]any{"parent_id": outside}))
	it.binQuiz(t, c, itself)
	it.expect(t, http.StatusNoContent, remove(deep, outside))
	if got := it.categoryOf(t, c, inDeep[0]); got != outside {
		t.Errorf("question of the deleted category is in %s, want %s", got, outside)
	}
}

// Whatever takes questions out of a pool and saved random slots count on the
// same questions, so of two requests that do not both fit only one succeeds.
func TestIntegrationMoveQuestionsConcurrently(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	outside := it.newQuestionCategory(t, c.teacher.token, c.course.Id, "Outside", nil).Id

	// A subcategory with three questions, and two slots that draw from its
	// parent: one question to spare.
	type fixture struct {
		child uuid.UUID
		ids   []uuid.UUID
		slots call
	}
	setUp := func(name string) fixture {
		t.Helper()
		parent := it.newQuestionCategory(t, c.teacher.token, c.course.Id, name+" parent", nil).Id
		child := it.newQuestionCategory(t, c.teacher.token, c.course.Id, name+" child", &parent).Id
		exam := it.newQuiz(t, c, generated.CreateQuizRequest{Title: name})
		return fixture{child: child, ids: it.questionsIn(t, c, child, 3), slots: call{
			method: http.MethodPut, path: quizPath(exam.Id, "questions"), token: c.teacher.token,
			body: generated.SetQuizQuestionsRequest{Questions: []generated.QuizSlotInput{randomSlot(parent, true, 1), randomSlot(parent, true, 1)}},
		}}
	}
	// oneOf sends both requests at once and returns the status of the second.
	oneOf := func(name string, first, second call) int {
		t.Helper()
		var replies [2]reply
		var errs [2]error
		var wg sync.WaitGroup
		for i, request := range []call{first, second} {
			wg.Go(func() { replies[i], errs[i] = it.send(t.Context(), request) })
		}
		wg.Wait()
		conflicts := 0
		for i, got := range replies {
			switch {
			case errs[i] != nil:
				t.Fatalf("%s: %v", name, errs[i])
			case got.status == http.StatusConflict:
				conflicts++
				if code := decode[generated.ProblemDetail](t, got).Code; code != quiz.CodeRandomPoolShortage && code != quiz.CodeRandomShortage {
					t.Fatalf("%s: conflict = %s", name, got.body)
				}
			case got.status != http.StatusOK && got.status != http.StatusNoContent:
				t.Fatalf("%s: %d %s", name, got.status, got.body)
			}
		}
		if conflicts != 1 {
			t.Fatalf("%s: %d and %d, want exactly one conflict", name, replies[0].status, replies[1].status)
		}
		return replies[1].status
	}

	for round := range 5 {
		for race, leave := range map[string]func(fixture) call{
			"move": func(f fixture) call { return moveCall(c.teacher.token, c.course.Id, outside, f.ids[:2]...) },
			"reparent": func(f fixture) call {
				return patchCategoryCall(c.teacher.token, c.course.Id, f.child, map[string]any{"parent_id": outside})
			},
			"dissolve": func(f fixture) call { return deleteCategoryCall(c.teacher.token, c.course.Id, f.child, outside) },
		} {
			name := fmt.Sprintf("%s %d", race, round)
			f := setUp(name)
			left := oneOf(name, f.slots, leave(f)) != http.StatusConflict
			want := map[bool]uuid.UUID{true: outside, false: f.child}[left]
			if race == "reparent" {
				want = f.child // The questions go along with their category.
			}
			if got := it.categoryOf(t, c, f.ids[0]); got != want {
				t.Errorf("%s: question is in %s, want %s", name, got, want)
			}
		}

		// Two questions leave at once, each by another way.
		name := fmt.Sprintf("two moves %d", round)
		f := setUp(name)
		it.expect(t, http.StatusOK, f.slots)
		oneOf(name, moveCall(c.teacher.token, c.course.Id, outside, f.ids[0]),
			patchQuestionCall(c.teacher.token, f.ids[1], map[string]any{"category_id": outside}))
		it.assertBank(t, c, f.child, 2)
	}
}
