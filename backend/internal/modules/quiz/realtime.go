package quiz

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
)

// attemptRoomPrefix starts the rooms that realtime.AttemptRoom names.
const attemptRoomPrefix = "attempt:"

// CodeInvalidAnswer is the realtime error code of a rejected autosave.
const CodeInvalidAnswer = "invalid_answer"

type trackedExamConn struct {
	AttemptID uuid.UUID
	QuizID    uuid.UUID
	UserID    uuid.UUID
}

// Live connects the quiz module to the realtime hub: it chooses the rooms of
// the exam WebSocket, reports the exam timers, stores autosaved answers, and
// updates multi-node Redis presence for live proctoring.
type Live struct {
	service *Service
	conns   *sync.Map
}

var (
	_ realtime.RoomResolver   = Live{}
	_ realtime.DeadlineSource = Live{}
)

// NewLive creates a Live.
func NewLive(service *Service) Live {
	return Live{service: service, conns: &sync.Map{}}
}

// Hooks returns the callbacks to install with realtime.Hub.SetHooks.
func (l Live) Hooks() realtime.Hooks {
	return realtime.Hooks{
		OnConnect:    l.onConnect,
		OnDisconnect: l.onDisconnect,
		OnMessage:    l.onMessage,
		OnAutosave:   l.autosave,
	}
}

// ResolveRooms implements realtime.RoomResolver for SocketRoute: the owner of
// an attempt in progress, or a grader of its quiz, follows the attempt and the
// quiz. Students never join ProctorRoom.
func (l Live) ResolveRooms(ctx context.Context, userID uuid.UUID, r *http.Request) ([]string, error) {
	attemptID, err := uuid.Parse(chi.URLParam(r, "attemptId"))
	if err != nil {
		return nil, fmt.Errorf("quiz.ResolveRooms: %w", apperr.ErrNotFound)
	}
	attempt, err := l.service.store.GetAttempt(ctx, attemptID)
	if err != nil {
		return nil, fmt.Errorf("quiz.ResolveRooms: %w", err)
	}
	if attempt.UserID == userID {
		if attempt.Status != StatusInProgress {
			return nil, apperr.Conflict(CodeAttemptClosed, "the attempt is closed")
		}
	} else if _, err = l.service.privileged(ctx, userID, attempt.QuizID, CapGrade); err != nil {
		return nil, fmt.Errorf("quiz.ResolveRooms: %w", err)
	}
	return []string{realtime.AttemptRoom(attempt.ID), realtime.QuizRoom(attempt.QuizID)}, nil
}

// ProctorLive connects the dedicated proctoring WebSocket endpoint
// (/api/v1/ws/quizzes/{quizId}/proctor) to ProctorRoom(quizID).
type ProctorLive struct {
	service *Service
}

var _ realtime.RoomResolver = ProctorLive{}

// NewProctorLive creates a ProctorLive RoomResolver.
func NewProctorLive(service *Service) ProctorLive {
	return ProctorLive{service: service}
}

// ResolveRooms implements realtime.RoomResolver for ProctorSocketRoute.
// Only holders of quiz:proctor may join ProctorRoom; students are refused 403.
func (p ProctorLive) ResolveRooms(ctx context.Context, userID uuid.UUID, r *http.Request) ([]string, error) {
	quizID, err := uuid.Parse(chi.URLParam(r, "quizId"))
	if err != nil {
		return nil, fmt.Errorf("quiz.ProctorLive.ResolveRooms: %w", apperr.ErrNotFound)
	}
	if _, err = p.service.privileged(ctx, userID, quizID, CapProctor); err != nil {
		return nil, fmt.Errorf("quiz.ProctorLive.ResolveRooms: %w", err)
	}
	return []string{realtime.ProctorRoom(quizID)}, nil
}

func (l Live) onConnect(ctx context.Context, conn realtime.ConnInfo) {
	attemptID, ok := firstAttemptRoom(conn.Rooms)
	if !ok {
		return
	}
	attempt, err := l.service.store.GetAttempt(ctx, attemptID)
	if err != nil || attempt.UserID != conn.UserID || attempt.IsPreview {
		// Only track learner connections as exam presence (not staff viewing an
		// attempt, nor a teacher's preview).
		return
	}
	tracked := trackedExamConn{AttemptID: attempt.ID, QuizID: attempt.QuizID, UserID: attempt.UserID}
	if l.conns != nil {
		l.conns.Store(conn.ID, tracked)
	}
	if l.service.presence == nil {
		return
	}
	snap, err := l.service.presence.MarkConnected(ctx, tracked.AttemptID, conn.ID, l.service.clock())
	if err != nil {
		l.service.logger.WarnContext(ctx, "mark exam presence connected",
			slog.String("attempt_id", tracked.AttemptID.String()), slog.Any("error", err))
		return
	}
	l.service.publishProctorPresence(ctx, tracked.QuizID, tracked.AttemptID, tracked.UserID, snap)
}

func (l Live) onDisconnect(ctx context.Context, conn realtime.ConnInfo) {
	if l.conns == nil {
		return
	}
	raw, loaded := l.conns.LoadAndDelete(conn.ID)
	if !loaded {
		return
	}
	tracked, ok := raw.(trackedExamConn)
	if !ok || l.service.presence == nil {
		return
	}
	snap, err := l.service.presence.MarkDisconnected(ctx, tracked.AttemptID, conn.ID, l.service.clock())
	if err != nil {
		l.service.logger.WarnContext(ctx, "mark exam presence disconnected",
			slog.String("attempt_id", tracked.AttemptID.String()), slog.Any("error", err))
		return
	}
	l.service.publishProctorPresence(ctx, tracked.QuizID, tracked.AttemptID, tracked.UserID, snap)
}

func (l Live) onMessage(ctx context.Context, conn realtime.ConnInfo, msg realtime.Message) {
	if l.conns == nil || l.service.presence == nil {
		return
	}
	raw, ok := l.conns.Load(conn.ID)
	if !ok {
		return
	}
	tracked, ok := raw.(trackedExamConn)
	if !ok {
		return
	}
	now := l.service.clock()
	switch msg.Type {
	case realtime.TypePing, realtime.TypeAutosave:
		if _, err := l.service.presence.Touch(ctx, tracked.AttemptID, conn.ID, now); err != nil {
			l.service.logger.DebugContext(ctx, "touch exam presence",
				slog.String("attempt_id", tracked.AttemptID.String()), slog.Any("error", err))
		}
	case realtime.TypePresence:
		var payload realtime.PresencePayload
		if json.Unmarshal(msg.Payload, &payload) != nil {
			return
		}
		snap, err := l.service.presence.SetTabState(ctx, tracked.AttemptID, conn.ID, payload.Event, now)
		if err != nil {
			l.service.logger.WarnContext(ctx, "update exam tab presence",
				slog.String("attempt_id", tracked.AttemptID.String()), slog.Any("error", err))
			return
		}
		l.service.publishProctorPresence(ctx, tracked.QuizID, tracked.AttemptID, tracked.UserID, snap)
	}
}

func firstAttemptRoom(rooms []string) (uuid.UUID, bool) {
	for _, room := range rooms {
		if id, ok := attemptOfRoom(room); ok {
			return id, true
		}
	}
	return uuid.Nil, false
}

// Deadlines implements realtime.DeadlineSource for attempt rooms. A closed
// attempt reports when and why it closed, so that a client that missed it is
// told on its next sync.
func (l Live) Deadlines(ctx context.Context, rooms []string) (map[string]realtime.Deadline, error) {
	ids := make([]uuid.UUID, 0, len(rooms))
	for _, room := range rooms {
		if id, ok := attemptOfRoom(room); ok {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return map[string]realtime.Deadline{}, nil
	}
	timers, err := l.service.store.AttemptTimers(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("quiz.Deadlines: %w", err)
	}
	deadlines := make(map[string]realtime.Deadline, len(timers))
	for _, timer := range timers {
		room := realtime.AttemptRoom(timer.AttemptID)
		switch {
		case timer.Status == StatusInProgress && timer.DeadlineAt != nil:
			deadlines[room] = realtime.Deadline{AttemptID: timer.AttemptID, At: *timer.DeadlineAt}
		case timer.Status != StatusInProgress:
			at := l.service.clock()
			if timer.SubmittedAt != nil {
				at = *timer.SubmittedAt
			}
			deadlines[room] = realtime.Deadline{
				AttemptID: timer.AttemptID, At: at, Reason: signalReason(timer.SubmitReason),
			}
		}
	}
	return deadlines, nil
}

// signalReason is the exam.force_submit reason of how an attempt ended.
func signalReason(submitReason string) string {
	switch submitReason {
	case ReasonStudent:
		return realtime.ReasonSubmitted
	case ReasonInstructor:
		return realtime.ReasonInstructor
	default:
		return realtime.ReasonTimeExpired
	}
}

func attemptOfRoom(room string) (uuid.UUID, bool) {
	rest, ok := strings.CutPrefix(room, attemptRoomPrefix)
	if !ok {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(rest)
	return id, err == nil
}

// autosavePayload is the payload of an autosave message: one AnswerInput of
// the REST API.
type autosavePayload struct {
	QuestionID    uuid.UUID `json:"question_id"`
	Seq           int64     `json:"seq"`
	AnswerPayload Answer    `json:"answer_payload"`
}

// autosave stores one answer sent over the WebSocket, with the rules of
// SaveResponses. The attempt is the message's room, or the connection's
// attempt room.
func (l Live) autosave(ctx context.Context, conn realtime.ConnInfo, msg realtime.Message) (realtime.AutosaveAckPayload, error) {
	attemptID, ok := attemptOfRoom(msg.Room)
	if msg.Room == "" {
		attemptID, ok = firstAttemptRoom(conn.Rooms)
	}
	if !ok {
		return realtime.AutosaveAckPayload{}, &realtime.ClientError{
			Code: realtime.CodeBadMessage, Message: "an autosave belongs to an attempt room",
		}
	}
	var input autosavePayload
	decoder := json.NewDecoder(bytes.NewReader(msg.Payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return realtime.AutosaveAckPayload{}, &realtime.ClientError{
			Code: realtime.CodeBadMessage, Message: "the payload must hold question_id, seq and answer_payload",
		}
	}

	saved, err := l.service.SaveResponses(ctx, conn.UserID, attemptID, []AnswerInput{{
		QuestionID: input.QuestionID, Seq: input.Seq, Answer: input.AnswerPayload,
	}})
	if err != nil {
		return realtime.AutosaveAckPayload{}, clientError(err)
	}
	return realtime.AutosaveAckPayload{
		QuestionID: saved[0].QuestionID, Seq: saved[0].Seq, SavedAt: saved[0].SavedAt,
	}, nil
}

// clientError explains a refused autosave to the client; other errors stay
// internal.
func clientError(err error) error {
	var invalid *apperr.ValidationError
	var conflict *apperr.ConflictError
	switch {
	case errors.As(err, &invalid):
		reasons := make([]string, 0, len(invalid.Fields))
		for field, reason := range invalid.Fields {
			reasons = append(reasons, field+" "+reason)
		}
		slices.Sort(reasons)
		return &realtime.ClientError{Code: CodeInvalidAnswer, Message: strings.Join(reasons, "; ")}
	case errors.As(err, &conflict):
		return &realtime.ClientError{Code: conflict.Code, Message: conflict.Message}
	case errors.Is(err, apperr.ErrForbidden), errors.Is(err, apperr.ErrNotFound):
		return &realtime.ClientError{Code: realtime.CodeForbidden, Message: "you cannot answer this attempt"}
	}
	return err
}
