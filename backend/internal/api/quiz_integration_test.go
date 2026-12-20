package api

// Integration tests of the quiz module against PostgreSQL and Redis: the
// question bank, authoring, timed attempts autosaved over HTTP and the live exam
// WebSocket, grading, forced submission and the sweeper.

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
)

// ---- fixtures ----

func refOf[T any](v T) *T { return &v }

func valueOf[T any](list *[]T) []T {
	if list == nil {
		return nil
	}
	return *list
}

func questionPath(id uuid.UUID) string { return "/api/v1/questions/" + id.String() }

func quizPath(id uuid.UUID, rest ...string) string {
	return strings.Join(append([]string{"/api/v1/quizzes", id.String()}, rest...), "/")
}

func attemptPath(id uuid.UUID, rest ...string) string {
	return strings.Join(append([]string{"/api/v1/quiz-attempts", id.String()}, rest...), "/")
}

// newQuizClassroom is a classroom whose course is removed first when the test
// ends, with its quizzes and questions in one statement: the question lists of
// quizzes are only checked at commit.
func newQuizClassroom(t *testing.T, it *integration) classroom {
	t.Helper()
	c := newClassroom(t, it)
	it.cleanupExec(t, c.course.Id, "DELETE FROM courses WHERE id = $1")
	return c
}

func choices(ids ...string) *[]generated.QuestionOption {
	list := make([]generated.QuestionOption, len(ids))
	for i, id := range ids {
		list[i] = generated.QuestionOption{Id: id, Text: "Option " + strings.ToUpper(id)}
	}
	return &list
}

func (it *integration) newQuestion(t *testing.T, token string, courseID uuid.UUID, request generated.CreateQuestionRequest) generated.Question {
	t.Helper()
	return decode[generated.Question](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(courseID, "questions"), token: token, body: request,
	}))
}

func trueFalse(prompt string, answer bool) generated.CreateQuestionRequest {
	return generated.CreateQuestionRequest{
		Kind: generated.QuestionKindTrueFalse, Prompt: prompt,
		Payload: generated.QuestionPayload{CorrectAnswer: &answer},
	}
}

func (it *integration) newQuiz(t *testing.T, c classroom, request generated.CreateQuizRequest) generated.QuizDetail {
	t.Helper()
	return decode[generated.QuizDetail](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(c.course.Id, "sections", c.week.Id.String(), "quizzes"),
		token: c.teacher.token, body: request,
	}))
}

// entry is one question of a quiz; nil points takes the question's default.
type entry struct {
	id     uuid.UUID
	points *float64
}

func (it *integration) setQuestions(t *testing.T, token string, quizID uuid.UUID, status int, entries ...entry) reply {
	t.Helper()
	listed := make([]map[string]any, len(entries))
	for i, e := range entries {
		listed[i] = map[string]any{"question_id": e.id}
		if e.points != nil {
			listed[i]["points"] = *e.points
		}
	}
	return it.expect(t, status, call{
		method: http.MethodPut, path: quizPath(quizID, "questions"), token: token,
		body: map[string]any{"questions": listed},
	})
}

func (it *integration) startAttempt(t *testing.T, token string, quizID uuid.UUID, status int) reply {
	t.Helper()
	return it.expect(t, status, call{method: http.MethodPost, path: quizPath(quizID, "attempts"), token: token})
}

func answerTo(questionID uuid.UUID, seq int64, payload generated.AnswerPayload) generated.AnswerInput {
	return generated.AnswerInput{QuestionId: questionID, Seq: seq, AnswerPayload: payload}
}

func (it *integration) save(t *testing.T, token string, attemptID uuid.UUID, status int, answers ...generated.AnswerInput) reply {
	t.Helper()
	return it.expect(t, status, call{
		method: http.MethodPut, path: attemptPath(attemptID, "responses"), token: token,
		body: generated.SaveResponsesRequest{Responses: answers},
	})
}

func (it *integration) getAttempt(t *testing.T, token string, attemptID uuid.UUID) (generated.Attempt, []byte) {
	t.Helper()
	result := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: attemptPath(attemptID), token: token})
	return decode[generated.Attempt](t, result), result.body
}

// hiddenFields would tell a student the answers, or how theirs were graded.
var hiddenFields = []string{
	"answer_key", "correct_option_id", "correct_option_ids", "correct_answer", "accepted_answers",
	"case_sensitive", "scoring", "rubric", "is_correct", "points_awarded", "feedback", `"score"`,
}

func assertHidden(t *testing.T, body []byte) {
	t.Helper()
	for _, field := range hiddenFields {
		if strings.Contains(string(body), field) {
			t.Errorf("%s reaches the student: %s", field, body)
		}
	}
}

// gradedEvent waits for the quiz.graded event of an attempt. Events of other
// attempts, which a sweep may close too, are skipped.
func gradedEvent(t *testing.T, events <-chan eventbus.Event, attemptID uuid.UUID) quiz.QuizGraded {
	t.Helper()
	for {
		event, ok := nextEvent(t, events).(quiz.QuizGraded)
		if ok && event.AttemptID == attemptID {
			return event
		}
	}
}

// backdate moves the deadline of an attempt into the past, as if its time had
// run out ago ago.
func (it *integration) backdate(t *testing.T, attemptID uuid.UUID, ago time.Duration) time.Time {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond)
	_, err := it.pool.Exec(t.Context(),
		"UPDATE quiz_attempts SET started_at = $2, deadline_at = $3 WHERE id = $1",
		attemptID, now.Add(-time.Hour), now.Add(-ago))
	if err != nil {
		t.Fatalf("backdate attempt: %v", err)
	}
	return now.Add(-ago)
}

// ---- the exam socket ----

// openExam connects to the live exam of an attempt the way a browser does: with
// a ticket offered as a subprotocol.
func (it *integration) openExam(t *testing.T, token string, attemptID uuid.UUID) *websocket.Conn {
	t.Helper()
	ticket := decode[generated.RealtimeTicket](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: attemptPath(attemptID, "ws-ticket"), token: token,
	}))
	if ticket.Path != quiz.SocketPath(attemptID) || len(ticket.Subprotocols) != 2 ||
		ticket.Subprotocols[1] != realtime.TicketSubprotocolPrefix+ticket.Ticket ||
		time.Until(ticket.ExpiresAt) > realtime.TicketTTL {
		t.Fatalf("ticket = %+v", ticket)
	}
	conn, status, err := it.dialExam(t, ticket.Path, http.Header{"Origin": {frontendOrigin}}, ticket.Subprotocols...)
	if err != nil {
		t.Fatalf("dial = %d, %v", status, err)
	}
	if conn.Subprotocol() != realtime.Subprotocol {
		t.Errorf("subprotocol = %q", conn.Subprotocol())
	}
	connected := payloadOf[realtime.ConnectedPayload](t, expectFrame(t, conn, realtime.TypeConnected))
	want := []string{realtime.AttemptRoom(attemptID)}
	if len(connected.Rooms) != 2 || !slices.Contains(connected.Rooms, want[0]) {
		t.Errorf("rooms = %v", connected.Rooms)
	}
	// Reusing a ticket fails.
	if _, status, err = it.dialExam(t, ticket.Path, http.Header{"Origin": {frontendOrigin}}, ticket.Subprotocols...); err == nil ||
		status != http.StatusUnauthorized {
		t.Errorf("second use of a ticket = %d, %v", status, err)
	}
	return conn
}

// dialExam returns the HTTP status of the handshake, or 0 without a response.
func (it *integration) dialExam(t *testing.T, path string, header http.Header, protocols ...string) (*websocket.Conn, int, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	target := "ws" + strings.TrimPrefix(it.server.URL, "http") + path
	conn, response, err := websocket.Dial(ctx, target, &websocket.DialOptions{HTTPHeader: header, Subprotocols: protocols})
	status := 0
	if response != nil {
		status = response.StatusCode
		if response.Body != nil {
			if closeErr := response.Body.Close(); closeErr != nil {
				t.Logf("close body: %v", closeErr)
			}
		}
	}
	if err == nil {
		t.Cleanup(func() {
			if closeErr := conn.CloseNow(); closeErr != nil {
				t.Logf("close exam socket: %v", closeErr)
			}
		})
	}
	return conn, status, err
}

// expectFrame reads until a message of typ, skipping timer syncs.
func expectFrame(t *testing.T, conn *websocket.Conn, typ realtime.MessageType) realtime.Message {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatalf("waiting for %s: %v", typ, err)
		}
		var msg realtime.Message
		if err = json.Unmarshal(data, &msg); err != nil {
			t.Fatalf("decode %s: %v", data, err)
		}
		if msg.Type == typ {
			return msg
		}
		if msg.Type != realtime.TypeTimerSync {
			t.Fatalf("got %s %s, want %s", msg.Type, msg.Payload, typ)
		}
	}
}

func payloadOf[T any](t *testing.T, msg realtime.Message) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(msg.Payload, &value); err != nil {
		t.Fatalf("decode %s payload %s: %v", msg.Type, msg.Payload, err)
	}
	return value
}

func sendFrame(t *testing.T, conn *websocket.Conn, msg any) {
	t.Helper()
	raw, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("encode frame: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err = conn.Write(ctx, websocket.MessageText, raw); err != nil {
		t.Fatalf("send frame: %v", err)
	}
}

// autosave sends an answer over the socket and returns the acknowledgement.
func autosave(t *testing.T, conn *websocket.Conn, attemptID uuid.UUID, answer generated.AnswerInput) realtime.AutosaveAckPayload {
	t.Helper()
	sendFrame(t, conn, map[string]any{"type": realtime.TypeAutosave, "room": realtime.AttemptRoom(attemptID), "payload": answer})
	return payloadOf[realtime.AutosaveAckPayload](t, expectFrame(t, conn, realtime.TypeAutosaveAck))
}

// ---- tests ----

func TestIntegrationQuestionBank(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	bank := coursePath(c.course.Id, "questions")

	tags := []string{" Algebra ", "algebra", "Week-1"}
	created := it.newQuestion(t, c.teacher.token, c.course.Id, generated.CreateQuestionRequest{
		Kind: generated.QuestionKindMcq, Prompt: "2 + 2 = ?", Tags: &tags,
		Payload: generated.QuestionPayload{Options: choices("a", "b"), CorrectOptionId: refOf("b")},
	})
	if created.Id.Version() != 7 || created.DefaultPoints != 1 || !slices.Equal(created.Tags, []string{"algebra", "week-1"}) ||
		created.CreatedBy != c.teacher.ID || created.CourseId != c.course.Id || *created.Payload.CorrectOptionId != "b" {
		t.Fatalf("question = %+v", created)
	}
	partial := generated.MultiSelectScoringPartial
	for _, request := range []generated.CreateQuestionRequest{
		{Kind: generated.QuestionKindMultiSelect, Prompt: "Primes?", Payload: generated.QuestionPayload{
			Options: choices("a", "b", "c"), CorrectOptionIds: &[]string{"a", "c"}, Scoring: &partial,
		}},
		trueFalse("1000 apples are a lot?", true),
		{Kind: generated.QuestionKindShortAnswer, Prompt: "Capital of Indonesia?", Payload: generated.QuestionPayload{
			AcceptedAnswers: &[]string{"Jakarta"},
		}},
		{Kind: generated.QuestionKindEssay, Prompt: "Why give 100% of your effort?", Payload: generated.QuestionPayload{
			Guidance: refOf("Two paragraphs"), Rubric: refOf("Clarity"),
		}},
	} {
		it.newQuestion(t, c.teacher.token, c.course.Id, request)
	}

	// The bank is for those who author quizzes.
	for token, status := range map[string]int{
		"": http.StatusUnauthorized, c.student.token: http.StatusForbidden, c.outsider.token: http.StatusForbidden,
	} {
		it.expect(t, status, call{method: http.MethodGet, path: bank, token: token})
		it.expect(t, status, call{method: http.MethodGet, path: questionPath(created.Id), token: token})
		it.expect(t, status, call{method: http.MethodPost, path: bank, token: token, body: trueFalse("x", true)})
	}

	// Payloads are checked against their kind.
	for name, request := range map[string]generated.CreateQuestionRequest{
		"mcq without key": {Kind: generated.QuestionKindMcq, Prompt: "p",
			Payload: generated.QuestionPayload{Options: choices("a", "b")}},
		"true_false with options": {Kind: generated.QuestionKindTrueFalse, Prompt: "p",
			Payload: generated.QuestionPayload{CorrectAnswer: refOf(true), Options: &[]generated.QuestionOption{}}},
		"short_answer without answers": {Kind: generated.QuestionKindShortAnswer, Prompt: "p",
			Payload: generated.QuestionPayload{AcceptedAnswers: &[]string{}}},
		"unknown kind": {Kind: "matching", Prompt: "p"},
		"blank prompt": trueFalse(" ", true),
	} {
		result := it.expect(t, http.StatusBadRequest, call{method: http.MethodPost, path: bank, token: c.teacher.token, body: request})
		if problem := decode[generated.ProblemDetail](t, result); problem.Code != "validation_failed" || problem.Details == nil {
			t.Errorf("%s: problem = %+v", name, problem)
		}
	}

	list := func(query url.Values) generated.QuestionList {
		t.Helper()
		return decode[generated.QuestionList](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: bank + "?" + query.Encode(), token: c.teacher.token,
		}))
	}
	all := list(nil)
	if all.Total != 5 || len(all.Items) != 5 || all.Items[4].Id != created.Id || all.Limit != 20 {
		t.Fatalf("bank = %+v", all)
	}
	if got := list(url.Values{"kind": {"mcq"}}); got.Total != 1 || got.Items[0].Id != created.Id {
		t.Errorf("kind filter = %+v", got)
	}
	if got := list(url.Values{"tag": {"ALGEBRA"}}); got.Total != 1 || got.Items[0].Id != created.Id {
		t.Errorf("tag filter = %+v", got)
	}
	// % is searched for, not a wildcard that would also find "1000 apples".
	if got := list(url.Values{"search": {"100%"}}); got.Total != 1 || got.Items[0].Kind != generated.QuestionKindEssay {
		t.Errorf("search = %+v", got)
	}
	if got := list(url.Values{"limit": {"2"}, "offset": {"4"}}); got.Total != 5 || len(got.Items) != 1 {
		t.Errorf("page = %+v", got)
	}
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: bank + "?limit=500", token: c.teacher.token})
	it.expect(t, http.StatusBadRequest, call{method: http.MethodGet, path: bank + "?limit=501", token: c.teacher.token})

	// A new payload replaces the old one; the kind stays.
	updated := decode[generated.Question](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: questionPath(created.Id), token: c.teacher.token,
		body: generated.UpdateQuestionRequest{
			Prompt: refOf("2 + 3 = ?"), DefaultPoints: refOf(2.5),
			Payload: &generated.QuestionPayload{Options: choices("a", "b", "c"), CorrectOptionId: refOf("c")},
		},
	}))
	if updated.Prompt != "2 + 3 = ?" || updated.DefaultPoints != 2.5 || *updated.Payload.CorrectOptionId != "c" ||
		len(*updated.Payload.Options) != 3 || !slices.Equal(updated.Tags, created.Tags) {
		t.Errorf("updated = %+v", updated)
	}
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPatch, path: questionPath(created.Id), token: c.teacher.token,
		body: generated.UpdateQuestionRequest{Payload: &generated.QuestionPayload{CorrectAnswer: refOf(true)}},
	})

	// The bank of another course is out of reach, and so are its questions for
	// quizzes of this one.
	other := it.course(t, c.admin.token, newCourseRequest(c.category.Id))
	it.cleanupExec(t, other.Id, "DELETE FROM courses WHERE id = $1")
	foreign := it.newQuestion(t, c.admin.token, other.Id, trueFalse("Elsewhere?", true))
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: questionPath(foreign.Id), token: c.teacher.token})
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodGet, path: coursePath(other.Id, "questions"), token: c.teacher.token,
	})

	exam := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Bank quiz"})
	it.setQuestions(t, c.teacher.token, exam.Id, http.StatusBadRequest, entry{id: foreign.Id})
	it.setQuestions(t, c.teacher.token, exam.Id, http.StatusBadRequest, entry{id: created.Id}, entry{id: created.Id})
	it.setQuestions(t, c.teacher.token, exam.Id, http.StatusBadRequest, entry{id: created.Id, points: refOf(0.001)})
	set := decode[generated.QuizDetail](t, it.setQuestions(t, c.teacher.token, exam.Id, http.StatusOK,
		entry{id: created.Id}, entry{id: all.Items[0].Id, points: refOf(3.0)}))
	if set.QuestionCount != 2 || set.TotalPoints != 5.5 || set.Questions == nil || len(*set.Questions) != 2 ||
		(*set.Questions)[0].Points != 2.5 || (*set.Questions)[1].Position != 1 {
		t.Errorf("quiz = %+v", set)
	}

	// Deleting.
	spare := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("Spare?", false))
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: questionPath(spare.Id), token: c.teacher.token})
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: questionPath(spare.Id), token: c.teacher.token})
	it.expect(t, http.StatusNotFound, call{method: http.MethodDelete, path: questionPath(spare.Id), token: c.teacher.token})
	it.setQuestions(t, c.teacher.token, exam.Id, http.StatusBadRequest, entry{id: spare.Id})
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodDelete, path: questionPath(created.Id), token: c.teacher.token,
	}), quiz.CodeQuestionInUse)
	// Once the quiz is gone, so may its questions be.
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: activityPath(exam.Id), token: c.teacher.token})
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: questionPath(created.Id), token: c.teacher.token})

	// A question removed under a quiz's list, as by a concurrent transaction, is
	// only found missing at commit, and reported as a conflict.
	later := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Commit check"})
	repository := quiz.NewRepository(it.pool, NewQuizActivityWriter(it.activities))
	err := repository.InTx(t.Context(), func(q quiz.Querier) error {
		return q.ReplaceQuizQuestions(t.Context(), later.Id, []quiz.QuizQuestion{{QuestionID: uuid.New(), Points: 1}})
	})
	var conflict *apperr.ConflictError
	if !errors.As(err, &conflict) || conflict.Code != quiz.CodeQuestionRemoved {
		t.Errorf("commit error = %v", err)
	}
	if got := decode[generated.QuizDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: quizPath(later.Id), token: c.teacher.token,
	})); got.QuestionCount != 0 {
		t.Errorf("rolled back list = %+v", got)
	}
}

func TestIntegrationQuizObjectiveAttempt(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	graded := it.events(quiz.EventQuizGraded)

	partial := generated.MultiSelectScoringPartial
	mcq := it.newQuestion(t, c.teacher.token, c.course.Id, generated.CreateQuestionRequest{
		Kind: generated.QuestionKindMcq, Prompt: "Pick B", DefaultPoints: refOf(2.0),
		Payload: generated.QuestionPayload{Options: choices("a", "b", "c"), CorrectOptionId: refOf("b")},
	})
	multi := it.newQuestion(t, c.teacher.token, c.course.Id, generated.CreateQuestionRequest{
		Kind: generated.QuestionKindMultiSelect, Prompt: "Pick A, B and C", DefaultPoints: refOf(2.0),
		Payload: generated.QuestionPayload{
			Options: choices("a", "b", "c", "d"), CorrectOptionIds: &[]string{"a", "b", "c"}, Scoring: &partial,
		},
	})
	truth := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("The sky is green?", true))
	capital := it.newQuestion(t, c.teacher.token, c.course.Id, generated.CreateQuestionRequest{
		Kind: generated.QuestionKindShortAnswer, Prompt: "Capital of Indonesia?",
		Payload: generated.QuestionPayload{AcceptedAnswers: &[]string{"Jakarta"}},
	})

	request := generated.CreateQuizRequest{
		Title: "Quiz 1", TimeLimitSeconds: refOf(600), MaxAttempts: refOf(2), ShuffleOptions: refOf(true),
		ShowResultsMode: refOf(generated.ShowResultsImmediately),
	}
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: coursePath(c.course.Id, "sections", c.week.Id.String(), "quizzes"),
		token: c.student.token, body: request,
	})
	created := it.newQuiz(t, c, request)
	if created.Id.Version() != 7 || created.MaxScore != 100 || created.MaxAttempts != 2 || *created.TimeLimitSeconds != 600 ||
		created.ShowResultsMode != generated.ShowResultsImmediately || len(created.MyAttempts) != 0 {
		t.Fatalf("quiz = %+v", created)
	}
	wantCode(t, it.startAttempt(t, c.student.token, created.Id, http.StatusConflict), quiz.CodeQuizEmpty)
	it.setQuestions(t, c.teacher.token, created.Id, http.StatusOK,
		entry{id: mcq.Id}, entry{id: multi.Id}, entry{id: truth.Id}, entry{id: capital.Id})

	// Students see the quiz, not its questions.
	studentView := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: quizPath(created.Id), token: c.student.token})
	if detail := decode[generated.QuizDetail](t, studentView); detail.Questions != nil || detail.QuestionCount != 4 ||
		detail.TotalPoints != 6 {
		t.Errorf("student's quiz = %+v", detail)
	}
	assertHidden(t, studentView.body)

	// Starting.
	it.startAttempt(t, c.outsider.token, created.Id, http.StatusForbidden)
	it.startAttempt(t, c.teacher.token, created.Id, http.StatusForbidden)
	before := time.Now()
	started := it.startAttempt(t, c.student.token, created.Id, http.StatusCreated)
	attempt := decode[generated.Attempt](t, started)
	assertHidden(t, started.body)
	if attempt.Status != generated.AttemptInProgress || attempt.AttemptNumber != 1 || len(attempt.Questions) != 4 ||
		attempt.DeadlineAt == nil || attempt.DeadlineAt.Before(before.Add(599*time.Second)) ||
		attempt.RemainingMs == nil || *attempt.RemainingMs <= 590_000 || attempt.ResultsVisible || attempt.User != nil {
		t.Fatalf("attempt = %+v", attempt)
	}
	if options := attempt.Questions[0].Options; options == nil || len(*options) != 3 {
		t.Errorf("mcq options = %v", options)
	}
	resumed := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, created.Id, http.StatusOK))
	if resumed.Id != attempt.Id || !resumed.DeadlineAt.Equal(*attempt.DeadlineAt) ||
		!slices.EqualFunc(resumed.Questions, attempt.Questions, func(a, b generated.AttemptQuestion) bool {
			return a.QuestionId == b.QuestionId && slices.Equal(valueOf(a.Options), valueOf(b.Options))
		}) {
		t.Errorf("resumed = %+v, want the frozen attempt %+v", resumed, attempt)
	}
	wantCode(t, it.setQuestions(t, c.teacher.token, created.Id, http.StatusConflict, entry{id: mcq.Id}),
		quiz.CodeQuizHasAttempts)

	// Autosave over HTTP is idempotent: a replayed or older seq changes nothing.
	saved := func(result reply) generated.SavedResponse {
		t.Helper()
		got := decode[generated.SaveResponsesResult](t, result)
		if len(got.Saved) != 1 || got.ServerTime.IsZero() {
			t.Fatalf("saved = %+v", got)
		}
		return got.Saved[0]
	}
	pick := func(id string) generated.AnswerPayload { return generated.AnswerPayload{OptionId: &id} }
	for _, step := range []struct {
		seq     int64
		answer  string
		applied bool
		stored  int64
	}{{1, "a", true, 1}, {1, "a", false, 1}, {3, "b", true, 3}, {2, "c", false, 3}} {
		got := saved(it.save(t, c.student.token, attempt.Id, http.StatusOK, answerTo(mcq.Id, step.seq, pick(step.answer))))
		if got.QuestionId != mcq.Id || got.Applied != step.applied || got.Seq != step.stored {
			t.Errorf("save seq %d = %+v", step.seq, got)
		}
	}
	it.save(t, c.student.token, attempt.Id, http.StatusOK,
		answerTo(truth.Id, 1, generated.AnswerPayload{Value: refOf(false)}),
		answerTo(capital.Id, 1, generated.AnswerPayload{Text: refOf("  jakarta ")}))
	for name, answer := range map[string]generated.AnswerInput{
		"unknown option":        answerTo(mcq.Id, 9, pick("z")),
		"wrong shape":           answerTo(truth.Id, 9, generated.AnswerPayload{Text: refOf("true")}),
		"foreign question":      answerTo(uuid.New(), 1, generated.AnswerPayload{}),
		"seq below 1":           answerTo(mcq.Id, 0, pick("b")),
		"too long short_answer": answerTo(capital.Id, 9, generated.AnswerPayload{Text: refOf(strings.Repeat("x", 501))}),
	} {
		if result, err := it.send(t.Context(), call{
			method: http.MethodPut, path: attemptPath(attempt.Id, "responses"), token: c.student.token,
			body: generated.SaveResponsesRequest{Responses: []generated.AnswerInput{answer}},
		}); err != nil || result.status != http.StatusBadRequest {
			t.Errorf("%s = %d %s, %v", name, result.status, result.body, err)
		}
	}
	it.save(t, c.teacher.token, attempt.Id, http.StatusForbidden, answerTo(mcq.Id, 10, pick("a")))
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodGet, path: attemptPath(attempt.Id), token: c.outsider.token,
	})

	// Over the WebSocket, with the same rules.
	socket := it.openExam(t, c.student.token, attempt.Id)
	choose := func(ids ...string) generated.AnswerPayload { return generated.AnswerPayload{OptionIds: &ids} }
	for _, step := range []struct {
		seq    int64
		answer []string
		stored int64
	}{{1, []string{"a"}, 1}, {2, []string{"b", "a"}, 2}, {1, []string{"d"}, 2}} {
		ack := autosave(t, socket, attempt.Id, answerTo(multi.Id, step.seq, choose(step.answer...)))
		if ack.QuestionID != multi.Id || ack.Seq != step.stored || ack.SavedAt.IsZero() {
			t.Errorf("ack of seq %d = %+v", step.seq, ack)
		}
	}
	sendFrame(t, socket, map[string]any{"type": realtime.TypeAutosave, "payload": answerTo(multi.Id, 5, choose("z"))})
	if refused := payloadOf[realtime.ErrorPayload](t, expectFrame(t, socket, realtime.TypeError)); refused.Code != quiz.CodeInvalidAnswer {
		t.Errorf("error = %+v", refused)
	}
	// Strangers cannot follow the attempt.
	if _, status, err := it.dialExam(t, quiz.SocketPath(attempt.Id), http.Header{"Authorization": {"Bearer " + c.outsider.token}}); err == nil ||
		status != http.StatusForbidden {
		t.Errorf("outsider's socket = %d, %v", status, err)
	}

	current, _ := it.getAttempt(t, c.student.token, attempt.Id)
	stored := map[uuid.UUID]generated.AttemptResponse{}
	for _, response := range current.Responses {
		stored[response.QuestionId] = response
	}
	if got := stored[mcq.Id]; got.Seq != 3 || *got.AnswerPayload.OptionId != "b" {
		t.Errorf("mcq response = %+v", got)
	}
	if got := stored[multi.Id]; got.Seq != 2 || !slices.Equal(*got.AnswerPayload.OptionIds, []string{"a", "b"}) {
		t.Errorf("multi_select response = %+v", got)
	}

	// Submitting grades at once; the student's other tabs are told.
	submitted := decode[generated.Attempt](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: attemptPath(attempt.Id, "submit"), token: c.student.token,
	}))
	// mcq 2 + partial 2 × 2/3 = 1.33 + true_false 0 + short_answer 1 = 4.33 of 6.
	if submitted.Status != generated.AttemptGraded || submitted.Score == nil || *submitted.Score != 72.17 ||
		*submitted.SubmitReason != generated.SubmitReasonStudent || !submitted.ResultsVisible ||
		submitted.RemainingMs != nil || submitted.SubmittedAt == nil {
		t.Fatalf("submitted = %+v", submitted)
	}
	for _, question := range submitted.Questions {
		if question.AnswerKey == nil || question.AnswerKey.Rubric != nil {
			t.Errorf("answer key of %s = %+v", question.QuestionId, question.AnswerKey)
		}
	}
	for _, response := range submitted.Responses {
		if response.PointsAwarded == nil || response.IsCorrect == nil || response.GradedAt == nil {
			t.Errorf("response = %+v", response)
		}
	}
	signal := payloadOf[realtime.ForceSubmitPayload](t, expectFrame(t, socket, realtime.TypeForceSubmit))
	if signal.AttemptID != attempt.Id || signal.Reason != realtime.ReasonSubmitted {
		t.Errorf("force submit = %+v", signal)
	}
	event := gradedEvent(t, graded, attempt.Id)
	if event.Score != 72.17 || event.MaxScore != 100 || event.UserID != c.student.ID || event.CourseID != c.course.Id ||
		event.ActivityID != created.Id || event.Title != "Quiz 1" || event.GradedBy != nil {
		t.Errorf("event = %+v", event)
	}

	// Submitting again changes nothing; answering is over.
	again := decode[generated.Attempt](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: attemptPath(attempt.Id, "submit"), token: c.student.token,
	}))
	if !again.SubmittedAt.Equal(*submitted.SubmittedAt) || *again.Score != 72.17 {
		t.Errorf("second submit = %+v", again)
	}
	assertNoEvent(t, graded)
	wantCode(t, it.save(t, c.student.token, attempt.Id, http.StatusConflict, answerTo(mcq.Id, 20, pick("a"))),
		quiz.CodeAttemptClosed)
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPost, path: attemptPath(attempt.Id, "ws-ticket"), token: c.student.token,
	}), quiz.CodeAttemptClosed)

	// The quiz lists the attempt with its score; staff see who took it.
	mine := decode[generated.QuizDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: quizPath(created.Id), token: c.student.token,
	}))
	if len(mine.MyAttempts) != 1 || *mine.MyAttempts[0].Score != 72.17 {
		t.Errorf("my attempts = %+v", mine.MyAttempts)
	}
	staffView, _ := it.getAttempt(t, c.teacher.token, attempt.Id)
	if staffView.User == nil || staffView.User.Id != c.student.ID || staffView.Score == nil {
		t.Errorf("teacher's view = %+v", staffView)
	}

	// The second of two attempts starts afresh; a third is refused.
	second := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, created.Id, http.StatusCreated))
	if second.AttemptNumber != 2 || second.Id == attempt.Id || len(second.Responses) != 0 {
		t.Errorf("second attempt = %+v", second)
	}
	it.expect(t, http.StatusOK, call{method: http.MethodPost, path: attemptPath(second.Id, "submit"), token: c.student.token})
	wantCode(t, it.startAttempt(t, c.student.token, created.Id, http.StatusConflict), quiz.CodeNoAttemptsLeft)
}

func TestIntegrationQuizEssayGrading(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	graded := it.events(quiz.EventQuizGraded)

	mcq := it.newQuestion(t, c.teacher.token, c.course.Id, generated.CreateQuestionRequest{
		Kind: generated.QuestionKindMcq, Prompt: "Pick A",
		Payload: generated.QuestionPayload{Options: choices("a", "b"), CorrectOptionId: refOf("a")},
	})
	essay := func(prompt string) generated.Question {
		return it.newQuestion(t, c.teacher.token, c.course.Id, generated.CreateQuestionRequest{
			Kind: generated.QuestionKindEssay, Prompt: prompt,
			Payload: generated.QuestionPayload{Guidance: refOf("Be concise"), Rubric: refOf("Secret rubric")},
		})
	}
	answered, skipped := essay("Explain"), essay("Explain more")
	closeAt := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	created := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Essays", CloseAt: &closeAt})
	if created.ShowResultsMode != generated.ShowResultsAfterClose {
		t.Fatalf("show_results_mode = %s", created.ShowResultsMode)
	}
	it.setQuestions(t, c.teacher.token, created.Id, http.StatusOK,
		entry{id: mcq.Id}, entry{id: answered.Id, points: refOf(4.0)}, entry{id: skipped.Id, points: refOf(5.0)})

	attempt := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, created.Id, http.StatusCreated))
	if attempt.DeadlineAt == nil || !attempt.DeadlineAt.Equal(closeAt) {
		t.Errorf("deadline = %v, want close_at %s", attempt.DeadlineAt, closeAt)
	}
	for _, question := range attempt.Questions {
		if question.Kind == generated.QuestionKindEssay && (question.Guidance == nil || *question.Guidance != "Be concise") {
			t.Errorf("guidance = %v", question.Guidance)
		}
	}
	it.save(t, c.student.token, attempt.Id, http.StatusOK,
		answerTo(mcq.Id, 1, generated.AnswerPayload{OptionId: refOf("a")}),
		answerTo(answered.Id, 1, generated.AnswerPayload{Text: refOf("Because.")}))

	grade := func(token string, questionID uuid.UUID, points float64, status int) reply {
		t.Helper()
		return it.expect(t, status, call{
			method: http.MethodPut, path: attemptPath(attempt.Id, "responses", questionID.String(), "grade"), token: token,
			body: generated.GradeResponseRequest{PointsAwarded: &points, Feedback: refOf("Good start")},
		})
	}
	wantCode(t, grade(c.teacher.token, answered.Id, 3, http.StatusConflict), quiz.CodeAttemptNotSubmitted)

	// An answered essay waits for a grader, so the attempt is not graded yet.
	submitted := it.expect(t, http.StatusOK, call{method: http.MethodPost, path: attemptPath(attempt.Id, "submit"), token: c.student.token})
	if got := decode[generated.Attempt](t, submitted); got.Status != generated.AttemptGrading || got.Score != nil || got.ResultsVisible {
		t.Fatalf("submitted = %+v", got)
	}
	assertHidden(t, submitted.body)
	assertNoEvent(t, graded)

	waiting := decode[generated.AttemptList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: quizPath(created.Id, "attempts") + "?status=grading", token: c.teacher.token,
	}))
	if waiting.Total != 1 || waiting.Items[0].Id != attempt.Id || waiting.Items[0].User == nil ||
		waiting.Items[0].User.Id != c.student.ID {
		t.Fatalf("attempts to grade = %+v", waiting)
	}
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: quizPath(created.Id, "attempts"), token: c.student.token})
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodGet, path: quizPath(created.Id, "attempts") + "?status=lost", token: c.teacher.token,
	})

	// Only essays are graded by hand, within their points.
	grade(c.student.token, answered.Id, 3, http.StatusForbidden)
	grade(c.teacher.token, mcq.Id, 1, http.StatusBadRequest)
	grade(c.teacher.token, answered.Id, 4.01, http.StatusBadRequest)
	grade(c.teacher.token, answered.Id, -1, http.StatusBadRequest)
	grade(c.teacher.token, uuid.New(), 1, http.StatusNotFound)

	// The unanswered essay already scored 0, so this grade completes the attempt:
	// (mcq 1 + essay 3.5 + 0) of 10 points.
	result := decode[generated.Attempt](t, grade(c.teacher.token, answered.Id, 3.5, http.StatusOK))
	if result.Status != generated.AttemptGraded || result.Score == nil || *result.Score != 45 || result.User == nil {
		t.Fatalf("graded = %+v", result)
	}
	for _, response := range result.Responses {
		if response.QuestionId == answered.Id && (response.GradedBy == nil || *response.GradedBy != c.teacher.ID ||
			*response.PointsAwarded != 3.5 || *response.Feedback != "Good start") {
			t.Errorf("graded response = %+v", response)
		}
		if response.QuestionId == skipped.Id && (*response.PointsAwarded != 0 || response.IsCorrect != nil || response.GradedBy != nil) {
			t.Errorf("unanswered essay = %+v", response)
		}
	}
	event := gradedEvent(t, graded, attempt.Id)
	if event.Score != 45 || event.MaxScore != 100 || event.GradedBy == nil || *event.GradedBy != c.teacher.ID {
		t.Errorf("event = %+v", event)
	}
	// A regrade is published again.
	if regraded := decode[generated.Attempt](t, grade(c.teacher.token, answered.Id, 4, http.StatusOK)); *regraded.Score != 50 {
		t.Errorf("regraded score = %v", *regraded.Score)
	}
	if event = gradedEvent(t, graded, attempt.Id); event.Score != 50 {
		t.Errorf("regrade event = %+v", event)
	}

	// Until the quiz closes, the student sees neither score nor grades nor keys.
	studentView, body := it.getAttempt(t, c.student.token, attempt.Id)
	if studentView.Status != generated.AttemptGraded || studentView.ResultsVisible {
		t.Errorf("student's view = %+v", studentView)
	}
	assertHidden(t, body)
	mine := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: quizPath(created.Id), token: c.student.token})
	if detail := decode[generated.QuizDetail](t, mine); len(detail.MyAttempts) != 1 || detail.MyAttempts[0].Score != nil {
		t.Errorf("my attempts = %+v", detail.MyAttempts)
	}
	// Staff see the rubric.
	if staffView, _ := it.getAttempt(t, c.teacher.token, attempt.Id); !slices.ContainsFunc(staffView.Questions,
		func(q generated.AttemptQuestion) bool { return q.AnswerKey != nil && q.AnswerKey.Rubric != nil }) {
		t.Errorf("teacher's view lacks the rubric: %+v", staffView.Questions)
	}
}

func TestIntegrationQuizForceSubmit(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	graded := it.events(quiz.EventQuizGraded)

	question := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("True?", true))
	created := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Proctored"})
	it.setQuestions(t, c.teacher.token, created.Id, http.StatusOK, entry{id: question.Id})
	attempt := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, created.Id, http.StatusCreated))
	if attempt.DeadlineAt != nil || attempt.RemainingMs != nil {
		t.Errorf("untimed attempt = %+v", attempt)
	}
	it.save(t, c.student.token, attempt.Id, http.StatusOK, answerTo(question.Id, 1, generated.AnswerPayload{Value: refOf(true)}))

	student := it.openExam(t, c.student.token, attempt.Id)
	// A grader may watch the attempt too.
	proctor := it.openExam(t, c.teacher.token, attempt.Id)

	forcePath := quizPath(created.Id, "force-submit")
	it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: forcePath, token: c.student.token})
	none := decode[generated.ForceSubmitResult](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: forcePath, token: c.teacher.token,
		body: generated.ForceSubmitRequest{AttemptIds: &[]uuid.UUID{uuid.New()}},
	}))
	if len(none.AttemptIds) != 0 {
		t.Errorf("closed = %v", none.AttemptIds)
	}

	closed := decode[generated.ForceSubmitResult](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: forcePath, token: c.teacher.token,
	}))
	if !slices.Equal(closed.AttemptIds, []uuid.UUID{attempt.Id}) {
		t.Fatalf("closed = %v", closed.AttemptIds)
	}
	// Stored first, then signalled.
	for _, conn := range []*websocket.Conn{student, proctor} {
		signal := payloadOf[realtime.ForceSubmitPayload](t, expectFrame(t, conn, realtime.TypeForceSubmit))
		if signal.AttemptID != attempt.Id || signal.Reason != realtime.ReasonInstructor {
			t.Errorf("force submit = %+v", signal)
		}
	}
	ended, _ := it.getAttempt(t, c.teacher.token, attempt.Id)
	if ended.Status != generated.AttemptGraded || *ended.SubmitReason != generated.SubmitReasonInstructor || *ended.Score != 100 {
		t.Errorf("attempt = %+v", ended)
	}
	if event := gradedEvent(t, graded, attempt.Id); event.Score != 100 || event.GradedBy != nil {
		t.Errorf("event = %+v", event)
	}

	again := decode[generated.ForceSubmitResult](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: forcePath, token: c.teacher.token,
	}))
	if len(again.AttemptIds) != 0 {
		t.Errorf("closed twice: %v", again.AttemptIds)
	}
	wantCode(t, it.save(t, c.student.token, attempt.Id, http.StatusConflict,
		answerTo(question.Id, 2, generated.AnswerPayload{Value: refOf(false)})), quiz.CodeAttemptClosed)
}

// The sweeper closes attempts nobody submits. It runs alone, because a sweep
// closes the expired attempts of every test.
func TestIntegrationQuizExpiry(t *testing.T) {
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	graded := it.events(quiz.EventQuizGraded)
	question := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("True?", true))
	newExam := func(title string) uuid.UUID {
		created := it.newQuiz(t, c, generated.CreateQuizRequest{
			Title: title, TimeLimitSeconds: refOf(600), ShowResultsMode: refOf(generated.ShowResultsImmediately),
		})
		it.setQuestions(t, c.teacher.token, created.Id, http.StatusOK, entry{id: question.Id})
		return created.Id
	}
	startOf := func(quizID uuid.UUID) uuid.UUID {
		return decode[generated.Attempt](t, it.startAttempt(t, c.student.token, quizID, http.StatusCreated)).Id
	}
	right := generated.AnswerPayload{Value: refOf(true)}

	// Answers already on their way are accepted within the grace period.
	first := newExam("Grace")
	attemptID := startOf(first)
	it.backdate(t, attemptID, time.Second)
	it.save(t, c.student.token, attemptID, http.StatusOK, answerTo(question.Id, 1, right))
	deadline := it.backdate(t, attemptID, quiz.Grace+2*time.Second)
	wantCode(t, it.save(t, c.student.token, attemptID, http.StatusConflict, answerTo(question.Id, 2, right)),
		quiz.CodeAttemptClosed)
	// Starting again closes the expired attempt, even though no new one may start.
	wantCode(t, it.startAttempt(t, c.student.token, first, http.StatusConflict), quiz.CodeNoAttemptsLeft)
	expired, _ := it.getAttempt(t, c.student.token, attemptID)
	if expired.Status != generated.AttemptGraded || *expired.SubmitReason != generated.SubmitReasonTimeExpired ||
		!expired.SubmittedAt.Equal(deadline) || *expired.Score != 100 {
		t.Errorf("expired attempt = %+v, want ended at %s", expired, deadline)
	}
	gradedEvent(t, graded, attemptID)

	// The sweeper closes the attempt of a student who went away.
	offline := startOf(newExam("Offline"))
	it.backdate(t, offline, time.Minute)
	// An attempt the sweeper failed to close a moment ago is left alone.
	if _, err := it.quizzes.CloseExpiredAttempts(t.Context(), []uuid.UUID{offline}); err != nil {
		t.Fatalf("CloseExpiredAttempts skipping it: %v", err)
	}
	if skipped, _ := it.getAttempt(t, c.teacher.token, offline); skipped.Status != generated.AttemptInProgress {
		t.Fatalf("skipped attempt = %+v, want it still open", skipped)
	}
	if result, err := it.quizzes.CloseExpiredAttempts(t.Context(), nil); err != nil || result.Closed < 1 {
		t.Fatalf("CloseExpiredAttempts = %+v, %v", result, err)
	}
	swept, _ := it.getAttempt(t, c.teacher.token, offline)
	if swept.Status != generated.AttemptGraded || *swept.SubmitReason != generated.SubmitReasonTimeExpired || *swept.Score != 0 {
		t.Errorf("swept attempt = %+v", swept)
	}
	if event := gradedEvent(t, graded, offline); event.Score != 0 || event.UserID != c.student.ID {
		t.Errorf("event = %+v", event)
	}
	// Within the grace an attempt is left open.
	fresh := startOf(newExam("Fresh"))
	it.backdate(t, fresh, time.Second)
	if _, err := it.quizzes.CloseExpiredAttempts(t.Context(), nil); err != nil {
		t.Fatalf("CloseExpiredAttempts: %v", err)
	}
	if open, _ := it.getAttempt(t, c.student.token, fresh); open.Status != generated.AttemptInProgress {
		t.Errorf("attempt in its grace = %+v", open)
	}

	// The background sweeper does the same, and stops when told to.
	it.backdate(t, fresh, time.Minute)
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		quiz.NewSweeper(it.quizzes, 20*time.Millisecond, slog.New(slog.DiscardHandler)).Run(ctx)
	}()
	deadlineAt := time.Now().Add(5 * time.Second)
	for {
		if got, _ := it.getAttempt(t, c.student.token, fresh); got.Status != generated.AttemptInProgress {
			break
		}
		if time.Now().After(deadlineAt) {
			cancel()
			t.Fatal("the sweeper did not close the attempt")
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the sweeper did not stop")
	}
	gradedEvent(t, graded, fresh)
}
