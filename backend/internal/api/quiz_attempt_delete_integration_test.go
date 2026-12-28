package api

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
)

func TestIntegrationQuizAttemptDeleteAndGradebookSync(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)

	// Enable completion tracking on the course so we can verify completion reverts
	// when all graded attempts are removed.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: coursePath(c.course.Id), token: c.teacher.token,
		body: map[string]any{"completion_enabled": true},
	})

	q1 := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("1+1=2?", true))
	q2 := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("2+2=4?", true))
	q3 := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("3+3=6?", true))
	q4 := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("4+4=8?", true))

	quizA := it.newQuiz(t, c, generated.CreateQuizRequest{
		Title:           "Kuis Hapus Percobaan",
		MaxAttempts:     refOf(0),
		ShowResultsMode: refOf(generated.ShowResultsImmediately),
		MaxScore:        refOf(100.0),
	})
	it.setSlots(t, c.teacher.token, quizA.Id, http.StatusOK,
		fixedSlot(q1.Id, 1), fixedSlot(q2.Id, 1), fixedSlot(q3.Id, 1), fixedSlot(q4.Id, 1))

	// Configure automatic completion rule requiring a grade >= 50%.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: "/api/v1/activities/" + quizA.Id.String() + "/completion-rule",
		token: c.teacher.token,
		body: map[string]any{
			"mode":              "auto",
			"require_grade":     true,
			"min_grade_percent": 50.0,
		},
	})

	// Second quiz for cross-quiz ownership isolation tests.
	quizB := it.newQuiz(t, c, generated.CreateQuizRequest{
		Title:           "Kuis Lain",
		MaxAttempts:     refOf(0),
		ShowResultsMode: refOf(generated.ShowResultsImmediately),
		MaxScore:        refOf(100.0),
	})
	it.setSlots(t, c.teacher.token, quizB.Id, http.StatusOK, fixedSlot(q1.Id, 1))

	takeQuizA := func(right int) generated.Attempt {
		att := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, quizA.Id, http.StatusCreated))
		it.save(t, c.student.token, att.Id, http.StatusOK,
			answerTo(q1.Id, 1, generated.AnswerPayload{Value: refOf(right >= 1)}),
			answerTo(q2.Id, 1, generated.AnswerPayload{Value: refOf(right >= 2)}),
			answerTo(q3.Id, 1, generated.AnswerPayload{Value: refOf(right >= 3)}),
			answerTo(q4.Id, 1, generated.AnswerPayload{Value: refOf(right >= 4)}),
		)
		return it.submitAttempt(t, c.student.token, att.Id)
	}

	// Take 4 attempts on quizA: scores 25, 100, 50, 75.
	a1 := takeQuizA(1) // 25
	a2 := takeQuizA(4) // 100
	a3 := takeQuizA(2) // 50
	a4 := takeQuizA(3) // 75

	// Take 1 attempt on quizB.
	bAtt := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, quizB.Id, http.StatusCreated))
	it.save(t, c.student.token, bAtt.Id, http.StatusOK, answerTo(q1.Id, 1, generated.AnswerPayload{Value: refOf(true)}))
	bAtt = it.submitAttempt(t, c.student.token, bAtt.Id)

	wantScore := func(label string, expected float64) {
		t.Helper()
		eventually(t, label, func() bool {
			m := it.matrix(t, c.teacher.token, c.course.Id)
			item := sourceItem(m, quizA.Id)
			if item == nil {
				return false
			}
			cell := cellOf(m, c.student.ID, item.Id)
			return cell != nil && cell.RawScore != nil && math.Abs(*cell.RawScore-expected) < 0.01
		})
	}
	wantCleared := func(label string) {
		t.Helper()
		eventually(t, label, func() bool {
			m := it.matrix(t, c.teacher.token, c.course.Id)
			item := sourceItem(m, quizA.Id)
			if item == nil {
				return true
			}
			cell := cellOf(m, c.student.ID, item.Id)
			return cell == nil || cell.RawScore == nil
		})
	}
	setMethod := func(method generated.QuizGradingMethod) {
		it.expect(t, http.StatusOK, call{
			method: http.MethodPatch, path: quizPath(quizA.Id), token: c.teacher.token,
			body: generated.UpdateQuizRequest{GradingMethod: &method},
		})
	}

	// Verify initial highest score = 100 and completion = completed.
	wantScore("initial highest = 100", 100)
	eventually(t, "quiz completion completed", func() bool {
		cc := decode[generated.CourseCompletionSummary](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: coursePath(c.course.Id, "completion"), token: c.student.token,
		}))
		for _, item := range cc.Activities {
			if item.ActivityId == quizA.Id {
				return item.Status == generated.CompletionStatusCompleted
			}
		}
		return false
	})

	// 1. Security: student is rejected with 403 on single and bulk delete.
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodDelete, path: quizPath(quizA.Id, "attempts", a1.Id.String()), token: c.student.token,
	})
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: quizPath(quizA.Id, "attempts", "bulk-delete"), token: c.student.token,
		body: generated.BulkDeleteQuizAttemptsRequest{AttemptIds: []uuid.UUID{a1.Id}},
	})

	// 2. Security: cross-quiz attempt IDs in bulk-delete are rejected atomically (0 rows deleted).
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPost, path: quizPath(quizA.Id, "attempts", "bulk-delete"), token: c.teacher.token,
		body: generated.BulkDeleteQuizAttemptsRequest{AttemptIds: []uuid.UUID{a2.Id, bAtt.Id}},
	})
	var respCount int64
	if err := it.pool.QueryRow(t.Context(), "SELECT COUNT(*) FROM quiz_attempts WHERE id = ANY($1)", []uuid.UUID{a2.Id, bAtt.Id}).Scan(&respCount); err != nil {
		t.Fatalf("count attempts after cross-quiz reject: %v", err)
	}
	if respCount != 2 {
		t.Fatalf("cross-quiz reject deleted rows: remaining=%d, want 2", respCount)
	}

	// 3. Single delete under grading_method='highest': delete a2 (100) -> highest recalculates to 75 (a4).
	singleRes := decode[generated.DeleteQuizAttemptsResponse](t, it.expect(t, http.StatusOK, call{
		method: http.MethodDelete, path: quizPath(quizA.Id, "attempts", a2.Id.String()), token: c.teacher.token,
	}))
	if singleRes.DeletedCount != 1 || singleRes.TerminatedActiveCount != 0 {
		t.Fatalf("single delete result = %+v, want deleted_count=1 terminated_active_count=0", singleRes)
	}
	if err := it.pool.QueryRow(t.Context(), "SELECT COUNT(*) FROM quiz_responses WHERE attempt_id = $1", a2.Id).Scan(&respCount); err != nil {
		t.Fatalf("count responses for deleted attempt: %v", err)
	}
	if respCount != 0 {
		t.Fatalf("quiz_responses for deleted attempt = %d, want 0", respCount)
	}
	wantScore("highest after deleting 100 -> 75", 75)

	// 4. Switch to 'last' (currently a4 = 75), delete a4 -> last recalculates to 50 (a3).
	setMethod(generated.GradingMethodLast)
	wantScore("last before deleting a4 -> 75", 75)
	it.expect(t, http.StatusOK, call{
		method: http.MethodDelete, path: quizPath(quizA.Id, "attempts", a4.Id.String()), token: c.teacher.token,
	})
	wantScore("last after deleting a4 -> 50", 50)

	// 5. Switch to 'average' (remaining a1=25, a3=50 -> average 37.50).
	setMethod(generated.GradingMethodAverage)
	wantScore("average of 25 and 50 -> 37.50", 37.50)

	// 6. Bulk delete remaining attempts [a1, a3] (with duplicate ID to test deduplication):
	//    verifies quiz_responses cleaned, gradebook entry cleared, and completion reverted to incomplete.
	bulkRes := decode[generated.DeleteQuizAttemptsResponse](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: quizPath(quizA.Id, "attempts", "bulk-delete"), token: c.teacher.token,
		body: generated.BulkDeleteQuizAttemptsRequest{AttemptIds: []uuid.UUID{a1.Id, a3.Id, a1.Id}},
	}))
	if bulkRes.DeletedCount != 2 || bulkRes.TerminatedActiveCount != 0 {
		t.Fatalf("bulk delete result = %+v, want deleted_count=2 terminated_active_count=0", bulkRes)
	}
	if err := it.pool.QueryRow(t.Context(), "SELECT COUNT(*) FROM quiz_responses WHERE attempt_id = ANY($1)", []uuid.UUID{a1.Id, a3.Id}).Scan(&respCount); err != nil {
		t.Fatalf("count remaining responses: %v", err)
	}
	if respCount != 0 {
		t.Fatalf("remaining quiz_responses = %d, want 0", respCount)
	}
	wantCleared("gradebook cleared after deleting all attempts")
	eventually(t, "quiz completion reverted to incomplete", func() bool {
		cc := decode[generated.CourseCompletionSummary](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: coursePath(c.course.Id, "completion"), token: c.student.token,
		}))
		for _, item := range cc.Activities {
			if item.ActivityId == quizA.Id {
				return item.Status == generated.CompletionStatusIncomplete
			}
		}
		return false
	})
}

func TestIntegrationQuizAttemptDeleteInProgressGuardAndRealtimeTermination(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)

	q1 := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("Realtime check?", true))
	qz := it.newQuiz(t, c, generated.CreateQuizRequest{
		Title:            "Kuis Aktif Live",
		TimeLimitSeconds: refOf(1800),
		MaxAttempts:      refOf(1),
		ShowResultsMode:  refOf(generated.ShowResultsImmediately),
		MaxScore:         refOf(100.0),
	})
	it.setSlots(t, c.teacher.token, qz.Id, http.StatusOK, fixedSlot(q1.Id, 1))

	att := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, qz.Id, http.StatusCreated))
	if att.Status != generated.AttemptInProgress {
		t.Fatalf("attempt status = %q, want in_progress", att.Status)
	}

	// Connect student live exam WebSocket.
	examConn := it.openExam(t, c.student.token, att.Id)
	t.Cleanup(func() {
		if closeErr := examConn.CloseNow(); closeErr != nil {
			t.Logf("close exam ws: %v", closeErr)
		}
	})

	// 1. Single & bulk delete without force_active are rejected with 409 active_attempts_present.
	conflictSingle := decode[generated.ProblemDetail](t, it.expect(t, http.StatusConflict, call{
		method: http.MethodDelete, path: quizPath(qz.Id, "attempts", att.Id.String()), token: c.teacher.token,
	}))
	if conflictSingle.Code != quiz.CodeActiveAttemptsPresent {
		t.Fatalf("single conflict code = %q, want %s", conflictSingle.Code, quiz.CodeActiveAttemptsPresent)
	}
	if conflictSingle.Details == nil || (*conflictSingle.Details)["active_count"] != "1" {
		t.Fatalf("single conflict details = %v, want active_count=1", conflictSingle.Details)
	}

	conflictBulk := decode[generated.ProblemDetail](t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPost, path: quizPath(qz.Id, "attempts", "bulk-delete"), token: c.teacher.token,
		body: generated.BulkDeleteQuizAttemptsRequest{AttemptIds: []uuid.UUID{att.Id}},
	}))
	if conflictBulk.Code != quiz.CodeActiveAttemptsPresent {
		t.Fatalf("bulk conflict code = %q, want %s", conflictBulk.Code, quiz.CodeActiveAttemptsPresent)
	}

	// 2. Delete with force_active=true terminates student's live WebSocket cleanly and deletes the row.
	force := true
	delRes := decode[generated.DeleteQuizAttemptsResponse](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: quizPath(qz.Id, "attempts", "bulk-delete"), token: c.teacher.token,
		body: generated.BulkDeleteQuizAttemptsRequest{AttemptIds: []uuid.UUID{att.Id}, ForceActive: &force},
	}))
	if delRes.DeletedCount != 1 || delRes.TerminatedActiveCount != 1 {
		t.Fatalf("force delete result = %+v, want deleted_count=1 terminated_active_count=1", delRes)
	}

	// Student WebSocket receives exam.attempt_deleted frame followed by normal closure.
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	gotDeletedFrame := false
	for {
		_, data, err := examConn.Read(ctx)
		if err != nil {
			if websocket.CloseStatus(err) == websocket.StatusNormalClosure {
				break
			}
			t.Fatalf("unexpected WS read error (gotDeletedFrame=%v): %v", gotDeletedFrame, err)
		}
		var msg realtime.Message
		if uErr := json.Unmarshal(data, &msg); uErr != nil {
			t.Fatalf("decode WS frame: %v", uErr)
		}
		if msg.Type == realtime.TypeAttemptDeleted {
			payload := payloadOf[realtime.AttemptDeletedPayload](t, msg)
			if payload.AttemptID != att.Id || payload.Reason != realtime.ReasonDeleted {
				t.Fatalf("unexpected attempt_deleted payload: %+v", payload)
			}
			gotDeletedFrame = true
		}
	}
	if !gotDeletedFrame {
		t.Fatal("student WebSocket closed without receiving exam.attempt_deleted frame")
	}

	// Attempt is gone from DB.
	it.expect(t, http.StatusNotFound, call{
		method: http.MethodGet, path: attemptPath(att.Id), token: c.student.token,
	})
}
