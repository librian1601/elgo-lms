package quiz

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
)

// attemptRoomPrefix starts the rooms that realtime.AttemptRoom names.
const attemptRoomPrefix = "attempt:"

// CodeInvalidAnswer is the realtime error code of a rejected autosave.
const CodeInvalidAnswer = "invalid_answer"

// Live connects the quiz module to the realtime hub: it chooses the rooms of
// the exam WebSocket, reports the exam timers and stores autosaved answers.
type Live struct {
	service *Service
}

var (
	_ realtime.RoomResolver   = Live{}
	_ realtime.DeadlineSource = Live{}
)

// NewLive creates a Live.
func NewLive(service *Service) Live {
	return Live{service: service}
}

// Hooks returns the callbacks to install with realtime.Hub.SetHooks.
func (l Live) Hooks() realtime.Hooks {
	return realtime.Hooks{OnAutosave: l.autosave}
}

// ResolveRooms implements realtime.RoomResolver for SocketRoute: the owner of
// an attempt in progress, or a grader of its quiz, follows the attempt and the
// quiz.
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
		for _, room := range conn.Rooms {
			if attemptID, ok = attemptOfRoom(room); ok {
				break
			}
		}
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
