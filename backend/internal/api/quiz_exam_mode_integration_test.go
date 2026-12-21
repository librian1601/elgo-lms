package api

import (
	"net/http"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
)

// TestIntegrationQuizExamMode covers the exam page type of a quiz: it defaults
// to standard, a teacher can choose and change it, and every attempt response
// carries it, so the exam page knows it without loading the quiz.
func TestIntegrationQuizExamMode(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	question := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("Langit berwarna biru?", true))

	// Omitted exam_mode keeps older clients working: the quiz is standard.
	standard := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Kuis Biasa"})
	if standard.ExamMode != generated.ExamModeStandard {
		t.Fatalf("default exam_mode = %q, want standard", standard.ExamMode)
	}

	strict := it.newQuiz(t, c, generated.CreateQuizRequest{
		Title: "Ujian Ketat", ExamMode: refOf(generated.ExamModeStrict),
		ShowResultsMode: refOf(generated.ShowResultsImmediately),
	})
	if strict.ExamMode != generated.ExamModeStrict {
		t.Fatalf("created exam_mode = %q, want strict", strict.ExamMode)
	}
	it.setQuestions(t, c.teacher.token, strict.Id, http.StatusOK, entry{id: question.Id})

	// An unknown mode is refused on create and on update.
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPost, path: coursePath(c.course.Id, "sections", c.week.Id.String(), "quizzes"),
		token: c.teacher.token, body: map[string]any{"title": "Ujian Kiosk", "exam_mode": "kiosk"},
	})
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPatch, path: quizPath(standard.Id), token: c.teacher.token,
		body: map[string]any{"exam_mode": "kiosk"},
	})

	// Participants read the mode from the quiz and may not change it.
	studentView := decode[generated.QuizDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: quizPath(strict.Id), token: c.student.token,
	}))
	if studentView.ExamMode != generated.ExamModeStrict {
		t.Errorf("student quiz exam_mode = %q, want strict", studentView.ExamMode)
	}
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPatch, path: quizPath(strict.Id), token: c.student.token,
		body: generated.UpdateQuizRequest{ExamMode: refOf(generated.ExamModeStandard)},
	})

	// StartQuizAttempt and GetQuizAttempt carry the mode.
	started := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, strict.Id, http.StatusCreated))
	if started.ExamMode != generated.ExamModeStrict {
		t.Errorf("StartQuizAttempt exam_mode = %q, want strict", started.ExamMode)
	}
	resumed := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, strict.Id, http.StatusOK))
	if resumed.Id != started.Id || resumed.ExamMode != generated.ExamModeStrict {
		t.Errorf("resumed attempt = %s/%q, want %s/strict", resumed.Id, resumed.ExamMode, started.Id)
	}
	fetched, _ := it.getAttempt(t, c.student.token, started.Id)
	if fetched.ExamMode != generated.ExamModeStrict {
		t.Errorf("GetQuizAttempt exam_mode = %q, want strict", fetched.ExamMode)
	}

	// A teacher can switch the mode back; other settings stay as they were,
	// and the running attempt reports the quiz's mode as it is now.
	updated := decode[generated.QuizDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: quizPath(strict.Id), token: c.teacher.token,
		body: generated.UpdateQuizRequest{ExamMode: refOf(generated.ExamModeStandard)},
	}))
	if updated.ExamMode != generated.ExamModeStandard || updated.ShowResultsMode != generated.ShowResultsImmediately {
		t.Errorf("updated quiz = exam_mode %q, show_results_mode %q", updated.ExamMode, updated.ShowResultsMode)
	}
	fetched, _ = it.getAttempt(t, c.student.token, started.Id)
	if fetched.ExamMode != generated.ExamModeStandard {
		t.Errorf("GetQuizAttempt after update exam_mode = %q, want standard", fetched.ExamMode)
	}

	// An update that leaves exam_mode out keeps it.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: quizPath(strict.Id), token: c.teacher.token,
		body: generated.UpdateQuizRequest{ExamMode: refOf(generated.ExamModeStrict)},
	})
	kept := decode[generated.QuizDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: quizPath(strict.Id), token: c.teacher.token,
		body: generated.UpdateQuizRequest{Title: refOf("Ujian Ketat Akhir")},
	}))
	if kept.ExamMode != generated.ExamModeStrict || kept.Title != "Ujian Ketat Akhir" {
		t.Errorf("partial update = exam_mode %q, title %q; want strict, Ujian Ketat Akhir", kept.ExamMode, kept.Title)
	}

	// The submitted attempt still reports the mode, for the result page.
	submitted := it.submitAttempt(t, c.student.token, started.Id)
	if submitted.ExamMode != generated.ExamModeStrict || submitted.Status != generated.AttemptGraded {
		t.Errorf("submitted attempt = exam_mode %q, status %q", submitted.ExamMode, submitted.Status)
	}

	// Previews carry the mode too; the exam page exempts them from the lock.
	preview := decode[generated.Attempt](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: quizPath(strict.Id, "preview"), token: c.teacher.token,
	}))
	if preview.ExamMode != generated.ExamModeStrict || preview.IsPreview == nil || !*preview.IsPreview {
		t.Errorf("preview = exam_mode %q, is_preview %v", preview.ExamMode, preview.IsPreview)
	}
}
