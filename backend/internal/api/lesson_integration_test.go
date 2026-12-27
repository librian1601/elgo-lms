package api

// Integration tests of the lesson module (M7-02 Wave 3A) on the harness of
// iam_integration_test.go.

import (
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/lesson"
)

func lessonPath(id uuid.UUID, rest ...string) string {
	return strings.Join(append([]string{"/api/v1/lessons", id.String()}, rest...), "/")
}

func (it *integration) newLesson(t *testing.T, c classroom, body generated.CreateLessonRequest) generated.Lesson {
	t.Helper()
	if body.Title == "" {
		body.Title = "Pelajaran Bercabang"
	}
	return decode[generated.Lesson](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(c.course.Id, "sections", c.week.Id.String(), "lessons"),
		token: c.teacher.token, body: body,
	}))
}

func (it *integration) getLesson(t *testing.T, token string, id uuid.UUID) generated.Lesson {
	t.Helper()
	return decode[generated.Lesson](t, it.expect(t, http.StatusOK, call{method: http.MethodGet, path: lessonPath(id), token: token}))
}

func (it *integration) patchLesson(t *testing.T, c classroom, id uuid.UUID, body generated.UpdateLessonRequest) {
	t.Helper()
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: lessonPath(id), token: c.teacher.token, body: body,
	})
}

func (it *integration) lessonPage(t *testing.T, c classroom, id uuid.UUID, body generated.LessonPageInput) generated.LessonPage {
	t.Helper()
	return decode[generated.LessonPage](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: lessonPath(id, "pages"), token: c.teacher.token, body: body,
	}))
}

func branchTo(label string, jump generated.LessonJumpType) generated.LessonBranchInput {
	return generated.LessonBranchInput{Label: &label, JumpType: jump}
}

func branchToPage(label string, target uuid.UUID) generated.LessonBranchInput {
	branch := branchTo(label, generated.LessonJumpSpecificPage)
	branch.JumpTargetPageId = nullable.NewNullableWithValue(target)
	return branch
}

func rightAnswer(branch generated.LessonBranchInput, points float64) generated.LessonBranchInput {
	branch.IsCorrect, branch.Score = refOf(true), &points
	return branch
}

func contentPage(title string, branches ...generated.LessonBranchInput) generated.LessonPageInput {
	if branches == nil {
		branches = []generated.LessonBranchInput{}
	}
	return generated.LessonPageInput{Kind: generated.LessonPageKindContent, Title: title, Branches: branches}
}

func questionPage(kind generated.LessonQuestionType, title string, branches ...generated.LessonBranchInput) generated.LessonPageInput {
	return generated.LessonPageInput{Kind: generated.LessonPageKindQuestion, QuestionType: &kind, Title: title, Branches: branches}
}

// twoChoices is a question whose right choice goes on and is worth points, and
// whose wrong one goes on as well.
func twoChoices(title string, points float64) generated.LessonPageInput {
	return questionPage(generated.LessonQuestionMcq, title,
		rightAnswer(branchTo("Benar", generated.LessonJumpNextPage), points), branchTo("Salah", generated.LessonJumpNextPage))
}

func startLessonCall(token string, id uuid.UUID) call {
	return call{method: http.MethodPost, path: lessonPath(id, "attempts"), token: token}
}

// lessonStep answers the page state is on: with the choice that has the label,
// or by typing text when the page offers none.
func lessonStep(t *testing.T, token string, id uuid.UUID, state generated.LessonPlayState, answer string) call {
	t.Helper()
	if state.Page == nil {
		t.Fatalf("attempt %s is on no page", state.Attempt.Id)
	}
	body := generated.LessonStepInput{PageId: state.Page.Id, Step: state.Attempt.StepCount + 1}
	for _, choice := range state.Page.Choices {
		if choice.Label == answer {
			body.BranchId = &choice.Id
		}
	}
	if body.BranchId == nil && answer != "" {
		body.AnswerText = &answer
	}
	return call{
		method: http.MethodPost, path: lessonPath(id, "attempts", state.Attempt.Id.String(), "steps"), token: token, body: body,
	}
}

func (it *integration) takeStep(t *testing.T, token string, id uuid.UUID, state generated.LessonPlayState, answer string) generated.LessonStepResult {
	t.Helper()
	return decode[generated.LessonStepResult](t, it.expect(t, http.StatusOK, lessonStep(t, token, id, state, answer)))
}

// playLesson goes through a whole new attempt with the answers given.
func (it *integration) playLesson(t *testing.T, token string, id uuid.UUID, answers ...string) generated.LessonAttempt {
	t.Helper()
	state := decode[generated.LessonPlayState](t, it.expect(t, http.StatusCreated, startLessonCall(token, id)))
	for _, answer := range answers {
		state = it.takeStep(t, token, id, state, answer).State
	}
	if state.Attempt.Status != generated.LessonAttemptCompleted {
		t.Fatalf("attempt after %v = %+v, want it completed", answers, state.Attempt)
	}
	return state.Attempt
}

func nullableIs[T comparable](value nullable.Nullable[T], want T) bool {
	got, err := value.Get()
	return err == nil && got == want
}

func TestIntegrationLessonAuthoring(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)

	create := call{
		method: http.MethodPost, path: coursePath(c.course.Id, "sections", c.week.Id.String(), "lessons"),
		body: generated.CreateLessonRequest{Title: "Pelajaran"},
	}
	for token, status := range map[string]int{"": http.StatusUnauthorized, c.student.token: http.StatusForbidden} {
		create.token = token
		it.expect(t, status, create)
	}
	created := it.newLesson(t, c, generated.CreateLessonRequest{})
	id := created.Activity.Id
	if created.Activity.Kind != generated.ActivityKindLesson || created.MaxScore != 100 || !created.MaxAttempts.IsNull() ||
		!created.AllowReview || created.GradingMethod != generated.LessonGradingHighest || !created.CanManage ||
		created.CanStart || created.PageCount != 0 || created.AttemptCount == nil {
		t.Fatalf("created = %+v", created)
	}
	for field, bad := range map[string]generated.UpdateLessonRequest{
		"max_score":      {MaxScore: refOf(0.0)},
		"max_attempts":   {MaxAttempts: nullable.NewNullableWithValue(0)},
		"grading_method": {GradingMethod: refOf(generated.LessonGradingMethod("median"))},
		"close_at":       {OpenAt: nullable.NewNullableWithValue(time.Now()), CloseAt: nullable.NewNullableWithValue(time.Now().Add(-time.Hour))},
	} {
		got := it.expect(t, http.StatusBadRequest, call{method: http.MethodPatch, path: lessonPath(id), token: c.teacher.token, body: bad})
		if !strings.Contains(string(got.body), field) {
			t.Errorf("problem = %s, want one about %s", got.body, field)
		}
	}

	// HTML is sanitized before it is stored.
	intro := contentPage("Pengantar", branchTo("Lanjut", generated.LessonJumpNextPage))
	intro.BodyHtml = refOf(`<h2>Halo</h2><script>alert(1)</script><p onclick="x()">Baca</p>`)
	intro.Branches[0].ResponseHtml = refOf(`<b>Bagus</b><img src="x" onerror="alert(1)">`)
	first := it.lessonPage(t, c, id, intro)
	question := it.lessonPage(t, c, id, questionPage(generated.LessonQuestionMcq, "Soal 1",
		rightAnswer(branchTo("Jakarta", generated.LessonJumpEndOfLesson), 2), branchToPage("Bandung", first.Id)))
	var storedBody, storedResponse string
	if err := it.pool.QueryRow(t.Context(),
		"SELECT p.body_html, b.response_html FROM lesson_pages p JOIN lesson_branches b ON b.page_id = p.id WHERE p.id = $1", first.Id,
	).Scan(&storedBody, &storedResponse); err != nil {
		t.Fatalf("read the page: %v", err)
	}
	if storedBody != "<h2>Halo</h2><p>Baca</p>" || strings.Contains(storedResponse, "onerror") || !strings.Contains(storedResponse, "<b>Bagus</b>") {
		t.Errorf("stored body %q, response %q", storedBody, storedResponse)
	}
	if question.Position != 1 || len(question.Branches) != 2 || !nullableIs(question.Branches[1].JumpTargetPageId, first.Id) {
		t.Errorf("question = %+v", question)
	}

	// A jump stays inside its lesson, also when a page is changed.
	other := it.newLesson(t, c, generated.CreateLessonRequest{Title: "Lain"})
	stranger := it.lessonPage(t, c, other.Activity.Id, contentPage("Halaman lain"))
	pageCall := func(method string, pageID uuid.UUID, body any) call {
		return call{method: method, path: lessonPath(id, "pages", pageID.String()), token: c.teacher.token, body: body}
	}
	for _, refused := range []call{
		{method: http.MethodPost, path: lessonPath(id, "pages"), token: c.teacher.token, body: contentPage("x", branchToPage("Ke lain", stranger.Id))},
		pageCall(http.MethodPut, first.Id, contentPage("x", branchToPage("Ke lain", stranger.Id))),
		pageCall(http.MethodPut, first.Id, contentPage("x", branchToPage("Entah", uuid.New()))),
	} {
		if got := it.expect(t, http.StatusBadRequest, refused); !strings.Contains(string(got.body), "jump_target_page_id") {
			t.Errorf("problem = %s, want one about the target", got.body)
		}
	}
	it.expect(t, http.StatusNotFound, pageCall(http.MethodPut, stranger.Id, contentPage("x")))
	it.expect(t, http.StatusNotFound, pageCall(http.MethodDelete, stranger.Id, nil))

	// Branches sent with their id stay the same branches.
	keep := branchToPage("Ulangi pengantar", first.Id)
	keep.Id = &question.Branches[1].Id
	changed := decode[generated.LessonPage](t, it.expect(t, http.StatusOK, pageCall(http.MethodPut, question.Id,
		questionPage(generated.LessonQuestionMcq, "Soal ibu kota", keep, rightAnswer(branchTo("Jakarta", generated.LessonJumpNextPage), 1)))))
	if changed.Title != "Soal ibu kota" || changed.Branches[0].Id != question.Branches[1].Id || changed.Branches[1].Id == question.Branches[0].Id {
		t.Errorf("changed = %+v", changed)
	}

	// A new order names every page exactly once.
	last := it.lessonPage(t, c, id, contentPage("Penutup"))
	reorder := func(ids ...uuid.UUID) call {
		return call{method: http.MethodPut, path: lessonPath(id, "pages", "reorder"), token: c.teacher.token, body: generated.ReorderLessonPagesRequest{PageIds: ids}}
	}
	it.expect(t, http.StatusBadRequest, reorder(first.Id, question.Id))
	it.expect(t, http.StatusBadRequest, reorder(first.Id, first.Id, question.Id))
	it.expect(t, http.StatusBadRequest, reorder(first.Id, question.Id, stranger.Id))
	ordered := decode[generated.LessonPageList](t, it.expect(t, http.StatusOK, reorder(last.Id, first.Id, question.Id)))
	for i, want := range []uuid.UUID{last.Id, first.Id, question.Id} {
		if ordered.Items[i].Id != want || ordered.Items[i].Position != i {
			t.Errorf("page %d = %s at %d, want %s", i, ordered.Items[i].Id, ordered.Items[i].Position, want)
		}
	}

	// A page that another one leads to stays; the others can go.
	wantCode(t, it.expect(t, http.StatusConflict, pageCall(http.MethodDelete, first.Id, nil)), lesson.CodePageReferenced)
	it.expect(t, http.StatusNoContent, pageCall(http.MethodDelete, last.Id, nil))

	// Every operation on the pages is for those who manage the activity.
	for _, denied := range []call{
		{method: http.MethodPatch, path: lessonPath(id), body: generated.UpdateLessonRequest{Title: refOf("x")}},
		{method: http.MethodGet, path: lessonPath(id, "pages")},
		{method: http.MethodPost, path: lessonPath(id, "pages"), body: contentPage("x")},
		{method: http.MethodPut, path: lessonPath(id, "pages", first.Id.String()), body: contentPage("x")},
		{method: http.MethodDelete, path: lessonPath(id, "pages", first.Id.String())},
		{method: http.MethodPut, path: lessonPath(id, "pages", "reorder"), body: generated.ReorderLessonPagesRequest{PageIds: []uuid.UUID{}}},
		{method: http.MethodGet, path: lessonPath(id, "attempts")},
		{method: http.MethodGet, path: lessonPath(id, "export")},
	} {
		denied.token = c.student.token
		it.expect(t, http.StatusForbidden, denied)
	}
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: lessonPath(id), token: c.outsider.token})
	glossary := it.newGlossary(t, c, generated.CreateGlossaryRequest{})
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: lessonPath(glossary.Activity.Id), token: c.teacher.token})
}

// content -> question; a wrong answer leads to a remedial page and back, the
// right one to the end.
func TestIntegrationLessonBranchingWithoutLeaks(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	classmate := it.enrolStudent(t, c)
	id := it.newLesson(t, c, generated.CreateLessonRequest{MaxScore: refOf(80.0)}).Activity.Id
	wantCode(t, it.expect(t, http.StatusConflict, startLessonCall(c.student.token, id)), lesson.CodeNoPages)

	it.lessonPage(t, c, id, contentPage("Pengantar"))
	question := it.lessonPage(t, c, id, questionPage(generated.LessonQuestionMcq, "Ibu kota Indonesia?",
		branchTo("Bandung", generated.LessonJumpThisPage), rightAnswer(branchTo("Jakarta", generated.LessonJumpNextPage), 1)))
	remedial := it.lessonPage(t, c, id, contentPage("Bacaan ulang", branchToPage("Coba lagi", question.Id)))
	typed := questionPage(generated.LessonQuestionShortText, "Lambang negara?",
		rightAnswer(generated.LessonBranchInput{AnswerText: nullable.NewNullableWithValue("Garuda-Kunci"), JumpType: generated.LessonJumpEndOfLesson}, 3),
		generated.LessonBranchInput{AnswerText: nullable.NewNullNullable[string](), JumpType: generated.LessonJumpEndOfLesson, ResponseHtml: refOf("<p>Belum tepat.</p>")})
	last := it.lessonPage(t, c, id, typed)
	skipped := it.lessonPage(t, c, id, twoChoices("Tidak pernah dilewati", 100))
	wrong, right := branchToPage("Bandung", remedial.Id), rightAnswer(branchToPage("Jakarta", last.Id), 1)
	wrong.ResponseHtml = refOf("<p>Itu Jawa Barat.</p>")
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: lessonPath(id, "pages", question.Id.String()), token: c.teacher.token,
		body: questionPage(generated.LessonQuestionMcq, "Ibu kota Indonesia?", wrong, right),
	})

	// Those who manage the lesson and those not enrolled do not take part.
	it.expect(t, http.StatusForbidden, startLessonCall(c.teacher.token, id))
	it.expect(t, http.StatusForbidden, startLessonCall(c.outsider.token, id))

	noSecrets := func(what string, got reply) reply {
		t.Helper()
		for _, secret := range []string{"\"is_correct\":true", "\"is_correct\":false", "jump", "Garuda-Kunci", "answer_text", "\"branches\"", "Jawa Barat", "Belum tepat"} {
			if strings.Contains(string(got.body), secret) {
				t.Errorf("%s gives %q away: %s", what, secret, got.body)
			}
		}
		return got
	}
	started := noSecrets("the start", it.expect(t, http.StatusCreated, startLessonCall(c.student.token, id)))
	state := decode[generated.LessonPlayState](t, started)
	if state.Page == nil || state.Page.Title != "Pengantar" || len(state.Page.Choices) != 0 || state.PageCount != 5 || state.PagesDone != 0 {
		t.Fatalf("start = %+v", state)
	}
	attemptID := state.Attempt.Id
	play := call{method: http.MethodGet, path: lessonPath(id, "attempts", attemptID.String(), "play"), token: c.student.token}

	// Going on without a choice, then a wrong answer.
	step := it.expect(t, http.StatusOK, lessonStep(t, c.student.token, id, state, ""))
	state = decode[generated.LessonStepResult](t, step).State
	if state.Page == nil || state.Page.Id != question.Id || len(state.Page.Choices) != 2 {
		t.Fatalf("after the introduction = %+v", state)
	}
	noSecrets("the question", it.expect(t, http.StatusOK, play))
	noSecrets("starting again", it.expect(t, http.StatusOK, startLessonCall(c.student.token, id)))
	stale := lessonStep(t, c.student.token, id, state, "Bandung")
	result := it.takeStep(t, c.student.token, id, state, "Bandung")
	if !nullableIs(result.IsCorrect, false) || result.ResponseHtml != "<p>Itu Jawa Barat.</p>" || result.PointsPossible != 1 ||
		result.State.Page == nil || result.State.Page.Id != remedial.Id {
		t.Fatalf("wrong answer = %+v", result)
	}
	// The same step again, as from a second tab, is not a second answer.
	wantCode(t, it.expect(t, http.StatusConflict, stale), lesson.CodePageChanged)

	state = it.takeStep(t, c.student.token, id, result.State, "Coba lagi").State
	if state.Page == nil || state.Page.Id != question.Id {
		t.Fatalf("after the remedial page = %+v", state)
	}
	result = it.takeStep(t, c.student.token, id, state, "Jakarta")
	if !nullableIs(result.IsCorrect, true) || result.PointsAwarded != 1 || result.State.Page == nil || result.State.Page.Id != last.Id {
		t.Fatalf("right answer = %+v", result)
	}
	noSecrets("the typed question", it.expect(t, http.StatusOK, play))
	it.expect(t, http.StatusBadRequest, lessonStep(t, c.student.token, id, result.State, " "))

	// Another participant's attempt does not exist for the others.
	for _, foreign := range []call{play, {method: http.MethodGet, path: lessonPath(id, "attempts", attemptID.String())}, lessonStep(t, "", id, result.State, "x")} {
		foreign.token = classmate.token
		it.expect(t, http.StatusNotFound, foreign)
	}
	review := call{method: http.MethodGet, path: lessonPath(id, "attempts", attemptID.String()), token: c.student.token}
	wantCode(t, it.expect(t, http.StatusConflict, review), lesson.CodeAttemptInProgress)

	// Typed answers are compared without case and outer spaces. The page that
	// was jumped over does not lower the score.
	events := it.events(lesson.EventLessonGraded)
	result = it.takeStep(t, c.student.token, id, result.State, "  garuda-KUNCI ")
	done := result.State
	if !nullableIs(result.IsCorrect, true) || done.Page != nil || done.Attempt.Status != generated.LessonAttemptCompleted ||
		done.Attempt.EarnedPoints != 4 || done.Attempt.MaxPoints != 4 || !nullableIs(done.Attempt.Score, 80) || done.Attempt.StepCount != 5 || done.PagesDone != 4 {
		t.Fatalf("done = %+v", result)
	}
	graded, ok := nextEvent(t, events).(lesson.LessonGraded)
	if !ok || graded.UserID != c.student.ID || graded.AttemptID != attemptID || graded.Score != 80 || graded.MaxScore != 80 || graded.CourseID != c.course.Id {
		t.Errorf("event = %+v", graded)
	}
	again := call{
		method: http.MethodPost, path: lessonPath(id, "attempts", attemptID.String(), "steps"), token: c.student.token,
		body: generated.LessonStepInput{PageId: last.Id, Step: 6, AnswerText: refOf("x")},
	}
	wantCode(t, it.expect(t, http.StatusConflict, again), lesson.CodeAttemptCompleted)

	// The review shows the participant's own way, not the right answers.
	reviewed := it.expect(t, http.StatusOK, review)
	detail := decode[generated.LessonAttemptDetail](t, reviewed)
	if len(detail.Steps) != 5 || len(detail.Pages) != 4 || detail.Participant != nil || detail.Steps[1].ResponseHtml != "<p>Itu Jawa Barat.</p>" ||
		!nullableIs(detail.Steps[1].AnswerText, "Bandung") {
		t.Errorf("review = %+v", detail)
	}
	for _, secret := range []string{"Garuda-Kunci", "jump", skipped.Id.String(), "\"branches\""} {
		if strings.Contains(string(reviewed.body), secret) {
			t.Errorf("the review gives %q away: %s", secret, reviewed.body)
		}
	}
	it.patchLesson(t, c, id, generated.UpdateLessonRequest{AllowReview: refOf(false)})
	wantCode(t, it.expect(t, http.StatusForbidden, review), lesson.CodeReviewDisabled)
	review.token = c.teacher.token
	if detail = decode[generated.LessonAttemptDetail](t, it.expect(t, http.StatusOK, review)); detail.Participant == nil || detail.Participant.UserId != c.student.ID {
		t.Errorf("detail for the teacher = %+v", detail.Participant)
	}
}

func TestIntegrationLessonWindowAndAttempts(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	id := it.newLesson(t, c, generated.CreateLessonRequest{
		MaxAttempts: nullable.NewNullableWithValue(2), OpenAt: nullable.NewNullableWithValue(time.Now().Add(time.Hour)),
	}).Activity.Id
	it.lessonPage(t, c, id, twoChoices("Soal", 1))

	wantCode(t, it.expect(t, http.StatusConflict, startLessonCall(c.student.token, id)), lesson.CodeNotOpen)
	if got := it.getLesson(t, c.student.token, id); got.CanStart || got.IsOpen || !nullableIs(got.AttemptsLeft, 2) {
		t.Errorf("before it opens = %+v", got)
	}
	never := nullable.NewNullNullable[time.Time]()
	it.patchLesson(t, c, id, generated.UpdateLessonRequest{OpenAt: never})

	// Many starts at once make one attempt, which all of them return.
	var created, resumed atomic.Int32
	inParallel(t, 8, func() {
		result, err := it.send(t.Context(), startLessonCall(c.student.token, id))
		switch {
		case err != nil:
			t.Errorf("send: %v", err)
		case result.status == http.StatusCreated:
			created.Add(1)
		case result.status == http.StatusOK:
			resumed.Add(1)
		default:
			t.Errorf("status %d: %s", result.status, result.body)
		}
	})
	if created.Load() != 1 || resumed.Load() != 7 {
		t.Errorf("%d started and %d resumed, want 1 and 7", created.Load(), resumed.Load())
	}

	// An attempt under way stops when the lesson closes, and goes on after.
	state := decode[generated.LessonPlayState](t, it.expect(t, http.StatusOK, startLessonCall(c.student.token, id)))
	it.patchLesson(t, c, id, generated.UpdateLessonRequest{CloseAt: nullable.NewNullableWithValue(time.Now().Add(-time.Second))})
	play := call{method: http.MethodGet, path: lessonPath(id, "attempts", state.Attempt.Id.String(), "play"), token: c.student.token}
	for _, late := range []call{startLessonCall(c.student.token, id), play, lessonStep(t, c.student.token, id, state, "Benar")} {
		wantCode(t, it.expect(t, http.StatusConflict, late), lesson.CodeClosed)
	}
	it.patchLesson(t, c, id, generated.UpdateLessonRequest{CloseAt: never})

	// Of many answers to one page at once, one counts.
	events := it.events(lesson.EventLessonGraded)
	answer := lessonStep(t, c.student.token, id, state, "Benar")
	var taken, refused atomic.Int32
	inParallel(t, 8, func() {
		result, err := it.send(t.Context(), answer)
		switch {
		case err != nil:
			t.Errorf("send: %v", err)
		case result.status == http.StatusOK:
			taken.Add(1)
		case result.status == http.StatusConflict:
			refused.Add(1)
		default:
			t.Errorf("status %d: %s", result.status, result.body)
		}
	})
	if taken.Load() != 1 || refused.Load() != 7 {
		t.Errorf("%d answers taken and %d refused, want 1 and 7", taken.Load(), refused.Load())
	}
	nextEvent(t, events)
	assertNoEvent(t, events)
	if n := it.countRows(t, "SELECT COUNT(*) FROM lesson_attempt_steps WHERE attempt_id = $1", state.Attempt.Id); n != 1 {
		t.Errorf("%d steps are stored, want 1", n)
	}

	it.playLesson(t, c.student.token, id, "Salah")
	wantCode(t, it.expect(t, http.StatusConflict, startLessonCall(c.student.token, id)), lesson.CodeAttemptsExhausted)
	got := it.getLesson(t, c.student.token, id)
	if got.CanStart || !nullableIs(got.AttemptsLeft, 0) || len(got.Attempts) != 2 || !nullableIs(got.FinalScore, 100) || got.AttemptCount != nil {
		t.Errorf("after both attempts = %+v", got)
	}
	// A completed attempt can still be opened: it shows the result.
	if done := decode[generated.LessonPlayState](t, it.expect(t, http.StatusOK, play)); done.Page != nil || !nullableIs(done.Attempt.Score, 100) {
		t.Errorf("completed attempt = %+v", done)
	}
	it.patchLesson(t, c, id, generated.UpdateLessonRequest{MaxAttempts: nullable.NewNullNullable[int]()})
	it.expect(t, http.StatusCreated, startLessonCall(c.student.token, id))
}

func inParallel(t *testing.T, n int, work func()) {
	t.Helper()
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			<-start
			work()
		})
	}
	close(start)
	wg.Wait()
}

// A lesson that leads in circles ends after the limit of steps.
func TestIntegrationLessonLoopEnds(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	id := it.newLesson(t, c, generated.CreateLessonRequest{}).Activity.Id
	it.lessonPage(t, c, id, questionPage(generated.LessonQuestionTrueFalse, "Benar atau salah?",
		rightAnswer(branchTo("Benar", generated.LessonJumpEndOfLesson), 1), branchTo("Salah", generated.LessonJumpThisPage)))

	state := decode[generated.LessonPlayState](t, it.expect(t, http.StatusCreated, startLessonCall(c.student.token, id)))
	var result generated.LessonStepResult
	for taken := 1; taken <= 50; taken++ {
		result = it.takeStep(t, c.student.token, id, state, "Salah")
		state = result.State
		if completed := state.Attempt.Status == generated.LessonAttemptCompleted; completed != (taken == 50) || result.StepLimitReached != completed {
			t.Fatalf("after step %d: %+v", taken, result)
		}
	}
	if !nullableIs(state.Attempt.Score, 0) || state.Page != nil {
		t.Errorf("at the limit = %+v", state)
	}
}

func TestIntegrationLessonGradebookAndCompletion(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	created := it.newLesson(t, c, generated.CreateLessonRequest{Title: "Pecahan"})
	id := created.Activity.Id
	it.lessonPage(t, c, id, twoChoices("Soal 1", 1))
	it.lessonPage(t, c, id, twoChoices("Soal 2", 2))
	it.requireSubmit(t, c, id)

	grade := func(what string, maxScore, want float64) {
		t.Helper()
		eventually(t, what, func() bool {
			m := it.matrix(t, c.teacher.token, c.course.Id)
			item := sourceItem(m, id)
			if item == nil || item.MaxScore != maxScore {
				return false
			}
			cell := cellOf(m, c.student.ID, item.Id)
			return cell != nil && scoreIs(cell.Score, want)
		})
	}
	eventually(t, "the item of a new lesson", func() bool {
		item := sourceItem(it.matrix(t, c.teacher.token, c.course.Id), id)
		return item != nil && item.MaxScore == 100 && item.Title == "Pecahan" && item.SourceType == generated.GradeSourceLesson
	})

	// Opening the lesson does not complete it; finishing an attempt does.
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: lessonPath(id), token: c.student.token})
	it.playLesson(t, c.student.token, id, "Salah", "Benar") // 2 of 3
	waitActivityCompleted(t, it, c.student.token, c.course.Id, id)
	grade("the first grade", 100, 66.67)
	it.playLesson(t, c.student.token, id, "Benar", "Salah") // 1 of 3
	grade("the highest grade", 100, 66.67)

	it.patchLesson(t, c, id, generated.UpdateLessonRequest{GradingMethod: refOf(generated.LessonGradingLatest)})
	grade("the latest grade", 100, 33.33)
	it.patchLesson(t, c, id, generated.UpdateLessonRequest{GradingMethod: refOf(generated.LessonGradingAverage)})
	grade("the average grade", 100, 50)
	it.playLesson(t, c.student.token, id, "Benar", "Benar") // 3 of 3
	grade("the average of three", 100, 66.67)
	if got := it.getLesson(t, c.student.token, id); !nullableIs(got.FinalScore, 66.67) {
		t.Errorf("final score = %v", got.FinalScore)
	}

	// Another maximum moves the attempts and the gradebook together.
	it.patchLesson(t, c, id, generated.UpdateLessonRequest{MaxScore: refOf(10.0), Title: refOf("Pecahan 2")})
	grade("the grade of 10", 10, 6.67)
	if got := it.getLesson(t, c.student.token, id); !nullableIs(got.Attempts[2].Score, 10) || !nullableIs(got.Attempts[1].Score, 3.33) {
		t.Errorf("rescaled attempts = %+v", got.Attempts)
	}
	if item := sourceItem(it.matrix(t, c.teacher.token, c.course.Id), id); item == nil || item.Title != "Pecahan 2" {
		t.Errorf("renamed item = %+v", item)
	}

	// The column goes with the lesson, and comes back with it.
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: activityPath(id), token: c.teacher.token})
	eventually(t, "the item to go", func() bool { return sourceItem(it.matrix(t, c.teacher.token, c.course.Id), id) == nil })
	it.restore(t, http.StatusNoContent, c.admin.token, generated.TrashEntityActivity, id)
	grade("the restored grade", 10, 6.67)
}

// A lesson without questions gives full marks for getting to its end, which a
// completion rule on the grade sees too.
func TestIntegrationLessonWithoutQuestions(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	id := it.newLesson(t, c, generated.CreateLessonRequest{MaxScore: refOf(20.0)}).Activity.Id
	it.lessonPage(t, c, id, contentPage("Satu", branchTo("Terus", generated.LessonJumpNextPage)))
	it.lessonPage(t, c, id, contentPage("Dua"))
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: coursePath(c.course.Id), token: c.teacher.token,
		body: generated.UpdateCourseRequest{CompletionEnabled: refOf(true)},
	})
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: completionRulePath(id), token: c.teacher.token,
		body: generated.SetActivityCompletionRuleRequest{Mode: generated.CompletionRuleModeAuto, RequireGrade: refOf(true)},
	})

	attempt := it.playLesson(t, c.student.token, id, "Terus", "")
	if !nullableIs(attempt.Score, 20) || attempt.MaxPoints != 0 {
		t.Errorf("attempt = %+v", attempt)
	}
	waitActivityCompleted(t, it, c.student.token, c.course.Id, id)
}

func TestIntegrationLessonReportAndGuards(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	classmate := it.enrolStudent(t, c)
	id := it.newLesson(t, c, generated.CreateLessonRequest{Title: "=Pelajaran"}).Activity.Id
	first := it.lessonPage(t, c, id, twoChoices("Soal 1", 1))
	second := it.lessonPage(t, c, id, contentPage("Bacaan"))
	third := it.lessonPage(t, c, id, contentPage("Penutup"))
	if _, err := it.pool.Exec(t.Context(), "UPDATE users SET first_name = '=cmd()', last_name = '' WHERE id = $1", classmate.ID); err != nil {
		t.Fatalf("rename: %v", err)
	}

	it.playLesson(t, c.student.token, id, "Benar", "", "")
	it.playLesson(t, c.student.token, id, "Salah", "", "")
	open := decode[generated.LessonPlayState](t, it.expect(t, http.StatusCreated, startLessonCall(classmate.token, id)))
	open = it.takeStep(t, classmate.token, id, open, "Benar").State

	list := func(query string) generated.LessonAttemptPage {
		t.Helper()
		return decode[generated.LessonAttemptPage](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: lessonPath(id, "attempts") + query, token: c.teacher.token,
		}))
	}
	report := list("")
	if report.Total != 3 || len(report.Items) != 3 || report.Stats.ParticipantCount != 2 || report.Stats.CompletedCount != 2 ||
		!nullableIs(report.Stats.AverageScore, 50) || !nullableIs(report.Stats.HighestScore, 100) {
		t.Fatalf("report = %+v", report)
	}
	// The grade is over all attempts, also those on another page of the report.
	if page := list("?limit=1&offset=1"); len(page.Items) != 1 || page.Items[0].Participant.UserId != c.student.ID ||
		!nullableIs(page.Items[0].Attempt.Score, 0) || !nullableIs(page.Items[0].FinalScore, 100) {
		t.Errorf("second page = %+v", page)
	}
	if !report.Items[0].FinalScore.IsNull() || !report.Items[0].Attempt.Score.IsNull() {
		t.Errorf("an open attempt has a grade: %+v", report.Items[0])
	}
	it.expect(t, http.StatusBadRequest, call{method: http.MethodGet, path: lessonPath(id, "attempts") + "?limit=101", token: c.teacher.token})

	export := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: lessonPath(id, "export"), token: c.teacher.token})
	content := string(export.body)
	for _, want := range []string{"\xef\xbb\xbfFull name,Email,Attempt,Status", "\n'=cmd(),", c.student.Email, "Final grade (highest)"} {
		if !strings.Contains(content, want) {
			t.Errorf("the CSV lacks %q:\n%s", want, content)
		}
	}
	if strings.Count(content, "\n") != 4 {
		t.Errorf("the CSV has not a row for each attempt:\n%s", content)
	}
	if got := export.header.Get("Content-Disposition"); !strings.Contains(got, "attachment") || !strings.Contains(got, ".csv") {
		t.Errorf("Content-Disposition = %q", got)
	}
	if got := export.header.Get("Cache-Control"); got != "private, no-store" {
		t.Errorf("Cache-Control = %q", got)
	}

	// Pages with answers keep their kind and stay, but their text can change.
	pageCall := func(method string, pageID uuid.UUID, body any) call {
		return call{method: method, path: lessonPath(id, "pages", pageID.String()), token: c.teacher.token, body: body}
	}
	wantCode(t, it.expect(t, http.StatusConflict, pageCall(http.MethodDelete, first.Id, nil)), lesson.CodePageHasAnswers)
	wantCode(t, it.expect(t, http.StatusConflict, pageCall(http.MethodPut, first.Id, contentPage("Soal 1"))), lesson.CodePageHasAnswers)
	if got := decode[generated.LessonPage](t, it.expect(t, http.StatusOK, pageCall(http.MethodPut, first.Id, twoChoices("Soal pertama", 1)))); got.AnswerCount != 3 {
		t.Errorf("answers of the changed page = %d, want 3", got.AnswerCount)
	}
	if n := it.countRows(t, "SELECT COUNT(*) FROM lesson_attempt_steps WHERE page_id = $1 AND answer_text IS NOT NULL", first.Id); n != 3 {
		t.Errorf("%d answers are left after the change, want 3", n)
	}
	// Whoever is on a page that goes finds themselves on the next one.
	extra := it.lessonPage(t, c, id, contentPage("Sisipan"))
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: lessonPath(id, "pages", "reorder"), token: c.teacher.token,
		body: generated.ReorderLessonPagesRequest{PageIds: []uuid.UUID{first.Id, second.Id, extra.Id, third.Id}},
	})
	open = it.takeStep(t, classmate.token, id, open, "").State
	if open.Page == nil || open.Page.Id != extra.Id {
		t.Fatalf("on the inserted page = %+v", open)
	}
	it.expect(t, http.StatusNoContent, pageCall(http.MethodDelete, extra.Id, nil))
	wantCode(t, it.expect(t, http.StatusConflict, lessonStep(t, classmate.token, id, open, "")), lesson.CodePageChanged)
	open = decode[generated.LessonPlayState](t, it.expect(t, http.StatusOK, startLessonCall(classmate.token, id)))
	if open.Page == nil || open.Page.Id != third.Id {
		t.Fatalf("after the page went = %+v", open)
	}

	// A section with a live lesson stays; deleting the lesson keeps its attempts.
	section := call{method: http.MethodDelete, path: coursePath(c.course.Id, "sections", c.week.Id.String()), token: c.teacher.token}
	wantCode(t, it.expect(t, http.StatusConflict, section), course.CodeSectionNotEmpty)
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: activityPath(id), token: c.teacher.token})
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: lessonPath(id), token: c.teacher.token})
	it.expect(t, http.StatusNotFound, lessonStep(t, classmate.token, id, open, ""))
	it.expect(t, http.StatusNoContent, section)
	if n := it.countRows(t, "SELECT COUNT(*) FROM lesson_attempts WHERE activity_id = $1", id); n != 3 {
		t.Errorf("%d attempts are left, want 3", n)
	}
}

func TestIntegrationLessonRateLimit(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	id := it.newLesson(t, c, generated.CreateLessonRequest{}).Activity.Id
	it.lessonPage(t, c, id, contentPage("Satu"))

	it.expect(t, http.StatusCreated, startLessonCall(c.student.token, id))
	for range it.limits.LessonStart.Limit - 1 {
		it.expect(t, http.StatusOK, startLessonCall(c.student.token, id))
	}
	wantRateLimited(t, it.expect(t, http.StatusTooManyRequests, startLessonCall(c.student.token, id)))

	step := call{
		method: http.MethodPost, path: lessonPath(id, "attempts", uuid.NewString(), "steps"), token: c.student.token,
		body: generated.LessonStepInput{PageId: uuid.New(), Step: 1},
	}
	for range it.limits.LessonStep.Limit {
		it.expect(t, http.StatusNotFound, step)
	}
	wantRateLimited(t, it.expect(t, http.StatusTooManyRequests, step))
}
