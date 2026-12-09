package api

// Integration tests of the gradebook on the harness of iam_integration_test.go.
// Grades reach the gradebook through the events of the assignment and quiz
// modules, asynchronously, so the tests wait for them. Course and user
// cleanups remove the gradebook rows, which the last cleanup verifies.

import (
	"context"
	"encoding/csv"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/assignment"
	"github.com/librian1601/elgo-lms/backend/internal/modules/gradebook"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
)

func gradeItemPath(id uuid.UUID, rest ...string) string {
	return strings.Join(append([]string{"/api/v1/grade-items", id.String()}, rest...), "/")
}

func gradeCategoryPath(id uuid.UUID) string { return "/api/v1/grade-categories/" + id.String() }

// eventually polls check until it holds: the gradebook follows events
// asynchronously.
func eventually(t *testing.T, what string, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !check() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (it *integration) matrix(t *testing.T, token string, courseID uuid.UUID) generated.GradebookMatrix {
	t.Helper()
	return decode[generated.GradebookMatrix](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: coursePath(courseID, "gradebook"), token: token,
	}))
}

func sourceItem(m generated.GradebookMatrix, sourceID uuid.UUID) *generated.GradebookItem {
	for i := range m.Items {
		if m.Items[i].SourceId != nil && *m.Items[i].SourceId == sourceID {
			return &m.Items[i]
		}
	}
	return nil
}

func studentRow(m generated.GradebookMatrix, userID uuid.UUID) *generated.GradebookStudent {
	for i := range m.Students {
		if m.Students[i].User.Id == userID {
			return &m.Students[i]
		}
	}
	return nil
}

func cellOf(m generated.GradebookMatrix, userID, itemID uuid.UUID) *generated.GradeEntry {
	row := studentRow(m, userID)
	if row == nil {
		return nil
	}
	for i := range row.Cells {
		if row.Cells[i].ItemId == itemID {
			return &row.Cells[i]
		}
	}
	return nil
}

func scoreIs(value *float64, want float64) bool { return value != nil && *value == want }

func (it *integration) createGradeItem(t *testing.T, token string, courseID uuid.UUID, body generated.CreateGradeItemRequest) generated.GradeItem {
	t.Helper()
	return decode[generated.GradeItem](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(courseID, "grade-items"), token: token, body: body,
	}))
}

func (it *integration) createGradeCategory(t *testing.T, token string, courseID uuid.UUID, name string, weight float64) generated.GradeCategory {
	t.Helper()
	return decode[generated.GradeCategory](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(courseID, "grade-categories"), token: token,
		body: generated.CreateGradeCategoryRequest{Name: name, Weight: &weight},
	}))
}

func (it *integration) setEntry(t *testing.T, status int, token string, itemID, userID uuid.UUID, score *float64, feedback string) reply {
	t.Helper()
	return it.expect(t, status, call{
		method: http.MethodPut, path: gradeItemPath(itemID, "entries", userID.String()), token: token,
		body: map[string]any{"override_score": score, "feedback": feedback},
	})
}

// assertGradebookGone checks that the cleanups left no gradebook rows behind.
func (it *integration) assertGradebookGone(t *testing.T, courseID uuid.UUID, userIDs []uuid.UUID) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	checks := map[string]any{
		"SELECT COUNT(*) FROM grade_categories WHERE course_id = $1":       courseID,
		"SELECT COUNT(*) FROM grade_items WHERE course_id = $1":            courseID,
		"SELECT COUNT(*) FROM grade_entries WHERE user_id = ANY($1)":       userIDs,
		"SELECT COUNT(*) FROM grade_entry_sources WHERE user_id = ANY($1)": userIDs,
		"SELECT COUNT(*) FROM grade_entries WHERE overridden_by = ANY($1)": userIDs,
	}
	for query, arg := range checks {
		var count int
		if err := it.pool.QueryRow(ctx, query, arg).Scan(&count); err != nil {
			t.Errorf("%s: %v", query, err)
			continue
		}
		if count != 0 {
			t.Errorf("%s = %d after cleanup, want 0", query, count)
		}
	}
}

func TestIntegrationGradebook(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	// Registered first, so it runs after every other cleanup of the test.
	var courseID uuid.UUID
	var userIDs []uuid.UUID
	t.Cleanup(func() { it.assertGradebookGone(t, courseID, userIDs) })

	c := newQuizClassroom(t, it)
	second := it.member(t, "")
	studentRole := generated.CourseRoleStudent
	it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(c.course.Id, "enrollments"), token: c.admin.token,
		body: generated.CreateEnrollmentRequest{UserId: second.ID, RoleSlug: &studentRole},
	})
	courseID = c.course.Id
	userIDs = []uuid.UUID{c.admin.ID, c.teacher.ID, c.student.ID, c.outsider.ID, second.ID}
	teacher, student := c.teacher.token, c.student.token
	matrix := func() generated.GradebookMatrix { return it.matrix(t, teacher, courseID) }

	// ---- an assignment gets its item when it is created ----
	essay := it.newAssignment(t, c, generated.CreateAssignmentRequest{
		Title: "Esai Bab 1", MaxScore: refOf(50.0), IsVisible: refOf(true),
	})
	eventually(t, "the item of the assignment", func() bool { return sourceItem(matrix(), essay.Id) != nil })
	essayItem := *sourceItem(matrix(), essay.Id)
	if essayItem.SourceType != generated.GradeSourceAssignment || essayItem.MaxScore != 50 ||
		essayItem.Title != "Esai Bab 1" || essayItem.Weight != 1 || !essayItem.Counts {
		t.Fatalf("assignment item = %+v", essayItem)
	}

	// ---- grading the assignment fills its cell ----
	submission := decode[generated.Submission](t, it.handIn(t, http.StatusOK, student, essay.Id, handIn{text: "Jawaban saya"}))
	gradePath := assignmentPath(essay.Id, "submissions", submission.Id.String(), "grade")
	graded := decode[generated.Submission](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: gradePath, token: teacher, body: gradeBody(40, nil, nil),
	}))
	eventually(t, "the assignment grade", func() bool {
		cell := cellOf(matrix(), c.student.ID, essayItem.Id)
		return cell != nil && scoreIs(cell.RawScore, 40)
	})

	// ---- an older grade delivered late changes nothing ----
	err := it.bus.Publish(t.Context(), assignment.AssignmentGraded{
		CourseID: courseID, ActivityID: essay.Id, SubmissionID: submission.Id, UserID: c.student.ID,
		Title: essay.Title, Score: 10, MaxScore: 50, GradedBy: c.teacher.ID,
		GradedAt: graded.GradedAt.Add(-time.Hour),
	})
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	// Publish runs the handlers before it returns.
	if cell := cellOf(matrix(), c.student.ID, essayItem.Id); cell == nil || !scoreIs(cell.RawScore, 40) ||
		!cell.GradedAt.Equal(*graded.GradedAt) {
		t.Fatalf("cell after an outdated grade = %+v, want 40 graded at %v", cell, graded.GradedAt)
	}

	// ---- a quiz: the best of the student's attempts counts ----
	truth := it.newQuestion(t, teacher, courseID, trueFalse("Bumi itu bulat?", true))
	exam := it.newQuiz(t, c, generated.CreateQuizRequest{
		Title: "Kuis 1", MaxAttempts: refOf(2), IsVisible: refOf(true),
		ShowResultsMode: refOf(generated.ShowResultsImmediately),
	})
	it.setQuestions(t, teacher, exam.Id, http.StatusOK, entry{id: truth.Id})
	var lastAttempt generated.Attempt
	for i, answer := range []bool{true, false} {
		attempt := decode[generated.Attempt](t, it.startAttempt(t, student, exam.Id, http.StatusCreated))
		it.save(t, student, attempt.Id, http.StatusOK, answerTo(truth.Id, 1, generated.AnswerPayload{Value: &answer}))
		lastAttempt = decode[generated.Attempt](t, it.expect(t, http.StatusOK, call{
			method: http.MethodPost, path: attemptPath(attempt.Id, "submit"), token: student,
		}))
		if lastAttempt.Status != generated.AttemptGraded || lastAttempt.GradedAt == nil {
			t.Fatalf("attempt %d = %+v", i+1, lastAttempt)
		}
	}
	eventually(t, "both quiz attempts", func() bool {
		m := matrix()
		item := sourceItem(m, exam.Id)
		if item == nil {
			return false
		}
		cell := cellOf(m, c.student.ID, item.Id)
		// graded_at is that of the newest attempt once both arrived.
		return cell != nil && cell.GradedAt != nil && cell.GradedAt.Equal(*lastAttempt.GradedAt)
	})
	quizItem := *sourceItem(matrix(), exam.Id)
	if cell := cellOf(matrix(), c.student.ID, quizItem.Id); !scoreIs(cell.RawScore, 100) {
		t.Fatalf("quiz cell = %+v, want the best attempt, 100", cell)
	}
	// A late grade of an attempt that is not the newest changes nothing either.
	err = it.bus.Publish(t.Context(), quiz.QuizGraded{
		CourseID: courseID, ActivityID: exam.Id, AttemptID: lastAttempt.Id, UserID: c.student.ID,
		Title: exam.Title, Score: 100, MaxScore: 100, GradedAt: lastAttempt.GradedAt.Add(-time.Minute),
	})
	if err != nil {
		t.Fatalf("publish: %v", err)
	}

	// ---- categories, manual items and overrides decide the final grade ----
	assignments := it.createGradeCategory(t, teacher, courseID, "Tugas", 60)
	quizzes := it.createGradeCategory(t, teacher, courseID, "Kuis", 40)
	for item, category := range map[uuid.UUID]uuid.UUID{essayItem.Id: assignments.Id, quizItem.Id: quizzes.Id} {
		moved := decode[generated.GradeItem](t, it.expect(t, http.StatusOK, call{
			method: http.MethodPatch, path: gradeItemPath(item), token: teacher,
			body: map[string]any{"category_id": category},
		}))
		if moved.CategoryId == nil || *moved.CategoryId != category {
			t.Fatalf("moved item = %+v", moved)
		}
	}
	// The title would be a formula in a spreadsheet.
	participation := it.createGradeItem(t, teacher, courseID, generated.CreateGradeItemRequest{
		Title: "=Partisipasi", CategoryId: &assignments.Id, MaxScore: refOf(10.0),
	})
	finalExam := it.createGradeItem(t, teacher, courseID, generated.CreateGradeItemRequest{
		Title: "UAS", CategoryId: &quizzes.Id, IsHidden: refOf(true),
	})
	if participation.SourceType != generated.GradeSourceManual || participation.SourceId != nil ||
		participation.Position <= quizItem.Position {
		t.Fatalf("manual item = %+v", participation)
	}
	it.setEntry(t, http.StatusOK, teacher, participation.Id, c.student.ID, refOf(10.0), "Aktif")
	it.setEntry(t, http.StatusOK, teacher, finalExam.Id, c.student.ID, refOf(0.0), "")
	it.setEntry(t, http.StatusOK, teacher, participation.Id, second.ID, refOf(5.0), "")

	// Tugas: (40/50 = 80 + 10/10 = 100) / 2 = 90; Kuis: 100, the hidden UAS
	// does not count; final: 0.6 × 90 + 0.4 × 100 = 94.
	m := matrix()
	if !m.Weighted || len(m.Categories) != 2 || len(m.Items) != 4 || len(m.Students) != 2 {
		t.Fatalf("matrix = %+v", m)
	}
	mine, theirs := studentRow(m, c.student.ID), studentRow(m, second.ID)
	if mine == nil || !scoreIs(mine.FinalPercentage, 94) || mine.Letter == nil || *mine.Letter != generated.A {
		t.Fatalf("student row = %+v", mine)
	}
	if theirs == nil || !scoreIs(theirs.FinalPercentage, 50) || *theirs.Letter != generated.D {
		t.Fatalf("second student row = %+v", theirs)
	}
	if hidden := slices.IndexFunc(m.Items, func(i generated.GradebookItem) bool { return i.Id == finalExam.Id }); hidden < 0 ||
		m.Items[hidden].Counts || !m.Items[hidden].IsHidden {
		t.Errorf("hidden item = %+v", m.Items)
	}

	// ---- an override survives a regrade ----
	override := decode[generated.GradeEntry](t, it.setEntry(t, http.StatusOK, teacher, essayItem.Id, c.student.ID,
		refOf(50.0), "Revisi diterima"))
	if !override.IsOverridden || !scoreIs(override.Score, 50) || !scoreIs(override.RawScore, 40) ||
		!scoreIs(override.Percent, 100) || override.OverriddenBy == nil || *override.OverriddenBy != c.teacher.ID {
		t.Fatalf("override = %+v", override)
	}
	it.expect(t, http.StatusOK, call{method: http.MethodPut, path: gradePath, token: teacher, body: gradeBody(30, nil, nil)})
	eventually(t, "the regrade", func() bool {
		cell := cellOf(matrix(), c.student.ID, essayItem.Id)
		return cell != nil && scoreIs(cell.RawScore, 30)
	})
	m = matrix()
	if cell := cellOf(m, c.student.ID, essayItem.Id); !scoreIs(cell.OverrideScore, 50) || !scoreIs(cell.Score, 50) ||
		cell.Feedback != "Revisi diterima" {
		t.Fatalf("cell after the regrade = %+v", cell)
	}
	// Tugas: (100 + 100) / 2; Kuis: 100.
	if row := studentRow(m, c.student.ID); !scoreIs(row.FinalPercentage, 100) {
		t.Fatalf("final after the override = %+v", row)
	}

	// ---- the student sees the same final grade, without hidden items ----
	result := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: coursePath(courseID, "gradebook", "me"), token: student})
	view := decode[generated.StudentGradebook](t, result)
	if !scoreIs(view.FinalPercentage, 100) || view.Letter == nil || *view.Letter != generated.A || !view.Weighted ||
		len(view.Items) != 3 || len(view.Categories) != 2 {
		t.Fatalf("student view = %+v", view)
	}
	if strings.Contains(string(result.body), finalExam.Id.String()) || strings.Contains(string(result.body), "UAS") {
		t.Errorf("the student view shows the hidden item: %s", result.body)
	}
	var contributions float64
	for _, item := range view.Items {
		contributions += item.Contribution
		if item.Id == essayItem.Id && (!item.IsOverridden || item.Feedback != "Revisi diterima" || !scoreIs(item.Score, 50) ||
			!item.Counted || item.EffectiveWeight != 30) {
			t.Errorf("essay as the student sees it = %+v", item)
		}
	}
	if contributions < 99.98 || contributions > 100.02 {
		t.Errorf("contributions add up to %v, want 100", contributions)
	}

	// ---- permissions and rules ----
	it.expect(t, http.StatusUnauthorized, call{method: http.MethodGet, path: coursePath(courseID, "gradebook")})
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: coursePath(courseID, "gradebook"), token: student})
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: coursePath(courseID, "gradebook", "export.csv"), token: student})
	// The outsider holds gradebook:view_own system wide, but is not enrolled.
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: coursePath(courseID, "gradebook", "me"), token: c.outsider.token})
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: coursePath(courseID, "gradebook", "me"), token: teacher})
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: coursePath(uuid.New(), "gradebook"), token: teacher})
	it.setEntry(t, http.StatusForbidden, student, essayItem.Id, c.student.ID, refOf(50.0), "")
	it.setEntry(t, http.StatusNotFound, teacher, essayItem.Id, c.outsider.ID, refOf(10.0), "")
	it.setEntry(t, http.StatusBadRequest, teacher, essayItem.Id, c.student.ID, refOf(50.5), "")
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPut, path: gradeItemPath(essayItem.Id, "entries", c.student.ID.String()), token: teacher,
		body: map[string]any{"feedback": "no override_score"},
	})
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: coursePath(courseID, "grade-categories"), token: student,
		body: generated.CreateGradeCategoryRequest{Name: "x"},
	})
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPatch, path: gradeItemPath(essayItem.Id), token: teacher, body: map[string]any{"title": "x"},
	})
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodDelete, path: gradeItemPath(essayItem.Id), token: teacher,
	}), gradebook.CodeItemSourced)

	// ---- the CSV export ----
	exported := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: coursePath(courseID, "gradebook", "export.csv"), token: teacher})
	if got := exported.header.Get("Content-Type"); got != "text/csv; charset=utf-8" {
		t.Errorf("content type = %q", got)
	}
	if got := exported.header.Get("Content-Disposition"); !strings.HasPrefix(got, "attachment") || !strings.Contains(got, ".csv") {
		t.Errorf("content disposition = %q", got)
	}
	if got := exported.header.Get("Cache-Control"); got != "private, no-store" {
		t.Errorf("cache control = %q", got)
	}
	text, ok := strings.CutPrefix(string(exported.body), "\xef\xbb\xbf")
	if !ok {
		t.Fatalf("the export has no byte order mark: %q", exported.body)
	}
	rows, err := csv.NewReader(strings.NewReader(text)).ReadAll()
	if err != nil || len(rows) != 3 {
		t.Fatalf("export = %q (%v), want a header and two students", text, err)
	}
	header := rows[0]
	if !slices.Contains(header, "'=Partisipasi (max 10)") || !slices.Contains(header, "UAS (max 100) [hidden]") ||
		header[len(header)-2] != "Final (%)" {
		t.Errorf("header = %q", header)
	}
	for _, row := range rows[1:] {
		final, letter := row[len(row)-2], row[len(row)-1]
		switch row[0] {
		case c.student.Username:
			if final != "100" || letter != "A" {
				t.Errorf("student row = %q", row)
			}
		case second.Username:
			if final != "50" || letter != "D" {
				t.Errorf("second student row = %q", row)
			}
		default:
			t.Errorf("unexpected row %q", row)
		}
	}

	// ---- removing things ----
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: gradeCategoryPath(quizzes.Id), token: teacher})
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: gradeItemPath(participation.Id), token: teacher})
	m = matrix()
	if item := sourceItem(m, exam.Id); item == nil || item.CategoryId != nil {
		t.Errorf("quiz item after its category was removed = %+v", item)
	}
	if cellOf(m, second.ID, participation.Id) != nil || len(m.Items) != 3 {
		t.Errorf("the manual item is still there: %+v", m.Items)
	}
	// Deleting the assignment removes its item with the grades.
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: "/api/v1/activities/" + essay.Id.String(), token: teacher})
	eventually(t, "the removal of the assignment's item", func() bool { return sourceItem(matrix(), essay.Id) == nil })
}
