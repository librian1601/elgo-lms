package api

// Integration tests of the feedback module (M7-01 Wave 2A) on the harness of
// iam_integration_test.go.

import (
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/feedback"
)

func feedbackPath(id uuid.UUID, rest ...string) string {
	return strings.Join(append([]string{"/api/v1/feedback", id.String()}, rest...), "/")
}

// newFeedback creates a survey in the section of c, which is anonymous unless
// body says otherwise.
func (it *integration) newFeedback(t *testing.T, c classroom, body generated.CreateFeedbackRequest) generated.Feedback {
	t.Helper()
	if body.Title == "" {
		body.Title = "Evaluasi Perkuliahan"
	}
	return decode[generated.Feedback](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(c.course.Id, "sections", c.week.Id.String(), "feedback"),
		token: c.teacher.token, body: body,
	}))
}

func (it *integration) feedbackQuestion(t *testing.T, c classroom, activityID uuid.UUID, body generated.FeedbackQuestionInput) generated.FeedbackQuestion {
	t.Helper()
	return decode[generated.FeedbackQuestion](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: feedbackPath(activityID, "questions"), token: c.teacher.token, body: body,
	}))
}

func ratingQuestion(prompt string) generated.FeedbackQuestionInput {
	return generated.FeedbackQuestionInput{Kind: generated.FeedbackQuestionKindRating, Prompt: prompt, Required: refOf(true)}
}

func textQuestion(prompt string) generated.FeedbackQuestionInput {
	return generated.FeedbackQuestionInput{Kind: generated.FeedbackQuestionKindLongText, Prompt: prompt}
}

func choiceQuestion(kind generated.FeedbackQuestionKind, prompt string, labels ...string) generated.FeedbackQuestionInput {
	options := make([]generated.FeedbackOptionInput, len(labels))
	for i, label := range labels {
		options[i] = generated.FeedbackOptionInput{Label: label}
	}
	return generated.FeedbackQuestionInput{Kind: kind, Prompt: prompt, Options: &options}
}

func submitCall(token string, activityID uuid.UUID, anonymous bool, answers ...generated.FeedbackAnswerInput) call {
	return call{
		method: http.MethodPost, path: feedbackPath(activityID, "submissions"), token: token,
		body: generated.SubmitFeedbackRequest{Anonymous: anonymous, Answers: answers},
	}
}

func TestIntegrationFeedbackQuestionsAndPermissions(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)

	create := call{
		method: http.MethodPost, path: coursePath(c.course.Id, "sections", c.week.Id.String(), "feedback"),
		body: generated.CreateFeedbackRequest{Title: "Survei"},
	}
	for token, status := range map[string]int{"": http.StatusUnauthorized, c.student.token: http.StatusForbidden} {
		create.token = token
		it.expect(t, status, create)
	}
	created := it.newFeedback(t, c, generated.CreateFeedbackRequest{})
	id := created.Activity.Id
	if created.Activity.Kind != generated.ActivityKindFeedback || !created.Anonymous || created.AllowMultiple ||
		created.ShowSummaryToStudents || !created.CanManage || created.CanRespond || len(created.Questions) != 0 {
		t.Fatalf("created = %+v", created)
	}

	// A survey that asks nothing takes no responses.
	it.feedbackQuestion(t, c, id, generated.FeedbackQuestionInput{
		Kind: generated.FeedbackQuestionKindLabel, Prompt: "Bagian 1", Required: refOf(true),
	})
	wantCode(t, it.expect(t, http.StatusConflict, submitCall(c.student.token, id, true)), feedback.CodeNoQuestions)

	rating := it.feedbackQuestion(t, c, id, ratingQuestion("Nilai pengajar"))
	single := it.feedbackQuestion(t, c, id, choiceQuestion(generated.FeedbackQuestionKindSingleChoice, "Tempo kelas", "Lambat", "Pas", "Cepat"))
	if rating.RatingMax == nil || *rating.RatingMax != 5 || rating.Position != 1 || single.Position != 2 || len(single.Options) != 3 {
		t.Fatalf("rating = %+v, single = %+v", rating, single)
	}

	// Every operation on the questions is for those who manage the activity.
	for _, denied := range []call{
		{method: http.MethodPatch, path: feedbackPath(id), body: generated.UpdateFeedbackRequest{Title: refOf("x")}},
		{method: http.MethodPost, path: feedbackPath(id, "questions"), body: textQuestion("x")},
		{method: http.MethodPut, path: feedbackPath(id, "questions", rating.Id.String()), body: textQuestion("x")},
		{method: http.MethodDelete, path: feedbackPath(id, "questions", rating.Id.String())},
		{method: http.MethodPut, path: feedbackPath(id, "questions", "reorder"), body: generated.ReorderFeedbackQuestionsRequest{QuestionIds: []uuid.UUID{}}},
		{method: http.MethodGet, path: feedbackPath(id, "submissions")},
		{method: http.MethodGet, path: feedbackPath(id, "summary")},
		{method: http.MethodGet, path: feedbackPath(id, "export")},
	} {
		denied.token = c.student.token
		it.expect(t, http.StatusForbidden, denied)
	}
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: feedbackPath(id), token: c.outsider.token})

	// Options sent with their id are the same options.
	options := []generated.FeedbackOptionInput{{Id: &single.Options[2].Id, Label: "Terlalu cepat"}, {Id: &single.Options[1].Id, Label: "Pas"}}
	updated := decode[generated.FeedbackQuestion](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: feedbackPath(id, "questions", single.Id.String()), token: c.teacher.token,
		body: generated.FeedbackQuestionInput{Kind: single.Kind, Prompt: "Tempo", Options: &options},
	}))
	if updated.Prompt != "Tempo" || len(updated.Options) != 2 || updated.Options[0].Id != single.Options[2].Id || updated.Position != single.Position {
		t.Fatalf("updated = %+v", updated)
	}

	// A new order names every question exactly once.
	survey := decode[generated.Feedback](t, it.expect(t, http.StatusOK, call{method: http.MethodGet, path: feedbackPath(id), token: c.teacher.token}))
	ids := make([]uuid.UUID, len(survey.Questions))
	for i, question := range survey.Questions {
		ids[len(ids)-1-i] = question.Id
	}
	reorder := func(ids ...uuid.UUID) call {
		return call{
			method: http.MethodPut, path: feedbackPath(id, "questions", "reorder"), token: c.teacher.token,
			body: generated.ReorderFeedbackQuestionsRequest{QuestionIds: ids},
		}
	}
	it.expect(t, http.StatusBadRequest, reorder(ids[:2]...))
	it.expect(t, http.StatusBadRequest, reorder(ids[0], ids[0], ids[1]))
	ordered := decode[generated.FeedbackQuestionList](t, it.expect(t, http.StatusOK, reorder(ids...)))
	for i, question := range ordered.Items {
		if question.Id != ids[i] || question.Position != i {
			t.Errorf("question %d = %s at %d, want %s", i, question.Id, question.Position, ids[i])
		}
	}

	// A question belongs to its own survey only.
	other := it.newFeedback(t, c, generated.CreateFeedbackRequest{Title: "Lain"})
	it.expect(t, http.StatusNotFound, call{
		method: http.MethodDelete, path: feedbackPath(other.Activity.Id, "questions", rating.Id.String()), token: c.teacher.token,
	})
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: feedbackPath(id, "questions", single.Id.String()), token: c.teacher.token,
	})

	// Other kinds of activity are no feedback.
	page := it.newGlossary(t, c, generated.CreateGlossaryRequest{})
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: feedbackPath(page.Activity.Id), token: c.teacher.token})
}

func TestIntegrationFeedbackAnonymity(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	classmate := it.enrolStudent(t, c)

	survey := it.newFeedback(t, c, generated.CreateFeedbackRequest{AllowMultiple: refOf(true)})
	id := survey.Activity.Id
	rating := it.feedbackQuestion(t, c, id, ratingQuestion("Nilai"))
	text := it.feedbackQuestion(t, c, id, textQuestion("Saran"))

	events := it.events(feedback.EventResponseSubmitted)
	answer := func(score int, words string) []generated.FeedbackAnswerInput {
		return []generated.FeedbackAnswerInput{{QuestionId: rating.Id, Rating: &score}, {QuestionId: text.Id, Text: &words}}
	}
	submitted := it.expect(t, http.StatusCreated, submitCall(c.student.token, id, true, answer(5, "Mantap")...))
	it.expect(t, http.StatusCreated, submitCall(classmate.token, id, true, answer(2, "Terlalu cepat")...))
	it.expect(t, http.StatusCreated, submitCall(classmate.token, id, true, answer(3, "Sudah lebih baik")...))

	// The event names the participant for completion, and has no submission.
	event, ok := nextEvent(t, events).(feedback.ResponseSubmitted)
	if !ok || event.ActivityID != id || event.CourseID != c.course.Id || event.UserID != c.student.ID {
		t.Errorf("event = %+v", event)
	}

	// Nothing in the rows leads back to a participant.
	rows, err := it.pool.Query(t.Context(), "SELECT id, user_id, submitted_at FROM feedback_submissions WHERE activity_id = $1", id)
	if err != nil {
		t.Fatalf("read submissions: %v", err)
	}
	defer rows.Close()
	stored := 0
	for rows.Next() {
		var submissionID uuid.UUID
		var userID *uuid.UUID
		var submittedAt time.Time
		if err = rows.Scan(&submissionID, &userID, &submittedAt); err != nil {
			t.Fatalf("scan submission: %v", err)
		}
		stored++
		if userID != nil || submissionID.Version() != 4 || !submittedAt.Equal(submittedAt.UTC().Truncate(24*time.Hour)) {
			t.Errorf("stored submission = %s by %v at %s", submissionID, userID, submittedAt)
		}
	}
	if err = rows.Err(); err != nil || stored != 3 {
		t.Fatalf("stored %d submissions (%v), want 3", stored, err)
	}
	if n := it.countRows(t, `SELECT COUNT(*) FROM feedback_answers AS a JOIN feedback_submissions AS s ON s.id = a.submission_id
		WHERE s.activity_id = $1 AND substr(a.id::text, 15, 1) <> '4'`, id); n != 0 {
		t.Errorf("%d answers have an id that carries the time", n)
	}

	// No reading of the responses returns an identity, in any form.
	teacher := func(rest ...string) call {
		return call{method: http.MethodGet, path: feedbackPath(id, rest...), token: c.teacher.token}
	}
	list := it.expect(t, http.StatusOK, teacher("submissions"))
	summary := it.expect(t, http.StatusOK, teacher("summary"))
	export := it.expect(t, http.StatusOK, teacher("export"))
	detail := it.expect(t, http.StatusOK, teacher())
	for name, body := range map[string][]byte{
		"list": list.body, "summary": summary.body, "export": export.body, "detail": detail.body, "submit": submitted.body,
	} {
		lower := strings.ToLower(string(body))
		for _, participant := range []member{c.student, classmate} {
			for _, secret := range []string{participant.ID.String(), participant.Username, participant.Email} {
				if strings.Contains(lower, strings.ToLower(secret)) {
					t.Errorf("the %s contains %q:\n%s", name, secret, body)
				}
			}
		}
	}
	page := decode[generated.FeedbackSubmissionPage](t, list)
	if !page.Anonymous || page.Total != 3 || len(page.Items) != 3 {
		t.Fatalf("page = %+v", page)
	}
	for _, item := range page.Items {
		if !item.Respondent.IsNull() || !item.SubmittedAt.IsNull() || len(item.Answers) != 2 {
			t.Errorf("anonymous response = %+v", item)
		}
	}
	if header, _, _ := strings.Cut(string(export.body), "\n"); strings.TrimSpace(strings.TrimPrefix(header, "\xef\xbb\xbf")) != "Response,Nilai,Saran" {
		t.Errorf("header of the anonymous CSV = %q", header)
	}

	// The promise cannot be taken back once someone has relied on it, and a form
	// that made another promise is refused.
	setAnonymous := func(activityID uuid.UUID, anonymous bool) call {
		return call{
			method: http.MethodPatch, path: feedbackPath(activityID), token: c.teacher.token,
			body: generated.UpdateFeedbackRequest{Anonymous: &anonymous},
		}
	}
	wantCode(t, it.expect(t, http.StatusConflict, setAnonymous(id, false)), feedback.CodeAnonymityLocked)
	it.expect(t, http.StatusOK, setAnonymous(id, true))

	fresh := it.newFeedback(t, c, generated.CreateFeedbackRequest{Title: "Belum diisi"})
	question := it.feedbackQuestion(t, c, fresh.Activity.Id, textQuestion("Saran"))
	it.expect(t, http.StatusOK, setAnonymous(fresh.Activity.Id, false))
	words := generated.FeedbackAnswerInput{QuestionId: question.Id, Text: refOf("Halo")}
	wantCode(t, it.expect(t, http.StatusConflict, submitCall(c.student.token, fresh.Activity.Id, true, words)), feedback.CodeAnonymityChanged)
	if n := it.countRows(t, "SELECT COUNT(*) FROM feedback_respondents WHERE activity_id = $1", fresh.Activity.Id); n != 0 {
		t.Error("a refused response counts as responded")
	}

	// A named survey does say who responded and when.
	it.expect(t, http.StatusCreated, submitCall(c.student.token, fresh.Activity.Id, false, words))
	named := decode[generated.FeedbackSubmissionPage](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: feedbackPath(fresh.Activity.Id, "submissions"), token: c.teacher.token,
	}))
	if len(named.Items) != 1 {
		t.Fatalf("named responses = %+v", named)
	}
	respondent, err := named.Items[0].Respondent.Get()
	if err != nil || respondent.UserId != c.student.ID || !strings.Contains(respondent.FullName, c.student.Username) || named.Items[0].SubmittedAt.IsNull() {
		t.Errorf("respondent = %+v (%v)", respondent, err)
	}
	wantCode(t, it.expect(t, http.StatusConflict, setAnonymous(fresh.Activity.Id, true)), feedback.CodeAnonymityLocked)
}

func TestIntegrationFeedbackWindowDuplicatesAndSummary(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	classmate := it.enrolStudent(t, c)

	survey := it.newFeedback(t, c, generated.CreateFeedbackRequest{
		Anonymous: refOf(false), ShowSummaryToStudents: refOf(true),
		OpenAt: nullable.NewNullableWithValue(time.Now().Add(time.Hour)),
	})
	id := survey.Activity.Id
	rating := it.feedbackQuestion(t, c, id, ratingQuestion("Nilai"))
	multi := it.feedbackQuestion(t, c, id, choiceQuestion(generated.FeedbackQuestionKindMultiChoice, "=Topik", "=SUM(A1)", "Basis data", "Jaringan"))
	text := it.feedbackQuestion(t, c, id, textQuestion("Saran"))
	it.feedbackQuestion(t, c, id, generated.FeedbackQuestionInput{Kind: generated.FeedbackQuestionKindLabel, Prompt: "Terima kasih"})

	score := func(n int) generated.FeedbackAnswerInput {
		return generated.FeedbackAnswerInput{QuestionId: rating.Id, Rating: &n}
	}
	setWindow := func(openAt, closeAt nullable.Nullable[time.Time]) {
		it.expect(t, http.StatusOK, call{
			method: http.MethodPatch, path: feedbackPath(id), token: c.teacher.token,
			body: generated.UpdateFeedbackRequest{OpenAt: openAt, CloseAt: closeAt},
		})
	}
	never := nullable.NewNullNullable[time.Time]()

	// Only enrolled participants respond, and only inside the window.
	wantCode(t, it.expect(t, http.StatusConflict, submitCall(c.student.token, id, false, score(4))), feedback.CodeNotOpen)
	setWindow(never, nullable.NewNullableWithValue(time.Now().Add(-time.Minute)))
	wantCode(t, it.expect(t, http.StatusConflict, submitCall(c.student.token, id, false, score(4))), feedback.CodeClosed)
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPatch, path: feedbackPath(id), token: c.teacher.token,
		body: generated.UpdateFeedbackRequest{OpenAt: nullable.NewNullableWithValue(time.Now())},
	})
	setWindow(never, never)
	it.expect(t, http.StatusForbidden, submitCall(c.teacher.token, id, false, score(4)))
	it.expect(t, http.StatusForbidden, submitCall(c.outsider.token, id, false, score(4)))

	// The summary waits until the participant has responded.
	summaryCall := call{method: http.MethodGet, path: feedbackPath(id, "summary"), token: c.student.token}
	wantCode(t, it.expect(t, http.StatusForbidden, summaryCall), feedback.CodeSummaryNotVisible)

	// A refused response stores nothing, so the participant can still respond.
	invalid := it.expect(t, http.StatusBadRequest, submitCall(c.student.token, id, false,
		generated.FeedbackAnswerInput{QuestionId: text.Id, Text: refOf("tanpa nilai")}))
	if !strings.Contains(string(invalid.body), "answers."+rating.Id.String()) {
		t.Errorf("the error does not name the open question: %s", invalid.body)
	}
	answered := decode[generated.Feedback](t, it.expect(t, http.StatusCreated, submitCall(c.student.token, id, false,
		score(4),
		generated.FeedbackAnswerInput{QuestionId: multi.Id, OptionIds: &[]uuid.UUID{multi.Options[1].Id, multi.Options[0].Id}},
		generated.FeedbackAnswerInput{QuestionId: text.Id, Text: refOf("@praktik lebih banyak")},
	)))
	if !answered.HasResponded || answered.CanRespond || !answered.CanViewSummary || answered.ResponseCount != nil {
		t.Errorf("after responding = %+v", answered)
	}
	wantCode(t, it.expect(t, http.StatusConflict, submitCall(c.student.token, id, false, score(1))), feedback.CodeAlreadySubmitted)
	it.expect(t, http.StatusCreated, submitCall(classmate.token, id, false, score(1),
		generated.FeedbackAnswerInput{QuestionId: multi.Id, OptionIds: &[]uuid.UUID{multi.Options[1].Id}}))

	summaryReply := it.expect(t, http.StatusOK, summaryCall)
	summary := decode[generated.FeedbackSummary](t, summaryReply)
	if summary.ResponseCount != 2 || len(summary.Questions) != 3 {
		t.Fatalf("summary = %+v", summary)
	}
	if got := summary.Questions[0]; got.AverageRating == nil || *got.AverageRating != 2.5 || (*got.Ratings)[0].Count != 1 || (*got.Ratings)[3].Count != 1 {
		t.Errorf("rating summary = %+v", got)
	}
	if got := *summary.Questions[1].Options; got[0].Count != 1 || got[1].Count != 2 || got[2].Count != 0 {
		t.Errorf("option counts = %+v", got)
	}
	if got := summary.Questions[2]; got.AnswerCount != 1 || !slices.Equal(*got.Texts, []string{"@praktik lebih banyak"}) {
		t.Errorf("texts = %+v", got)
	}
	if strings.Contains(string(summaryReply.body), c.student.Username) {
		t.Errorf("the summary names a participant: %s", summaryReply.body)
	}

	// Pages of the responses, newest first.
	list := decode[generated.FeedbackSubmissionPage](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: feedbackPath(id, "submissions") + "?limit=1&offset=1", token: c.teacher.token,
	}))
	if list.Total != 2 || len(list.Items) != 1 {
		t.Fatalf("second page = %+v", list)
	}
	if respondent, err := list.Items[0].Respondent.Get(); err != nil || respondent.UserId != c.student.ID {
		t.Errorf("oldest response is from %+v (%v)", respondent, err)
	}

	// Formulas are neutralized in headers, options and texts.
	export := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: feedbackPath(id, "export"), token: c.teacher.token})
	content := string(export.body)
	for _, want := range []string{"\xef\xbb\xbfResponse,Full name,Email,Submitted at (UTC),Nilai,'=Topik,Saran", "'=SUM(A1); Basis data", "'@praktik lebih banyak", c.student.Email} {
		if !strings.Contains(content, want) {
			t.Errorf("the CSV lacks %q:\n%s", want, content)
		}
	}
	if got := export.header.Get("Content-Disposition"); !strings.Contains(got, "attachment") || !strings.Contains(got, ".csv") {
		t.Errorf("Content-Disposition = %q", got)
	}
	if got := export.header.Get("Cache-Control"); got != "private, no-store" {
		t.Errorf("Cache-Control = %q", got)
	}

	// Questions with answers keep what the answers rely on.
	questionCall := func(method string, question generated.FeedbackQuestion, body any) call {
		return call{method: method, path: feedbackPath(id, "questions", question.Id.String()), token: c.teacher.token, body: body}
	}
	wantCode(t, it.expect(t, http.StatusConflict, questionCall(http.MethodDelete, rating, nil)), feedback.CodeQuestionAnswered)
	wantCode(t, it.expect(t, http.StatusConflict, questionCall(http.MethodPut, rating, textQuestion("Nilai"))), feedback.CodeQuestionAnswered)
	it.expect(t, http.StatusOK, questionCall(http.MethodPut, rating, ratingQuestion("Nilai keseluruhan")))
	kept := []generated.FeedbackOptionInput{{Id: &multi.Options[0].Id, Label: "a"}, {Id: &multi.Options[1].Id, Label: "b"}}
	wantCode(t, it.expect(t, http.StatusConflict, questionCall(http.MethodPut, multi, generated.FeedbackQuestionInput{
		Kind: multi.Kind, Prompt: "Topik", Options: &kept,
	})), feedback.CodeQuestionAnswered)

	// A section with a live survey stays; deleting the survey keeps its responses.
	section := call{method: http.MethodDelete, path: coursePath(c.course.Id, "sections", c.week.Id.String()), token: c.teacher.token}
	wantCode(t, it.expect(t, http.StatusConflict, section), course.CodeSectionNotEmpty)
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: activityPath(id), token: c.teacher.token})
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: feedbackPath(id), token: c.teacher.token})
	it.expect(t, http.StatusNoContent, section)
	if n := it.countRows(t, "SELECT COUNT(*) FROM feedback_submissions WHERE activity_id = $1", id); n != 2 {
		t.Errorf("%d responses are left, want 2", n)
	}
}

// Of many responses of one participant at once, exactly one is stored.
func TestIntegrationFeedbackConcurrentDuplicates(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	id := it.newFeedback(t, c, generated.CreateFeedbackRequest{}).Activity.Id
	question := it.feedbackQuestion(t, c, id, ratingQuestion("Nilai"))

	const attempts = 8
	start := make(chan struct{})
	var stored, refused atomic.Int32
	var wg sync.WaitGroup
	for range attempts {
		wg.Go(func() {
			<-start
			result, err := it.send(t.Context(), submitCall(c.student.token, id, true,
				generated.FeedbackAnswerInput{QuestionId: question.Id, Rating: refOf(5)}))
			switch {
			case err != nil:
				t.Errorf("send: %v", err)
			case result.status == http.StatusCreated:
				stored.Add(1)
			case result.status == http.StatusConflict:
				wantCode(t, result, feedback.CodeAlreadySubmitted)
				refused.Add(1)
			default:
				t.Errorf("status %d: %s", result.status, result.body)
			}
		})
	}
	close(start)
	wg.Wait()
	if stored.Load() != 1 || refused.Load() != attempts-1 {
		t.Errorf("stored %d and refused %d, want 1 and %d", stored.Load(), refused.Load(), attempts-1)
	}
	if n := it.countRows(t, "SELECT COUNT(*) FROM feedback_submissions WHERE activity_id = $1", id); n != 1 {
		t.Errorf("%d submissions in the database, want 1", n)
	}
}

func TestIntegrationFeedbackCompletionAndRateLimit(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	id := it.newFeedback(t, c, generated.CreateFeedbackRequest{AllowMultiple: refOf(true)}).Activity.Id
	question := it.feedbackQuestion(t, c, id, ratingQuestion("Nilai"))
	it.requireSubmit(t, c, id)

	respond := submitCall(c.student.token, id, true, generated.FeedbackAnswerInput{QuestionId: question.Id, Rating: refOf(5)})
	it.expect(t, http.StatusCreated, respond)
	waitActivityCompleted(t, it, c.student.token, c.course.Id, id)

	for range it.limits.FeedbackSubmit.Limit - 1 {
		it.expect(t, http.StatusCreated, respond)
	}
	wantRateLimited(t, it.expect(t, http.StatusTooManyRequests, respond))
	if n := it.countRows(t, "SELECT COUNT(*) FROM feedback_submissions WHERE activity_id = $1", id); n != it.limits.FeedbackSubmit.Limit {
		t.Errorf("%d submissions, want %d", n, it.limits.FeedbackSubmit.Limit)
	}
}

// requireSubmit completes the activity for participants who take part in it.
func (it *integration) requireSubmit(t *testing.T, c classroom, activityID uuid.UUID) {
	t.Helper()
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: coursePath(c.course.Id), token: c.teacher.token,
		body: generated.UpdateCourseRequest{CompletionEnabled: refOf(true)},
	})
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: completionRulePath(activityID), token: c.teacher.token,
		body: generated.SetActivityCompletionRuleRequest{Mode: generated.CompletionRuleModeAuto, RequireSubmit: refOf(true)},
	})
}
