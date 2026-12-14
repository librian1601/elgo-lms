package api

// Integration tests for M6C-04 Live Exam Proctoring Dashboard against real
// PostgreSQL and Redis: quiz:proctor RBAC enforcement, cross-quiz isolation,
// multi-node Redis presence & progress sync, payload redaction (no answers or
// keys), extend-time + timer.sync broadcast, and force-submit + exam.force_submit
// broadcast + audit trail.

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
)

func (it *integration) openProctorSocket(t *testing.T, token string, quizID uuid.UUID) *websocket.Conn {
	t.Helper()
	ticket := decode[generated.RealtimeTicket](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: quizPath(quizID, "proctor", "ws-ticket"), token: token,
	}))
	if ticket.Path != quiz.ProctorSocketPath(quizID) || len(ticket.Subprotocols) != 2 ||
		ticket.Subprotocols[1] != realtime.TicketSubprotocolPrefix+ticket.Ticket ||
		time.Until(ticket.ExpiresAt) > realtime.TicketTTL {
		t.Fatalf("proctor ticket = %+v", ticket)
	}
	conn, status, err := it.dialExam(t, ticket.Path, http.Header{"Origin": {frontendOrigin}}, ticket.Subprotocols...)
	if err != nil {
		t.Fatalf("dial proctor = %d, %v", status, err)
	}
	if conn.Subprotocol() != realtime.Subprotocol {
		t.Errorf("proctor subprotocol = %q", conn.Subprotocol())
	}
	connected := payloadOf[realtime.ConnectedPayload](t, expectFrame(t, conn, realtime.TypeConnected))
	if len(connected.Rooms) != 1 || connected.Rooms[0] != realtime.ProctorRoom(quizID) {
		t.Fatalf("proctor rooms = %v, want [%s]", connected.Rooms, realtime.ProctorRoom(quizID))
	}
	// Single-use ticket must reject replay.
	if _, status, err = it.dialExam(t, ticket.Path, http.Header{"Origin": {frontendOrigin}}, ticket.Subprotocols...); err == nil ||
		status != http.StatusUnauthorized {
		t.Errorf("second use of proctor ticket = %d, %v", status, err)
	}
	return conn
}

// expectProctorFrame reads from a proctoring WS until a message of wantType
// arrives (ignoring earlier presence/progress notifications), returning both
// the decoded envelope and raw JSON bytes so callers can verify redaction.
func expectProctorFrame(t *testing.T, conn *websocket.Conn, wantType realtime.MessageType) (realtime.Message, []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatalf("waiting for proctor frame %s: %v", wantType, err)
		}
		var msg realtime.Message
		if err = json.Unmarshal(data, &msg); err != nil {
			t.Fatalf("decode proctor frame %s: %v", data, err)
		}
		if msg.Type == wantType {
			return msg, data
		}
	}
}

// expectTimerSyncWithDeadline waits on a learner exam WS for a timer.sync frame
// whose deadline is at or after minDeadline (skipping routine heartbeat ticks).
func expectTimerSyncWithDeadline(t *testing.T, conn *websocket.Conn, minDeadline time.Time) realtime.TimerSyncPayload {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatalf("waiting for extended timer.sync >= %s: %v", minDeadline, err)
		}
		var msg realtime.Message
		if err = json.Unmarshal(data, &msg); err != nil {
			t.Fatalf("decode timer frame %s: %v", data, err)
		}
		if msg.Type != realtime.TypeTimerSync {
			continue
		}
		payload := payloadOf[realtime.TimerSyncPayload](t, msg)
		if !payload.DeadlineAt.Before(minDeadline) {
			return payload
		}
	}
}

func TestIntegrationQuizProctoringLiveLifecycle(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	otherClass := newQuizClassroom(t, it)

	// Set student email_visibility to hidden to verify proctor snapshot respects privacy.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: "/api/v1/account/profile", token: c.student.token,
		body: map[string]any{"email_visibility": "hidden"},
	})

	q1 := it.newQuestion(t, c.teacher.token, c.course.Id, generated.CreateQuestionRequest{
		Kind: generated.QuestionKindMcq, Prompt: "Secret exam stem 999",
		Payload: generated.QuestionPayload{Options: choices("a", "b"), CorrectOptionId: refOf("a")},
	})
	q2 := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("Second statement", true))

	timedQuiz := it.newQuiz(t, c, generated.CreateQuizRequest{
		Title: "UTS Matematika", TimeLimitSeconds: refOf(1800),
	})
	it.setQuestions(t, c.teacher.token, timedQuiz.Id, http.StatusOK, entry{id: q1.Id}, entry{id: q2.Id})

	untimedQuiz := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Latihan Tanpa Batas"})
	it.setQuestions(t, c.teacher.token, untimedQuiz.Id, http.StatusOK, entry{id: q2.Id})

	otherQuiz := it.newQuiz(t, otherClass, generated.CreateQuizRequest{
		Title: "Kelas Lain", TimeLimitSeconds: refOf(600),
	})
	otherQ := it.newQuestion(t, otherClass.teacher.token, otherClass.course.Id, trueFalse("Other?", true))
	it.setQuestions(t, otherClass.teacher.token, otherQuiz.Id, http.StatusOK, entry{id: otherQ.Id})

	// Student starts attempt on timedQuiz and untimedQuiz; other student starts on otherQuiz.
	attempt := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, timedQuiz.Id, http.StatusCreated))
	if attempt.DeadlineAt == nil {
		t.Fatalf("expected timed attempt deadline")
	}
	untimedAttempt := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, untimedQuiz.Id, http.StatusCreated))
	otherAttempt := decode[generated.Attempt](t, it.startAttempt(t, otherClass.student.token, otherQuiz.Id, http.StatusCreated))

	// ---- 1. RBAC & Cross-Course Isolation ----
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodGet, path: quizPath(timedQuiz.Id, "proctor"), token: c.student.token,
	})
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: quizPath(timedQuiz.Id, "proctor", "ws-ticket"), token: c.student.token,
	})
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: quizPath(timedQuiz.Id, "proctor", "attempts", attempt.Id.String(), "force-submit"),
		token: c.student.token, body: generated.ProctorForceSubmitRequest{},
	})
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: quizPath(timedQuiz.Id, "proctor", "attempts", attempt.Id.String(), "extend-time"),
		token: c.student.token, body: generated.ProctorExtendTimeRequest{ExtendMinutes: 10},
	})
	// Direct WS upgrade to proctor room with student bearer token is refused 403.
	if _, status, err := it.dialExam(t, quiz.ProctorSocketPath(timedQuiz.Id), http.Header{
		"Origin":        {frontendOrigin},
		"Authorization": {"Bearer " + c.student.token},
	}, realtime.Subprotocol); err == nil || status != http.StatusForbidden {
		t.Errorf("student direct WS to proctor room = %d, %v; want 403", status, err)
	}
	// Teacher from another course is refused 403 on timedQuiz.
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodGet, path: quizPath(timedQuiz.Id, "proctor"), token: otherClass.teacher.token,
	})
	// Cross-quiz attemptId on timedQuiz returns 404.
	it.expect(t, http.StatusNotFound, call{
		method: http.MethodPost, path: quizPath(timedQuiz.Id, "proctor", "attempts", otherAttempt.Id.String(), "force-submit"),
		token: c.teacher.token, body: generated.ProctorForceSubmitRequest{},
	})
	it.expect(t, http.StatusNotFound, call{
		method: http.MethodPost, path: quizPath(timedQuiz.Id, "proctor", "attempts", otherAttempt.Id.String(), "extend-time"),
		token: c.teacher.token, body: generated.ProctorExtendTimeRequest{ExtendMinutes: 5},
	})
	// System admin holds quiz:proctor globally and can read snapshot.
	it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: quizPath(timedQuiz.Id, "proctor"), token: c.admin.token,
	})

	// ---- 2. Live Presence, Tab Hidden & Progress (No Answers/Keys Leaked) ----
	proctorConn := it.openProctorSocket(t, c.teacher.token, timedQuiz.Id)
	studentConn := it.openExam(t, c.student.token, attempt.Id)

	// Proctor observes student coming online.
	presMsg, presRaw := expectProctorFrame(t, proctorConn, realtime.TypeProctorPresence)
	var presPayload struct {
		AttemptID uuid.UUID `json:"attempt_id"`
		Presence  string    `json:"presence"`
		TabState  string    `json:"tab_state"`
	}
	if err := json.Unmarshal(presMsg.Payload, &presPayload); err != nil {
		t.Fatalf("unmarshal presence: %v", err)
	}
	if presPayload.AttemptID != attempt.Id || presPayload.Presence != quiz.ProctorPresenceOnline || presPayload.TabState != quiz.ProctorTabVisible {
		t.Errorf("connect presence = %+v", presPayload)
	}
	assertHidden(t, presRaw)

	// Student switches tab -> proctor observes tab_hidden & tab_hidden_count=1.
	sendFrame(t, studentConn, map[string]any{
		"type":    realtime.TypePresence,
		"room":    realtime.AttemptRoom(attempt.Id),
		"payload": realtime.PresencePayload{Event: "tab_hidden"},
	})
	tabMsg, _ := expectProctorFrame(t, proctorConn, realtime.TypeProctorPresence)
	var tabPayload struct {
		AttemptID      uuid.UUID `json:"attempt_id"`
		TabState       string    `json:"tab_state"`
		TabHiddenCount int       `json:"tab_hidden_count"`
	}
	if err := json.Unmarshal(tabMsg.Payload, &tabPayload); err != nil {
		t.Fatalf("unmarshal tab_hidden: %v", err)
	}
	if tabPayload.AttemptID != attempt.Id || tabPayload.TabState != quiz.ProctorTabHidden || tabPayload.TabHiddenCount != 1 {
		t.Errorf("tab_hidden presence = %+v", tabPayload)
	}

	// Student saves an answer over exam WS -> proctor receives proctor.progress without answer text or keys.
	ack := autosave(t, studentConn, attempt.Id, answerTo(q1.Id, 1, generated.AnswerPayload{OptionId: refOf("a")}))
	if ack.Seq != 1 {
		t.Fatalf("autosave ack = %+v", ack)
	}
	progMsg, progRaw := expectProctorFrame(t, proctorConn, realtime.TypeProctorProgress)
	var progPayload struct {
		AttemptID      uuid.UUID `json:"attempt_id"`
		AnsweredCount  int       `json:"answered_count"`
		TotalQuestions int       `json:"total_questions"`
	}
	if err := json.Unmarshal(progMsg.Payload, &progPayload); err != nil {
		t.Fatalf("unmarshal progress: %v", err)
	}
	if progPayload.AttemptID != attempt.Id || progPayload.AnsweredCount != 1 || progPayload.TotalQuestions != 2 {
		t.Errorf("proctor.progress = %+v", progPayload)
	}
	assertHidden(t, progRaw)
	if strings.Contains(string(progRaw), "option_id") || strings.Contains(string(progRaw), "Secret exam stem") {
		t.Errorf("proctor.progress leaked answer/stem: %s", progRaw)
	}

	// Snapshot reflects live online status, tab_hidden_count, answered_count, and hides student email.
	snapReply := it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: quizPath(timedQuiz.Id, "proctor"), token: c.teacher.token,
	})
	assertHidden(t, snapReply.body)
	if strings.Contains(string(snapReply.body), c.student.Email) {
		t.Errorf("proctor snapshot leaked hidden student email")
	}
	snap := decode[generated.QuizProctorSnapshot](t, snapReply)
	if snap.Summary.InProgressCount != 1 || snap.Summary.OnlineCount != 1 || snap.Summary.OfflineCount != 0 || snap.Summary.SubmittedCount != 0 {
		t.Errorf("summary = %+v", snap.Summary)
	}
	if len(snap.Attempts) != 1 || snap.Attempts[0].AnsweredCount != 1 || snap.Attempts[0].TotalQuestions != 2 ||
		snap.Attempts[0].Presence != generated.ProctorPresenceOnline || snap.Attempts[0].TabHiddenCount != 1 ||
		snap.Attempts[0].User == nil || snap.Attempts[0].User.Email != nil {
		t.Errorf("attempt row = %+v", snap.Attempts)
	}

	// ---- 3. Extend Time (+15m) + Validation + Timer Sync ----
	// Reject invalid extend_minutes (0 / 121) and untimed attempt.
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPost, path: quizPath(timedQuiz.Id, "proctor", "attempts", attempt.Id.String(), "extend-time"),
		token: c.teacher.token, body: generated.ProctorExtendTimeRequest{ExtendMinutes: 0},
	})
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPost, path: quizPath(timedQuiz.Id, "proctor", "attempts", attempt.Id.String(), "extend-time"),
		token: c.teacher.token, body: generated.ProctorExtendTimeRequest{ExtendMinutes: 121},
	})
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPost, path: quizPath(untimedQuiz.Id, "proctor", "attempts", untimedAttempt.Id.String(), "extend-time"),
		token: c.teacher.token, body: generated.ProctorExtendTimeRequest{ExtendMinutes: 10},
	}), quiz.CodeAttemptNoDeadline)

	oldDeadline := attempt.DeadlineAt.UTC()
	extendResp := decode[generated.ProctorActionResponse](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: quizPath(timedQuiz.Id, "proctor", "attempts", attempt.Id.String(), "extend-time"),
		token: c.teacher.token,
		body: generated.ProctorExtendTimeRequest{
			ExtendMinutes: 15,
			Reason:        refOf("Kendala koneksi lab"),
		},
	}))
	expectedMinDeadline := oldDeadline.Add(15*time.Minute - time.Second)
	if extendResp.DeadlineAt == nil || extendResp.DeadlineAt.Before(expectedMinDeadline) {
		t.Fatalf("extended deadline = %v, want >= %v", extendResp.DeadlineAt, expectedMinDeadline)
	}
	if extendResp.Action.Action != generated.ProctorActionExtendTime || extendResp.Action.DeltaSeconds != 900 ||
		extendResp.Action.Reason != "Kendala koneksi lab" {
		t.Errorf("extend action = %+v", extendResp.Action)
	}

	// Student WS receives updated timer.sync with the extended deadline.
	synced := expectTimerSyncWithDeadline(t, studentConn, expectedMinDeadline)
	if synced.DeadlineAt.Before(expectedMinDeadline) {
		t.Errorf("student timer.sync deadline = %s, want >= %s", synced.DeadlineAt, expectedMinDeadline)
	}
	// Proctor WS receives proctor.action broadcast.
	actMsg, _ := expectProctorFrame(t, proctorConn, realtime.TypeProctorAction)
	var actWire struct {
		Action       string `json:"action"`
		DeltaSeconds int32  `json:"delta_seconds"`
		Reason       string `json:"reason"`
	}
	if err := json.Unmarshal(actMsg.Payload, &actWire); err != nil {
		t.Fatalf("unmarshal proctor.action: %v", err)
	}
	if actWire.Action != quiz.ProctorActionExtendTime || actWire.DeltaSeconds != 900 || actWire.Reason != "Kendala koneksi lab" {
		t.Errorf("proctor.action wire = %+v", actWire)
	}

	// ---- 4. Force Submit Single Attempt + Audit + Conflict on Repeat ----
	proctorEvents := it.events(quiz.EventProctorAction)
	forceResp := decode[generated.ProctorActionResponse](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: quizPath(timedQuiz.Id, "proctor", "attempts", attempt.Id.String(), "force-submit"),
		token: c.teacher.token,
		body:  generated.ProctorForceSubmitRequest{Reason: refOf("Pelanggaran tata tertib")},
	}))
	if forceResp.Status != generated.AttemptGraded || forceResp.SubmittedAt == nil ||
		forceResp.Action.Action != generated.ProctorActionForceSubmit || forceResp.Action.Reason != "Pelanggaran tata tertib" {
		t.Fatalf("force-submit response = %+v", forceResp)
	}

	// Student WS receives exam.force_submit immediately.
	studentForce := payloadOf[realtime.ForceSubmitPayload](t, expectFrame(t, studentConn, realtime.TypeForceSubmit))
	if studentForce.AttemptID != attempt.Id || studentForce.Reason != realtime.ReasonInstructor {
		t.Errorf("student exam.force_submit = %+v", studentForce)
	}

	// Proctor WS receives proctor.submitted and proctor.action.
	subMsg, _ := expectProctorFrame(t, proctorConn, realtime.TypeProctorSubmitted)
	var subWire struct {
		AttemptID    uuid.UUID `json:"attempt_id"`
		Status       string    `json:"status"`
		SubmitReason string    `json:"submit_reason"`
	}
	if err := json.Unmarshal(subMsg.Payload, &subWire); err != nil {
		t.Fatalf("unmarshal proctor.submitted: %v", err)
	}
	if subWire.AttemptID != attempt.Id || subWire.Status != quiz.StatusGraded || subWire.SubmitReason != quiz.ReasonInstructor {
		t.Errorf("proctor.submitted wire = %+v", subWire)
	}
	actForceMsg, _ := expectProctorFrame(t, proctorConn, realtime.TypeProctorAction)
	if err := json.Unmarshal(actForceMsg.Payload, &actWire); err != nil {
		t.Fatalf("unmarshal force proctor.action: %v", err)
	}
	if actWire.Action != quiz.ProctorActionForceSubmit || actWire.Reason != "Pelanggaran tata tertib" {
		t.Errorf("force proctor.action wire = %+v", actWire)
	}

	// Event bus emitted ProctorActionRecorded.
	recordedEvent, ok := nextEvent(t, proctorEvents).(quiz.ProctorActionRecorded)
	if !ok || recordedEvent.AttemptID != attempt.Id || recordedEvent.Action != quiz.ProctorActionForceSubmit {
		t.Errorf("ProctorActionRecorded event = %+v", recordedEvent)
	}

	// Repeating force-submit or extend-time on the closed attempt returns 409 attempt_closed.
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPost, path: quizPath(timedQuiz.Id, "proctor", "attempts", attempt.Id.String(), "force-submit"),
		token: c.teacher.token, body: generated.ProctorForceSubmitRequest{},
	}), quiz.CodeAttemptClosed)
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPost, path: quizPath(timedQuiz.Id, "proctor", "attempts", attempt.Id.String(), "extend-time"),
		token: c.teacher.token, body: generated.ProctorExtendTimeRequest{ExtendMinutes: 5},
	}), quiz.CodeAttemptClosed)

	// Final snapshot reflects 1 submitted attempt and both audit actions in newest-first order.
	finalSnap := decode[generated.QuizProctorSnapshot](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: quizPath(timedQuiz.Id, "proctor"), token: c.teacher.token,
	}))
	if finalSnap.Summary.InProgressCount != 0 || finalSnap.Summary.SubmittedCount != 1 {
		t.Errorf("final summary = %+v", finalSnap.Summary)
	}
	if len(finalSnap.RecentActions) != 2 ||
		finalSnap.RecentActions[0].Action != generated.ProctorActionForceSubmit ||
		finalSnap.RecentActions[1].Action != generated.ProctorActionExtendTime {
		t.Errorf("recent actions = %+v", finalSnap.RecentActions)
	}

	// ---- 5. Disconnect Presence Transition ----
	// Verify closing student's exam socket on untimedAttempt increments disconnect_count & transitions offline.
	untimedProctor := it.openProctorSocket(t, c.teacher.token, untimedQuiz.Id)
	untimedStudent := it.openExam(t, c.student.token, untimedAttempt.Id)
	expectProctorFrame(t, untimedProctor, realtime.TypeProctorPresence)
	if closeErr := untimedStudent.Close(websocket.StatusNormalClosure, "done"); closeErr != nil {
		t.Logf("close student ws: %v", closeErr)
	}
	discMsg, _ := expectProctorFrame(t, untimedProctor, realtime.TypeProctorPresence)
	var discWire struct {
		AttemptID       uuid.UUID `json:"attempt_id"`
		Presence        string    `json:"presence"`
		DisconnectCount int       `json:"disconnect_count"`
	}
	if err := json.Unmarshal(discMsg.Payload, &discWire); err != nil {
		t.Fatalf("unmarshal disconnect presence: %v", err)
	}
	if discWire.AttemptID != untimedAttempt.Id || discWire.Presence != quiz.ProctorPresenceOffline || discWire.DisconnectCount != 1 {
		t.Errorf("disconnect presence = %+v", discWire)
	}
}
