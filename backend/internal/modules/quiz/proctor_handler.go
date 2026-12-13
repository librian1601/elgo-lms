package quiz

import (
	"context"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// GetQuizProctorSnapshot implements generated.StrictServerInterface.
func (h *Handler) GetQuizProctorSnapshot(
	ctx context.Context,
	request generated.GetQuizProctorSnapshotRequestObject,
) (generated.GetQuizProctorSnapshotResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	snap, err := h.service.ProctorSnapshot(ctx, actorID, request.QuizId)
	if err != nil {
		return nil, err
	}

	attempts := make([]generated.ProctorAttemptRow, len(snap.Attempts))
	for i, row := range snap.Attempts {
		var submitReason *string
		if row.SubmitReason != "" {
			r := row.SubmitReason
			submitReason = &r
		}
		attempts[i] = generated.ProctorAttemptRow{
			AttemptId:       row.AttemptID,
			UserId:          row.UserID,
			User:            participantResponse(row.User),
			AttemptNumber:   int(row.AttemptNumber),
			Status:          generated.AttemptStatus(row.Status),
			SubmitReason:    submitReason,
			Presence:        generated.ProctorPresenceStatus(row.Presence),
			TabState:        generated.ProctorTabState(row.TabState),
			DisconnectCount: row.DisconnectCount,
			TabHiddenCount:  row.TabHiddenCount,
			AnsweredCount:   row.AnsweredCount,
			TotalQuestions:  row.TotalQuestions,
			StartedAt:       row.StartedAt,
			DeadlineAt:      row.DeadlineAt,
			SubmittedAt:     row.SubmittedAt,
			LastSavedAt:     row.LastSavedAt,
			LastSeenAt:      row.LastSeenAt,
		}
	}

	actions := make([]generated.ProctorActionRecord, len(snap.RecentActions))
	for i, act := range snap.RecentActions {
		actions[i] = toAPIProctorAction(act)
	}

	var limitSec *int
	if snap.TimeLimitSeconds != nil {
		v := int(*snap.TimeLimitSeconds)
		limitSec = &v
	}

	return generated.GetQuizProctorSnapshot200JSONResponse{
		QuizId:           snap.QuizID,
		CourseId:         snap.CourseID,
		QuizTitle:        snap.QuizTitle,
		TimeLimitSeconds: limitSec,
		ServerTime:       snap.ServerTime,
		Summary: generated.ProctorSummaryCounts{
			InProgressCount: snap.Summary.InProgressCount,
			OnlineCount:     snap.Summary.OnlineCount,
			OfflineCount:    snap.Summary.OfflineCount,
			SubmittedCount:  snap.Summary.SubmittedCount,
		},
		Attempts:      attempts,
		RecentActions: actions,
	}, nil
}

// IssueQuizProctorTicket implements generated.StrictServerInterface.
func (h *Handler) IssueQuizProctorTicket(
	ctx context.Context,
	request generated.IssueQuizProctorTicketRequestObject,
) (generated.IssueQuizProctorTicketResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	ticket, err := h.service.ProctorTicket(ctx, actorID, request.QuizId)
	if err != nil {
		return nil, err
	}
	return generated.IssueQuizProctorTicket200JSONResponse{
		Ticket:       ticket.Ticket,
		ExpiresAt:    ticket.ExpiresAt,
		Path:         ticket.Path,
		Subprotocols: ticket.Subprotocols,
	}, nil
}

// ProctorForceSubmitAttempt implements generated.StrictServerInterface.
func (h *Handler) ProctorForceSubmitAttempt(
	ctx context.Context,
	request generated.ProctorForceSubmitAttemptRequestObject,
) (generated.ProctorForceSubmitAttemptResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	reason := ""
	if request.Body != nil && request.Body.Reason != nil {
		reason = *request.Body.Reason
	}
	outcome, err := h.service.ProctorForceSubmit(ctx, actorID, request.QuizId, request.AttemptId, reason)
	if err != nil {
		return nil, err
	}
	return generated.ProctorForceSubmitAttempt200JSONResponse{
		Action:      toAPIProctorAction(outcome.Action),
		AttemptId:   outcome.AttemptID,
		Status:      generated.AttemptStatus(outcome.Status),
		DeadlineAt:  outcome.DeadlineAt,
		SubmittedAt: outcome.SubmittedAt,
	}, nil
}

// ProctorExtendAttemptTime implements generated.StrictServerInterface.
func (h *Handler) ProctorExtendAttemptTime(
	ctx context.Context,
	request generated.ProctorExtendAttemptTimeRequestObject,
) (generated.ProctorExtendAttemptTimeResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.Invalid("body", "request body is required")
	}
	reason := ""
	if request.Body.Reason != nil {
		reason = *request.Body.Reason
	}
	outcome, err := h.service.ProctorExtendTime(ctx, actorID, request.QuizId, request.AttemptId, request.Body.ExtendMinutes, reason)
	if err != nil {
		return nil, err
	}
	return generated.ProctorExtendAttemptTime200JSONResponse{
		Action:      toAPIProctorAction(outcome.Action),
		AttemptId:   outcome.AttemptID,
		Status:      generated.AttemptStatus(outcome.Status),
		DeadlineAt:  outcome.DeadlineAt,
		SubmittedAt: outcome.SubmittedAt,
	}, nil
}

func toAPIProctorAction(act ProctorAction) generated.ProctorActionRecord {
	return generated.ProctorActionRecord{
		Id:           act.ID,
		QuizId:       act.QuizID,
		AttemptId:    act.AttemptID,
		ActorId:      act.ActorID,
		Actor:        participantResponse(act.Actor),
		Action:       generated.ProctorActionKind(act.Action),
		Reason:       act.Reason,
		DeltaSeconds: int(act.DeltaSeconds),
		CreatedAt:    act.CreatedAt,
	}
}
