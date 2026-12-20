package api

import (
	"math"
	"net/http"
	"strings"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
)

func TestIntegrationQuizGradingMethodsAndSanitization(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)

	// 1. WYSIWYG option sanitization & rejection of blank HTML options.
	validMedia := "/api/v1/course-media/01950000-0000-7000-8000-0000000000aa.png"
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPost, path: coursePath(c.course.Id, "questions"), token: c.teacher.token,
		body: map[string]any{
			"kind":   "mcq",
			"prompt": "<p>Soal dengan opsi kosong</p>",
			"payload": map[string]any{
				"options": []map[string]any{
					{"id": "a", "text": "<p>   </p><p><br></p>"},
					{"id": "b", "text": "<p>Valid</p>"},
				},
				"correct_option_id": "b",
			},
		},
	})

	q1 := decode[generated.Question](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(c.course.Id, "questions"), token: c.teacher.token,
		body: map[string]any{
			"kind":   "mcq",
			"prompt": "<p>Pilih jawaban benar</p>",
			"payload": map[string]any{
				"options": []map[string]any{
					{"id": "a", "text": `<p><strong>Benar</strong> <img src="` + validMedia + `" alt="rumus"><script>alert(1)</script></p>`},
					{"id": "b", "text": `<p>Salah <img src="https://evil.test/x.png"></p>`},
				},
				"correct_option_id": "a",
			},
			"default_points": 1,
		},
	}))
	if q1.Payload.Options == nil || len(*q1.Payload.Options) != 2 {
		t.Fatalf("q1 options = %+v", q1.Payload.Options)
	}
	optA := (*q1.Payload.Options)[0].Text
	optB := (*q1.Payload.Options)[1].Text
	if !strings.Contains(optA, validMedia) || strings.Contains(optA, "script") {
		t.Errorf("sanitized optA = %q", optA)
	}
	if strings.Contains(optB, "evil.test") {
		t.Errorf("external image survived in optB = %q", optB)
	}

	q2 := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("2+2=4?", true))
	q3 := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("3+3=6?", true))
	q4 := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("4+4=8?", true))

	// 2. Question list supports Show-all limit up to 500, rejects 501.
	listed := decode[generated.QuestionList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: coursePath(c.course.Id, "questions") + "?limit=500&offset=0", token: c.teacher.token,
	}))
	if listed.Limit != 500 || listed.Total != 4 || len(listed.Items) != 4 {
		t.Fatalf("listQuestions limit=500 = %+v", listed)
	}
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodGet, path: coursePath(c.course.Id, "questions") + "?limit=501", token: c.teacher.token,
	})

	// 3. Quiz instructions WYSIWYG sanitization + default grading_method='highest'.
	rawInstructions := `<p>Kerjakan dengan <em>teliti</em>.</p><img src="` + validMedia + `" alt="petunjuk"><script>alert(9)</script><img src="https://evil.test/z.svg">`
	created := it.newQuiz(t, c, generated.CreateQuizRequest{
		Title:           "Kuis Multi Percobaan",
		Instructions:    &rawInstructions,
		MaxAttempts:     refOf(0), // unlimited
		ShowResultsMode: refOf(generated.ShowResultsImmediately),
		MaxScore:        refOf(100.0),
	})
	if created.GradingMethod != generated.GradingMethodHighest {
		t.Fatalf("default grading_method = %q, want highest", created.GradingMethod)
	}
	if !strings.Contains(created.Instructions, validMedia) || strings.Contains(created.Instructions, "script") || strings.Contains(created.Instructions, "evil.test") {
		t.Fatalf("sanitized instructions = %q", created.Instructions)
	}
	it.setSlots(t, c.teacher.token, created.Id, http.StatusOK,
		fixedSlot(q1.Id, 1), fixedSlot(q2.Id, 1), fixedSlot(q3.Id, 1), fixedSlot(q4.Id, 1))

	// 4. Teacher runs a preview attempt (score 100) — must NEVER enter gradebook or student aggregation.
	preview := decode[generated.Attempt](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: quizPath(created.Id, "preview"), token: c.teacher.token,
	}))
	it.save(t, c.teacher.token, preview.Id, http.StatusOK,
		answerTo(q1.Id, 1, generated.AnswerPayload{OptionId: refOf("a")}),
		answerTo(q2.Id, 1, generated.AnswerPayload{Value: refOf(true)}),
		answerTo(q3.Id, 1, generated.AnswerPayload{Value: refOf(true)}),
		answerTo(q4.Id, 1, generated.AnswerPayload{Value: refOf(true)}),
	)
	it.submitAttempt(t, c.teacher.token, preview.Id)

	// 5. Student takes 3 attempts with scores: Attempt 1 = 50, Attempt 2 = 100, Attempt 3 = 25.
	takeAttempt := func(rightCount int) generated.Attempt {
		att := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, created.Id, http.StatusCreated))
		optAns := "b"
		if rightCount >= 1 {
			optAns = "a"
		}
		b2 := rightCount >= 2
		b3 := rightCount >= 3
		b4 := rightCount >= 4
		it.save(t, c.student.token, att.Id, http.StatusOK,
			answerTo(q1.Id, 1, generated.AnswerPayload{OptionId: refOf(optAns)}),
			answerTo(q2.Id, 1, generated.AnswerPayload{Value: refOf(b2)}),
			answerTo(q3.Id, 1, generated.AnswerPayload{Value: refOf(b3)}),
			answerTo(q4.Id, 1, generated.AnswerPayload{Value: refOf(b4)}),
		)
		return it.submitAttempt(t, c.student.token, att.Id)
	}

	a1 := takeAttempt(2) // 50
	a2 := takeAttempt(4) // 100
	a3 := takeAttempt(1) // 25
	if a1.Score == nil || *a1.Score != 50 || a2.Score == nil || *a2.Score != 100 || a3.Score == nil || *a3.Score != 25 {
		t.Fatalf("attempt scores = %v, %v, %v; want 50, 100, 25", a1.Score, a2.Score, a3.Score)
	}

	matrix := func() generated.GradebookMatrix {
		return it.matrix(t, c.teacher.token, c.course.Id)
	}
	wantGradebookScore := func(label string, expected float64) {
		t.Helper()
		eventually(t, label, func() bool {
			m := matrix()
			item := sourceItem(m, created.Id)
			if item == nil {
				return false
			}
			cell := cellOf(m, c.student.ID, item.Id)
			return cell != nil && cell.RawScore != nil && math.Abs(*cell.RawScore-expected) < 0.01
		})
	}

	// Default grading_method='highest' -> 100.
	wantGradebookScore("highest across 50, 100, 25", 100)

	// Teacher preview must not create a grade entry for the teacher either.
	mNow := matrix()
	if item := sourceItem(mNow, created.Id); item == nil {
		t.Fatal("missing quiz grade item")
	} else if cellOf(mNow, c.teacher.ID, item.Id) != nil {
		t.Fatal("teacher preview polluted gradebook")
	}

	// 6. Switch grading_method via PATCH through average -> first -> last -> highest
	//    and confirm Gradebook updates accurately after each switch.
	setMethod := func(method generated.QuizGradingMethod) {
		updated := decode[generated.QuizDetail](t, it.expect(t, http.StatusOK, call{
			method: http.MethodPatch, path: quizPath(created.Id), token: c.teacher.token,
			body: generated.UpdateQuizRequest{GradingMethod: &method},
		}))
		if updated.GradingMethod != method {
			t.Fatalf("updated grading_method = %q, want %q", updated.GradingMethod, method)
		}
	}

	setMethod(generated.GradingMethodAverage)
	wantGradebookScore("average of 50, 100, 25 = 58.33", 58.33)

	setMethod(generated.GradingMethodFirst)
	wantGradebookScore("first attempt = 50", 50)

	setMethod(generated.GradingMethodLast)
	wantGradebookScore("last attempt = 25", 25)

	setMethod(generated.GradingMethodHighest)
	wantGradebookScore("back to highest = 100", 100)

	// 7. Invalid grading_method is rejected with 400.
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPatch, path: quizPath(created.Id), token: c.teacher.token,
		body: map[string]any{"grading_method": "median"},
	})

	// 8. Essay manual grading under grading_method='average' aggregates across attempts cleanly.
	essayQ := it.newQuestion(t, c.teacher.token, c.course.Id, generated.CreateQuestionRequest{
		Kind: generated.QuestionKindEssay, Prompt: "<p>Jelaskan konsep.</p>",
		Payload: generated.QuestionPayload{}, DefaultPoints: refOf(10.0),
	})
	avgMethod := generated.GradingMethodAverage
	essayQuiz := it.newQuiz(t, c, generated.CreateQuizRequest{
		Title:           "Kuis Esai Rata-Rata",
		MaxAttempts:     refOf(2),
		GradingMethod:   &avgMethod,
		ShowResultsMode: refOf(generated.ShowResultsImmediately),
		MaxScore:        refOf(100.0),
	})
	it.setSlots(t, c.teacher.token, essayQuiz.Id, http.StatusOK, fixedSlot(essayQ.Id, 1))

	gradeEssayAttempt := func(text string, pts float64) {
		att := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, essayQuiz.Id, http.StatusCreated))
		it.save(t, c.student.token, att.Id, http.StatusOK, answerTo(essayQ.Id, 1, generated.AnswerPayload{Text: refOf(text)}))
		submitted := it.submitAttempt(t, c.student.token, att.Id)
		if submitted.Status != generated.AttemptGrading {
			t.Fatalf("essay attempt status = %q, want grading", submitted.Status)
		}
		gradedView := decode[generated.Attempt](t, it.expect(t, http.StatusOK, call{
			method: http.MethodPut, path: attemptPath(att.Id, "responses", essayQ.Id.String(), "grade"),
			token: c.teacher.token,
			body:  generated.GradeResponseRequest{PointsAwarded: &pts, Feedback: refOf("Baik")},
		}))
		if gradedView.Status != generated.AttemptGraded {
			t.Fatalf("graded essay status = %q, want graded", gradedView.Status)
		}
	}

	gradeEssayAttempt("Jawaban 1", 6.0) // 60/100
	gradeEssayAttempt("Jawaban 2", 9.0) // 90/100 -> average = 75/100

	eventually(t, "essay average gradebook score = 75", func() bool {
		m := matrix()
		item := sourceItem(m, essayQuiz.Id)
		if item == nil {
			return false
		}
		cell := cellOf(m, c.student.ID, item.Id)
		return cell != nil && cell.RawScore != nil && math.Abs(*cell.RawScore-75) < 0.01
	})

	// Ensure QuizGraded constant stays referenced cleanly.
	if quiz.GradingMethodAverage != "average" {
		t.Fatal("unexpected GradingMethodAverage")
	}
}
