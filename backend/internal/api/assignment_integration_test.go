package api

// Integration tests of the assignment module and of the guard on section
// deletion, on the harness of iam_integration_test.go. Rows are removed again by
// the cleanups of newClassroom, and files live in a temporary directory.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/assignment"
	"github.com/librian1601/elgo-lms/backend/internal/platform/db"
)

func assignmentPath(id uuid.UUID, rest ...string) string {
	path := "/api/v1/assignments/" + id.String()
	for _, part := range rest {
		path += "/" + part
	}
	return path
}

func (it *integration) newAssignment(t *testing.T, c classroom, request generated.CreateAssignmentRequest) generated.AssignmentDetail {
	t.Helper()
	return decode[generated.AssignmentDetail](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(c.course.Id, "sections", c.week.Id.String(), "assignments"),
		token: c.teacher.token, body: request,
	}))
}

// handIn is one multipart submission; an empty filename sends no file.
type handIn struct {
	text, filename string
	content        []byte
}

func (it *integration) submitWork(ctx context.Context, token string, assignmentID uuid.UUID, work handIn) (result reply, err error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if work.text != "" {
		if err = writer.WriteField("text_content", work.text); err != nil {
			return reply{}, err
		}
	}
	if work.filename != "" {
		part, partErr := writer.CreateFormFile("file", work.filename)
		if partErr != nil {
			return reply{}, partErr
		}
		if _, err = part.Write(work.content); err != nil {
			return reply{}, err
		}
	}
	if err = writer.Close(); err != nil {
		return reply{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut,
		it.server.URL+assignmentPath(assignmentID, "submissions", "me"), &body)
	if err != nil {
		return reply{}, err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := it.server.Client().Do(req)
	if err != nil {
		return reply{}, err
	}
	defer func() { err = errors.Join(err, res.Body.Close()) }()
	raw, err := io.ReadAll(res.Body)
	return reply{status: res.StatusCode, header: res.Header, body: raw}, err
}

func (it *integration) handIn(t *testing.T, status int, token string, assignmentID uuid.UUID, work handIn) reply {
	t.Helper()
	result, err := it.submitWork(t.Context(), token, assignmentID, work)
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if result.status != status {
		t.Fatalf("submit = %d %s, want %d", result.status, result.body, status)
	}
	return result
}

func gradeBody(score float64, feedback *string, submittedAt *time.Time) generated.GradeSubmissionRequest {
	return generated.GradeSubmissionRequest{Score: &score, Feedback: feedback, SubmittedAt: submittedAt}
}

func wantCode(t *testing.T, result reply, code string) {
	t.Helper()
	if problem := decode[generated.ProblemDetail](t, result); problem.Code != code {
		t.Errorf("problem = %+v, want code %s", problem, code)
	}
}

func (it *integration) download(t *testing.T, signed *string, want []byte) {
	t.Helper()
	if signed == nil {
		t.Fatal("no download URL")
	}
	got := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: *signed})
	if !bytes.Equal(got.body, want) {
		t.Errorf("downloaded %q, want %q", got.body, want)
	}
}

func TestIntegrationAssignments(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	events := it.events(assignment.EventAssignmentCreated, assignment.EventAssignmentSubmitted)
	graded := it.events(assignment.EventAssignmentGraded)
	activityEvents := it.events(activity.EventActivityCreated, activity.EventActivityUpdated)

	due := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	cutoff := due.Add(time.Hour)
	limit, maxScore := int64(1<<20), 100.0
	request := generated.CreateAssignmentRequest{
		Title: "Essay", DueAt: &due, LateCutoffAt: &cutoff, MaxFileSizeBytes: &limit, MaxScore: &maxScore,
	}
	createPath := coursePath(c.course.Id, "sections", c.week.Id.String(), "assignments")
	it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: createPath, token: c.student.token, body: request})
	assertNoEvent(t, events)

	created := it.newAssignment(t, c, request)
	if created.Id.Version() != 7 || created.SubmissionType != generated.SubmissionTypeBoth || !created.AllowLate ||
		!created.IsVisible || !created.DueAt.Equal(due) || created.MaxScore != 100 || created.MySubmission != nil {
		t.Fatalf("assignment = %+v", created)
	}
	if event := nextEvent(t, events); event.EventName() != assignment.EventAssignmentCreated {
		t.Errorf("event = %s", event.EventName())
	}
	if event := nextEvent(t, activityEvents); event.EventName() != activity.EventActivityCreated {
		t.Errorf("event = %s", event.EventName())
	}
	// It is an activity like any other.
	listed := decode[generated.ActivityDetail](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: activityPath(created.Id), token: c.student.token}))
	if listed.Kind != generated.ActivityKindAssignment || listed.Title != "Essay" {
		t.Errorf("activity = %+v", listed)
	}

	get := call{method: http.MethodGet, path: assignmentPath(created.Id), token: c.student.token}
	it.expect(t, http.StatusOK, get)
	for token, status := range map[string]int{"": http.StatusUnauthorized, c.outsider.token: http.StatusForbidden} {
		it.expect(t, status, call{method: http.MethodGet, path: assignmentPath(created.Id), token: token})
	}
	mine := call{method: http.MethodGet, path: assignmentPath(created.Id, "submissions", "me"), token: c.student.token}
	it.expect(t, http.StatusNotFound, mine)

	// Text and a file.
	first := []byte("first draft")
	submitted := decode[generated.Submission](t, it.handIn(t, http.StatusOK, c.student.token, created.Id,
		handIn{text: "See the file.", filename: "Esai – Bab 1.txt", content: first}))
	if submitted.Status != generated.SubmissionStatusSubmitted || submitted.IsLate || submitted.TextContent != "See the file." ||
		submitted.FileName == nil || *submitted.FileName != "Esai – Bab 1.txt" || *submitted.FileSize != int64(len(first)) ||
		submitted.UserId != c.student.ID {
		t.Fatalf("submission = %+v", submitted)
	}
	it.download(t, submitted.DownloadUrl, first)
	event, ok := nextEvent(t, events).(assignment.AssignmentSubmitted)
	if !ok || event.SubmissionID != submitted.Id || event.UserID != c.student.ID || event.IsLate {
		t.Errorf("event = %+v", event)
	}

	// Resubmitting replaces the work and removes the old file.
	second := []byte("second draft")
	resubmitted := decode[generated.Submission](t, it.handIn(t, http.StatusOK, c.student.token, created.Id,
		handIn{filename: "essay-v2.txt", content: second}))
	if resubmitted.Id != submitted.Id || resubmitted.TextContent != "" || *resubmitted.FileName != "essay-v2.txt" ||
		!resubmitted.SubmittedAt.After(submitted.SubmittedAt) {
		t.Fatalf("resubmission = %+v", resubmitted)
	}
	nextEvent(t, events)
	if it.storedFiles(t) != 1 {
		t.Errorf("stored files = %d, want the new one only", it.storedFiles(t))
	}
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: *submitted.DownloadUrl})
	saved := decode[generated.Submission](t, it.expect(t, http.StatusOK, mine))
	it.download(t, saved.DownloadUrl, second)

	// Who may not submit, and what is not accepted. This admin holds every
	// capability but, unlike the creator of the course, is not enrolled in it.
	visitingAdmin := it.member(t, "system_admin")
	work := handIn{text: "x"}
	for name, tt := range map[string]struct {
		token string
		work  handIn
		want  int
	}{
		"anonymous":    {"", work, http.StatusUnauthorized},
		"teacher":      {c.teacher.token, work, http.StatusForbidden},
		"not enrolled": {c.outsider.token, work, http.StatusForbidden},
		"admin":        {visitingAdmin.token, work, http.StatusForbidden},
		"nothing":      {c.student.token, handIn{}, http.StatusBadRequest},
		"empty file":   {c.student.token, handIn{filename: "a.txt"}, http.StatusBadRequest},
		"over the limit of the assignment": {
			c.student.token, handIn{filename: "a.bin", content: make([]byte, limit+1)}, http.StatusBadRequest,
		},
		"over the body limit": {
			c.student.token, handIn{filename: "a.bin", content: make([]byte, maxUploadBytes+1)}, http.StatusBadRequest,
		},
	} {
		got, err := it.submitWork(t.Context(), tt.token, created.Id, tt.work)
		if err != nil || got.status != tt.want {
			t.Errorf("%s = %d %s (%v), want %d", name, got.status, got.body, err, tt.want)
		}
	}

	// Late submissions.
	patch := func(body any) {
		t.Helper()
		it.expect(t, http.StatusOK, call{method: http.MethodPatch, path: assignmentPath(created.Id), token: c.teacher.token, body: body})
	}
	past := time.Now().Add(-2 * time.Hour).UTC()
	patch(generated.UpdateAssignmentRequest{DueAt: nullable.NewNullableWithValue(past)})
	late := decode[generated.Submission](t, it.handIn(t, http.StatusOK, c.student.token, created.Id,
		handIn{filename: "late.txt", content: []byte("late")}))
	if !late.IsLate {
		t.Errorf("after the due time = %+v", late)
	}
	if event, ok = nextEvent(t, events).(assignment.AssignmentSubmitted); !ok || !event.IsLate {
		t.Errorf("event = %+v", event)
	}

	patch(map[string]any{"allow_late": false})
	wantCode(t, it.handIn(t, http.StatusConflict, c.student.token, created.Id, work), assignment.CodeSubmissionsClosed)
	patch(generated.UpdateAssignmentRequest{LateCutoffAt: nullable.NewNullableWithValue(past.Add(time.Hour))})
	patch(map[string]any{"allow_late": true})
	wantCode(t, it.handIn(t, http.StatusConflict, c.student.token, created.Id, handIn{filename: "no.txt", content: []byte("no")}),
		assignment.CodeSubmissionsClosed)
	if it.storedFiles(t) != 1 {
		t.Errorf("stored files = %d after refusals", it.storedFiles(t))
	}
	it.download(t, decode[generated.Submission](t, it.expect(t, http.StatusOK, mine)).DownloadUrl, []byte("late"))
	assertNoEvent(t, events)

	// Null removes the cutoff.
	patch(map[string]any{"late_cutoff_at": nil})
	final := decode[generated.Submission](t, it.handIn(t, http.StatusOK, c.student.token, created.Id,
		handIn{text: "final", filename: "final.txt", content: []byte("final")}))
	nextEvent(t, events)

	// Grading.
	list := call{method: http.MethodGet, path: assignmentPath(created.Id, "submissions"), token: c.teacher.token}
	page := decode[generated.SubmissionList](t, it.expect(t, http.StatusOK, list))
	if page.Total != 1 || len(page.Items) != 1 || page.Limit != 20 || page.Items[0].User == nil ||
		page.Items[0].User.Id != c.student.ID || page.Items[0].User.Username != c.student.Username {
		t.Fatalf("list = %+v", page)
	}
	it.download(t, page.Items[0].DownloadUrl, []byte("final"))
	filtered := list
	filtered.path += "?status=graded"
	if got := decode[generated.SubmissionList](t, it.expect(t, http.StatusOK, filtered)); got.Total != 0 || len(got.Items) != 0 {
		t.Errorf("graded before grading = %+v", got)
	}
	for _, query := range []string{"?status=draft", "?limit=0", "?offset=-1"} {
		bad := list
		bad.path += query
		it.expect(t, http.StatusBadRequest, bad)
	}
	list.token = c.student.token
	it.expect(t, http.StatusForbidden, list)

	grade := call{
		method: http.MethodPut, path: assignmentPath(created.Id, "submissions", final.Id.String(), "grade"),
		token: c.student.token, body: gradeBody(100, nil, nil),
	}
	it.expect(t, http.StatusForbidden, grade)
	grade.token = c.teacher.token
	for _, score := range []float64{-1, 100.5, 50.555} {
		grade.body = gradeBody(score, nil, nil)
		it.expect(t, http.StatusBadRequest, grade)
	}
	// A missing score must not become a grade of 0.
	for _, body := range []any{map[string]any{"feedback": "no score"}, map[string]any{"score": nil}} {
		grade.body = body
		it.expect(t, http.StatusBadRequest, grade)
	}
	grade.body = gradeBody(80, nil, &late.SubmittedAt)
	wantCode(t, it.expect(t, http.StatusConflict, grade), assignment.CodeSubmissionChanged)
	assertNoEvent(t, graded)

	feedback := "Argumen kuat."
	grade.body = gradeBody(87.5, &feedback, &final.SubmittedAt)
	result := decode[generated.Submission](t, it.expect(t, http.StatusOK, grade))
	if result.Status != generated.SubmissionStatusGraded || *result.Score != 87.5 || result.Feedback != feedback ||
		*result.GradedBy != c.teacher.ID || result.GradedAt == nil || result.User == nil {
		t.Fatalf("graded = %+v", result)
	}
	gradedEvent, ok := nextEvent(t, graded).(assignment.AssignmentGraded)
	if !ok || gradedEvent.CourseID != c.course.Id || gradedEvent.ActivityID != created.Id ||
		gradedEvent.SubmissionID != final.Id || gradedEvent.UserID != c.student.ID || gradedEvent.Title != "Essay" ||
		gradedEvent.Score != 87.5 || gradedEvent.MaxScore != 100 || gradedEvent.GradedBy != c.teacher.ID ||
		!gradedEvent.GradedAt.Equal(*result.GradedAt) {
		t.Errorf("event = %+v", gradedEvent)
	}

	// Graded work cannot be replaced.
	wantCode(t, it.handIn(t, http.StatusConflict, c.student.token, created.Id,
		handIn{filename: "again.txt", content: []byte("again")}), assignment.CodeSubmissionGraded)
	if it.storedFiles(t) != 1 {
		t.Errorf("stored files = %d", it.storedFiles(t))
	}
	own := decode[generated.Submission](t, it.expect(t, http.StatusOK, mine))
	if *own.Score != 87.5 || own.Feedback != feedback || own.User != nil {
		t.Errorf("own submission = %+v", own)
	}
	it.download(t, own.DownloadUrl, []byte("final"))
	summary := decode[generated.AssignmentDetail](t, it.expect(t, http.StatusOK, get))
	if summary.MySubmission == nil || summary.MySubmission.Id != final.Id || *summary.MySubmission.Score != 87.5 {
		t.Errorf("summary = %+v", summary.MySubmission)
	}

	// Settings after grading.
	tooLow := 80.0
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPatch, path: assignmentPath(created.Id), token: c.teacher.token,
		body: generated.UpdateAssignmentRequest{MaxScore: &tooLow},
	})
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPatch, path: assignmentPath(created.Id), token: c.student.token,
		body: map[string]any{"title": "No"},
	})
	assertNoEvent(t, activityEvents)

	// Hidden assignments are out of reach for students.
	patch(map[string]any{"is_visible": false, "title": "Hidden essay"})
	if event := nextEvent(t, activityEvents); event.EventName() != activity.EventActivityUpdated {
		t.Errorf("event = %s", event.EventName())
	}
	for _, hidden := range []call{get, mine} {
		it.expect(t, http.StatusNotFound, hidden)
	}
	it.handIn(t, http.StatusNotFound, c.student.token, created.Id, work)
	renamed := decode[generated.AssignmentDetail](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: assignmentPath(created.Id), token: c.teacher.token}))
	if renamed.Title != "Hidden essay" || renamed.IsVisible {
		t.Errorf("renamed = %+v", renamed)
	}

	// The section cannot be deleted while it holds the assignment.
	removeSection := call{
		method: http.MethodDelete, path: coursePath(c.course.Id, "sections", c.week.Id.String()), token: c.teacher.token,
	}
	wantCode(t, it.expect(t, http.StatusConflict, removeSection), "section_not_empty")
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: assignmentPath(created.Id), token: c.teacher.token})

	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: activityPath(created.Id), token: c.teacher.token})
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: assignmentPath(created.Id), token: c.teacher.token})
	list.token = c.teacher.token
	it.expect(t, http.StatusNotFound, list)
	// Once it is deleted the section can go; the submission stays.
	it.expect(t, http.StatusNoContent, removeSection)
	if n := it.countRows(t, "SELECT COUNT(*) FROM assignment_submissions WHERE assignment_id = $1", created.Id); n == 0 {
		t.Error("deleting the section removed the student's submission")
	}
}

func TestIntegrationDeleteSectionGuard(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	remove := func(sectionID uuid.UUID) call {
		return call{method: http.MethodDelete, path: coursePath(c.course.Id, "sections", sectionID.String()), token: c.teacher.token}
	}

	page := it.newActivity(t, c.teacher.token, c, c.week.Id, pageRequest("Welcome"))
	wantCode(t, it.expect(t, http.StatusConflict, remove(c.week.Id)), "section_not_empty")
	// Hidden activities count too.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: activityPath(page.Id), token: c.teacher.token, body: map[string]any{"is_visible": false},
	})
	it.expect(t, http.StatusConflict, remove(c.week.Id))
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: activityPath(page.Id), token: c.teacher.token})
	it.expect(t, http.StatusNoContent, remove(c.week.Id))

	// An activity that is being added when the deletion starts is not lost: the
	// deletion waits for it and then refuses.
	next := it.section(t, c.admin.token, c.course.Id, "Week 2")
	deleted := make(chan reply, 1)
	var wg sync.WaitGroup
	err := db.WithTx(t.Context(), it.pool, func(tx pgx.Tx) error {
		if _, err := it.activities.CreateInTx(t.Context(), tx, activity.Activity{
			ID: uuid.Must(uuid.NewV7()), CourseID: c.course.Id, SectionID: next.Id, Kind: activity.KindPage,
			Title: "Racing", IsVisible: true, CreatedBy: c.teacher.ID,
		}); err != nil {
			return err
		}
		wg.Go(func() {
			result, err := it.send(context.WithoutCancel(t.Context()), remove(next.Id))
			if err != nil {
				t.Errorf("delete: %v", err)
			}
			deleted <- result
		})
		select {
		case result := <-deleted:
			t.Errorf("deletion did not wait for the new activity: %d", result.status)
			deleted <- result
		case <-time.After(300 * time.Millisecond):
		}
		return nil
	})
	wg.Wait()
	if err != nil {
		t.Fatalf("transaction: %v", err)
	}
	if result := <-deleted; result.status != http.StatusConflict {
		t.Errorf("delete = %d %s, want 409", result.status, result.body)
	}

	// An activity that is being added when a deletion of its section is in
	// progress waits for it, and then finds the section gone. The section row
	// stays, so its foreign key alone would have let the activity in.
	last := it.section(t, c.admin.token, c.course.Id, "Week 3")
	added := make(chan reply, 1)
	err = db.WithTx(t.Context(), it.pool, func(tx pgx.Tx) error {
		// What DeleteSection does, held open: lock the course row, then delete.
		if _, txErr := tx.Exec(t.Context(), "SELECT id FROM courses WHERE id = $1 FOR UPDATE", c.course.Id); txErr != nil {
			return txErr
		}
		if _, txErr := tx.Exec(t.Context(),
			"UPDATE course_sections SET deleted_at = NOW() WHERE id = $1", last.Id); txErr != nil {
			return txErr
		}
		wg.Go(func() {
			result, sendErr := it.send(context.WithoutCancel(t.Context()), call{
				method: http.MethodPost, path: sectionActivities(c.course.Id, last.Id), token: c.teacher.token,
				body: pageRequest("Racing the deletion"),
			})
			if sendErr != nil {
				t.Errorf("add: %v", sendErr)
			}
			added <- result
		})
		return it.awaitLockWait(t.Context(), "ShareLockCourse")
	})
	wg.Wait()
	if err != nil {
		t.Fatalf("transaction: %v", err)
	}
	if result := <-added; result.status != http.StatusNotFound {
		t.Errorf("add = %d %s, want 404", result.status, result.body)
	}
	if n := it.countRows(t, "SELECT COUNT(*) FROM activities WHERE section_id = $1", last.Id); n != 0 {
		t.Errorf("activities in the deleted section = %d, want 0", n)
	}
}

// awaitLockWait returns once a statement of the named sqlc query waits for a
// row lock, or an error after a few seconds.
func (it *integration) awaitLockWait(ctx context.Context, queryName string) error {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var waiting int
		err := it.pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'
			  AND query LIKE '%name: ' || $1::text || ' %'`, queryName).Scan(&waiting)
		if err != nil {
			return err
		}
		if waiting > 0 {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return fmt.Errorf("no %s statement waited for a lock", queryName)
}

// countRows runs a COUNT query.
func (it *integration) countRows(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := it.pool.QueryRow(t.Context(), query, args...).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

// courseSectionIDs lists the live sections of a course, checking that their
// positions have no gap.
func (it *integration) courseSectionIDs(t *testing.T, token string, courseID uuid.UUID) []uuid.UUID {
	t.Helper()
	detail := decode[generated.CourseDetail](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: coursePath(courseID), token: token}))
	ids := make([]uuid.UUID, len(detail.Sections))
	for i, section := range detail.Sections {
		if section.Position != i {
			t.Errorf("section %d has position %d", i, section.Position)
		}
		ids[i] = section.Id
	}
	return ids
}

// Sections are soft deleted, so a section whose deleted activities still keep
// student work can be deleted: the submissions and files of assignments and
// the attempts of quizzes stay in the database, under the deleted section and
// its deleted activities. The gradebook drops the columns of deleted
// activities; a restore from the recycle bin announces the grades again.
func TestIntegrationDeleteSectionKeepsStudentWork(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	remove := func(sectionID uuid.UUID) call {
		return call{method: http.MethodDelete, path: coursePath(c.course.Id, "sections", sectionID.String()), token: c.teacher.token}
	}
	deleteActivity := func(id uuid.UUID) {
		t.Helper()
		it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: activityPath(id), token: c.teacher.token})
	}
	gradeEntries := func(sourceID uuid.UUID) int {
		return it.countRows(t, `SELECT COUNT(*) FROM grade_entries AS e
			JOIN grade_items AS i ON i.id = e.grade_item_id
			WHERE i.source_id = $1 AND e.user_id = $2`, sourceID, c.student.ID)
	}
	sectionKept := func(sectionID uuid.UUID) {
		t.Helper()
		var deleted bool
		if err := it.pool.QueryRow(t.Context(),
			"SELECT deleted_at IS NOT NULL FROM course_sections WHERE id = $1", sectionID).Scan(&deleted); err != nil || !deleted {
			t.Errorf("section row: deleted = %v, err = %v; want a soft-deleted row", deleted, err)
		}
	}

	// An assignment with a graded submission and its file, deleted from its
	// section.
	essay := it.newAssignment(t, c, generated.CreateAssignmentRequest{Title: "Essay"})
	submitted := decode[generated.Submission](t, it.handIn(t, http.StatusOK, c.student.token, essay.Id,
		handIn{text: "My essay", filename: "essay.txt", content: []byte("Bab 1")}))
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: assignmentPath(essay.Id, "submissions", submitted.Id.String(), "grade"),
		token: c.teacher.token, body: gradeBody(80, nil, &submitted.SubmittedAt),
	})
	eventually(t, "the essay grade", func() bool { return gradeEntries(essay.Id) == 1 })
	deleteActivity(essay.Id)

	// A quiz with a finished attempt, deleted from another section.
	quizWeek := c
	quizWeek.week = it.section(t, c.admin.token, c.course.Id, "Week 2")
	lastWeek := it.section(t, c.admin.token, c.course.Id, "Week 3")
	exam := it.newQuiz(t, quizWeek, generated.CreateQuizRequest{Title: "Exam"})
	question := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("True?", true))
	it.setQuestions(t, c.teacher.token, exam.Id, http.StatusOK, entry{id: question.Id})
	attempt := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, exam.Id, http.StatusCreated))
	it.submitAttempt(t, c.student.token, attempt.Id)
	eventually(t, "the quiz grade", func() bool { return gradeEntries(exam.Id) == 1 })
	deleteActivity(exam.Id)

	for _, sectionID := range []uuid.UUID{c.week.Id, quizWeek.week.Id} {
		it.expect(t, http.StatusNoContent, remove(sectionID))
		sectionKept(sectionID)
		it.expect(t, http.StatusNotFound, remove(sectionID))
	}
	if got := it.courseSectionIDs(t, c.teacher.token, c.course.Id); !slices.Equal(got, []uuid.UUID{lastWeek.Id}) {
		t.Errorf("sections = %v, want only %s", got, lastWeek.Id)
	}
	// Nothing can be added to a deleted section.
	it.expect(t, http.StatusNotFound, call{
		method: http.MethodPost, path: sectionActivities(c.course.Id, c.week.Id), token: c.teacher.token, body: pageRequest("Late"),
	})

	eventually(t, "the gradebook to drop the deleted columns", func() bool {
		return gradeEntries(essay.Id) == 0 && gradeEntries(exam.Id) == 0
	})
	for what, n := range map[string]int{
		"submissions": it.countRows(t,
			"SELECT COUNT(*) FROM assignment_submissions WHERE assignment_id = $1 AND storage_key IS NOT NULL", essay.Id),
		"attempts": it.countRows(t,
			"SELECT COUNT(*) FROM quiz_attempts WHERE quiz_id = $1 AND status <> 'in_progress'", exam.Id),
		"activities": it.countRows(t,
			"SELECT COUNT(*) FROM activities WHERE id = ANY($1) AND deleted_at IS NOT NULL",
			[]uuid.UUID{essay.Id, exam.Id}),
	} {
		want := 1
		if what == "activities" {
			want = 2
		}
		if n != want {
			t.Errorf("%s = %d after deleting their sections, want %d", what, n, want)
		}
	}
}

// An assignment is never left without its activity, nor the reverse.
func TestIntegrationAssignmentAtomicity(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)

	repository := assignment.NewRepository(it.pool, NewAssignmentActivityWriter(it.activities))
	err := repository.InTx(t.Context(), func(q assignment.Querier) error {
		created, err := q.CreateActivity(t.Context(), assignment.Activity{
			ID: uuid.Must(uuid.NewV7()), CourseID: c.course.Id, SectionID: c.week.Id, Kind: "assignment",
			Title: "Half", CreatedBy: c.teacher.ID,
		})
		if err != nil {
			return err
		}
		// The database refuses this type, after the activity row was written.
		_, err = q.CreateAssignment(t.Context(), assignment.Settings{
			ActivityID: created.ID, SubmissionType: "video", MaxScore: 1, MaxFileSizeBytes: 1,
		})
		return err
	})
	if err == nil {
		t.Fatal("transaction succeeded")
	}
	if got := it.listActivities(t, c.teacher.token, c.course.Id); len(got) != 0 {
		t.Errorf("activities = %v, want none", got)
	}
}

// Simultaneous first submissions of one student leave one row and one file.
func TestIntegrationConcurrentSubmissions(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	created := it.newAssignment(t, c, generated.CreateAssignmentRequest{Title: "Race"})

	const n = 6
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			result, err := it.submitWork(context.WithoutCancel(t.Context()), c.student.token, created.Id,
				handIn{filename: "a.txt", content: []byte("content")})
			if err != nil || result.status != http.StatusOK {
				t.Errorf("submit = %d %s, %v", result.status, result.body, err)
			}
		})
	}
	wg.Wait()

	list := decode[generated.SubmissionList](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: assignmentPath(created.Id, "submissions"), token: c.teacher.token}))
	if list.Total != 1 || it.storedFiles(t) != 1 {
		t.Fatalf("submissions = %d, files = %d, want 1 and 1", list.Total, it.storedFiles(t))
	}
	it.download(t, list.Items[0].DownloadUrl, []byte("content"))
}
