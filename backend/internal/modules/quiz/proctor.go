package quiz

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
)

// Proctor wire payloads published on ProctorRoom(quizID). None of these ever
// contain question prompts, student answers, or answer keys.
type (
	proctorPresenceWire struct {
		AttemptID       uuid.UUID  `json:"attempt_id"`
		UserID          uuid.UUID  `json:"user_id"`
		Presence        string     `json:"presence"`
		TabState        string     `json:"tab_state"`
		DisconnectCount int        `json:"disconnect_count"`
		TabHiddenCount  int        `json:"tab_hidden_count"`
		LastSeenAt      *time.Time `json:"last_seen_at,omitempty"`
	}

	proctorProgressWire struct {
		AttemptID      uuid.UUID  `json:"attempt_id"`
		UserID         uuid.UUID  `json:"user_id"`
		AnsweredCount  int        `json:"answered_count"`
		TotalQuestions int        `json:"total_questions"`
		LastSavedAt    *time.Time `json:"last_saved_at,omitempty"`
	}

	proctorSubmittedWire struct {
		AttemptID    uuid.UUID  `json:"attempt_id"`
		UserID       uuid.UUID  `json:"user_id"`
		Status       string     `json:"status"`
		SubmitReason string     `json:"submit_reason,omitempty"`
		SubmittedAt  *time.Time `json:"submitted_at,omitempty"`
	}

	proctorActionWire struct {
		ActionID     uuid.UUID  `json:"action_id"`
		QuizID       uuid.UUID  `json:"quiz_id"`
		AttemptID    uuid.UUID  `json:"attempt_id"`
		ActorID      uuid.UUID  `json:"actor_id"`
		ActorName    string     `json:"actor_name,omitempty"`
		Action       string     `json:"action"`
		Reason       string     `json:"reason"`
		DeltaSeconds int32      `json:"delta_seconds"`
		DeadlineAt   *time.Time `json:"deadline_at,omitempty"`
		Status       string     `json:"status,omitempty"`
		SubmittedAt  *time.Time `json:"submitted_at,omitempty"`
		CreatedAt    time.Time  `json:"created_at"`
	}
)

// ProctorSnapshot returns the live proctoring dashboard snapshot for quizID,
// combining PostgreSQL attempt progress, Redis multi-node presence, IAM user
// directory summaries (honoring email_visibility), and recent audit actions.
func (s *Service) ProctorSnapshot(ctx context.Context, proctorID, quizID uuid.UUID) (ProctorSnapshot, error) {
	found, err := s.privileged(ctx, proctorID, quizID, CapProctor)
	if err != nil {
		return ProctorSnapshot{}, fmt.Errorf("quiz.ProctorSnapshot: %w", err)
	}

	attempts, err := s.store.ListAllQuizAttempts(ctx, quizID)
	if err != nil {
		return ProctorSnapshot{}, fmt.Errorf("quiz.ProctorSnapshot: %w", err)
	}
	actions, err := s.store.ListProctorActionsByQuiz(ctx, quizID, defaultProctorActionsCap)
	if err != nil {
		return ProctorSnapshot{}, fmt.Errorf("quiz.ProctorSnapshot: %w", err)
	}

	attemptIDs := make([]uuid.UUID, len(attempts))
	userIDSet := make(map[uuid.UUID]struct{}, len(attempts)+len(actions))
	for i, a := range attempts {
		attemptIDs[i] = a.ID
		userIDSet[a.UserID] = struct{}{}
	}
	for _, act := range actions {
		userIDSet[act.ActorID] = struct{}{}
	}
	userIDs := make([]uuid.UUID, 0, len(userIDSet))
	for uid := range userIDSet {
		userIDs = append(userIDs, uid)
	}

	stats, err := s.store.ListAttemptResponseStats(ctx, attemptIDs)
	if err != nil {
		return ProctorSnapshot{}, fmt.Errorf("quiz.ProctorSnapshot: %w", err)
	}

	now := s.clock()
	presenceByAttempt := map[uuid.UUID]PresenceSnapshot{}
	if s.presence != nil && len(attemptIDs) > 0 {
		presenceByAttempt, err = s.presence.GetMany(ctx, attemptIDs, now)
		if err != nil {
			s.logger.WarnContext(ctx, "read exam presence from redis",
				slog.String("quiz_id", quizID.String()), slog.Any("error", err))
			presenceByAttempt = map[uuid.UUID]PresenceSnapshot{}
		}
	}

	users := map[uuid.UUID]Participant{}
	if len(userIDs) > 0 {
		users, err = s.directory.Participants(ctx, userIDs)
		if err != nil {
			return ProctorSnapshot{}, fmt.Errorf("quiz.ProctorSnapshot: %w", err)
		}
	}

	rows := make([]ProctorAttempt, len(attempts))
	var summary ProctorSummary
	for i, a := range attempts {
		pres := presenceByAttempt[a.ID]
		stat := stats[a.ID]
		isActive := a.Status == StatusInProgress
		online := isActive && pres.Online
		statusStr := ProctorPresenceOffline
		if online {
			statusStr = ProctorPresenceOnline
		}
		if isActive {
			summary.InProgressCount++
			if online {
				summary.OnlineCount++
			} else {
				summary.OfflineCount++
			}
		} else {
			summary.SubmittedCount++
		}

		var participant *Participant
		if u, ok := users[a.UserID]; ok {
			uCopy := u
			participant = &uCopy
		}

		rows[i] = ProctorAttempt{
			AttemptID:       a.ID,
			UserID:          a.UserID,
			User:            participant,
			AttemptNumber:   a.Number,
			Status:          a.Status,
			SubmitReason:    a.SubmitReason,
			Presence:        statusStr,
			TabState:        pres.NormalizedTabState(),
			DisconnectCount: pres.DisconnectCount,
			TabHiddenCount:  pres.TabHiddenCount,
			AnsweredCount:   stat.AnsweredCount,
			TotalQuestions:  len(a.Slots),
			StartedAt:       a.StartedAt.UTC(),
			DeadlineAt:      a.DeadlineAt,
			SubmittedAt:     a.SubmittedAt,
			LastSavedAt:     stat.LastSavedAt,
			LastSeenAt:      pres.LastSeenAt,
		}
	}

	enrichedActions := make([]ProctorAction, len(actions))
	for i, act := range actions {
		if u, ok := users[act.ActorID]; ok {
			uCopy := u
			act.Actor = &uCopy
		}
		enrichedActions[i] = act
	}

	return ProctorSnapshot{
		QuizID:           found.Activity.ID,
		CourseID:         found.Activity.CourseID,
		QuizTitle:        found.Activity.Title,
		TimeLimitSeconds: found.Settings.TimeLimitSeconds,
		ServerTime:       now,
		Summary:          summary,
		Attempts:         rows,
		RecentActions:    enrichedActions,
	}, nil
}

// ProctorTicket issues a single-use WebSocket credential for the dedicated
// proctoring room of quizID. Requires quiz:proctor on the quiz.
func (s *Service) ProctorTicket(ctx context.Context, proctorID, quizID uuid.UUID) (Ticket, error) {
	if _, err := s.privileged(ctx, proctorID, quizID, CapProctor); err != nil {
		return Ticket{}, fmt.Errorf("quiz.ProctorTicket: %w", err)
	}
	ticket, err := s.tickets.Issue(ctx, proctorID)
	if err != nil {
		return Ticket{}, fmt.Errorf("quiz.ProctorTicket: %w", err)
	}
	return Ticket{
		Ticket:       ticket,
		ExpiresAt:    s.clock().Add(realtime.TicketTTL),
		Path:         ProctorSocketPath(quizID),
		Subprotocols: []string{realtime.Subprotocol, realtime.TicketSubprotocolPrefix + ticket},
	}, nil
}

// ProctorForceSubmit atomically closes and auto-grades one active attempt,
// persists a quiz_proctor_actions audit record, and broadcasts exam.force_submit
// to the learner's tabs plus proctor.action to all monitoring proctors.
func (s *Service) ProctorForceSubmit(ctx context.Context, proctorID, quizID, attemptID uuid.UUID, reason string) (ProctorActionOutcome, error) {
	cleanReason, err := normalizeProctorReason(reason)
	if err != nil {
		return ProctorActionOutcome{}, err
	}
	found, err := s.privileged(ctx, proctorID, quizID, CapProctor)
	if err != nil {
		return ProctorActionOutcome{}, fmt.Errorf("quiz.ProctorForceSubmit: %w", err)
	}
	actionID, err := uuid.NewV7()
	if err != nil {
		return ProctorActionOutcome{}, fmt.Errorf("quiz.ProctorForceSubmit: %w", err)
	}

	var ended closed
	var recorded ProctorAction
	err = s.store.InTx(ctx, func(q Querier) error {
		current, txErr := q.LockAttemptForUpdate(ctx, attemptID)
		if txErr != nil {
			return txErr
		}
		// Previews never reach proctoring.
		if current.QuizID != quizID || current.IsPreview {
			return fmt.Errorf("quiz: attempt does not belong to quiz: %w", apperr.ErrNotFound)
		}
		if current.Status != StatusInProgress {
			return apperr.Conflict(CodeAttemptClosed, "the attempt is already closed")
		}
		now := s.clock()
		finalized, txErr := s.finalize(ctx, q, current, ReasonInstructor, now)
		if txErr != nil {
			return txErr
		}
		recorded, txErr = q.CreateProctorAction(ctx, ProctorAction{
			ID:           actionID,
			QuizID:       quizID,
			AttemptID:    attemptID,
			ActorID:      proctorID,
			Action:       ProctorActionForceSubmit,
			Reason:       cleanReason,
			DeltaSeconds: 0,
			Metadata:     []byte("{}"),
		})
		if txErr != nil {
			return txErr
		}
		ended = closed{Attempt: finalized, Reason: ReasonInstructor}
		return nil
	})
	if err != nil {
		return ProctorActionOutcome{}, fmt.Errorf("quiz.ProctorForceSubmit: %w", err)
	}

	s.enrichActionActor(ctx, &recorded)
	s.announce(ctx, ended, nil)
	s.publish(ctx, ProctorActionRecorded{
		ActionID:     recorded.ID,
		CourseID:     found.Activity.CourseID,
		QuizID:       quizID,
		QuizTitle:    found.Activity.Title,
		AttemptID:    attemptID,
		UserID:       ended.Attempt.UserID,
		ActorID:      proctorID,
		Action:       recorded.Action,
		Reason:       recorded.Reason,
		DeltaSeconds: recorded.DeltaSeconds,
		OccurredAt:   recorded.CreatedAt,
	})
	s.publishProctorAction(ctx, recorded, ended.Attempt.Status, ended.Attempt.DeadlineAt, ended.Attempt.SubmittedAt)

	return ProctorActionOutcome{
		Action:      recorded,
		AttemptID:   ended.Attempt.ID,
		Status:      ended.Attempt.Status,
		DeadlineAt:  ended.Attempt.DeadlineAt,
		SubmittedAt: ended.Attempt.SubmittedAt,
	}, nil
}

// ProctorExtendTime atomically extends an active attempt's deadline by
// extendMinutes (1..120), records a quiz_proctor_actions audit entry, and
// broadcasts timer.sync to the learner's tabs plus proctor.action to proctors.
func (s *Service) ProctorExtendTime(ctx context.Context, proctorID, quizID, attemptID uuid.UUID, extendMinutes int, reason string) (ProctorActionOutcome, error) {
	if extendMinutes < MinExtendMinutes || extendMinutes > MaxExtendMinutes {
		return ProctorActionOutcome{}, apperr.Invalid("extend_minutes", fmt.Sprintf("must be between %d and %d", MinExtendMinutes, MaxExtendMinutes))
	}
	cleanReason, err := normalizeProctorReason(reason)
	if err != nil {
		return ProctorActionOutcome{}, err
	}
	found, err := s.privileged(ctx, proctorID, quizID, CapProctor)
	if err != nil {
		return ProctorActionOutcome{}, fmt.Errorf("quiz.ProctorExtendTime: %w", err)
	}
	actionID, err := uuid.NewV7()
	if err != nil {
		return ProctorActionOutcome{}, fmt.Errorf("quiz.ProctorExtendTime: %w", err)
	}

	delta := time.Duration(extendMinutes) * time.Minute
	deltaSeconds := int32(extendMinutes * 60) // #nosec G115 -- validated 1..120
	var updated Attempt
	var recorded ProctorAction
	err = s.store.InTx(ctx, func(q Querier) error {
		current, txErr := q.LockAttemptForUpdate(ctx, attemptID)
		if txErr != nil {
			return txErr
		}
		// Previews never reach proctoring.
		if current.QuizID != quizID || current.IsPreview {
			return fmt.Errorf("quiz: attempt does not belong to quiz: %w", apperr.ErrNotFound)
		}
		if current.Status != StatusInProgress {
			return apperr.Conflict(CodeAttemptClosed, "the attempt is already closed")
		}
		if current.DeadlineAt == nil {
			return apperr.Conflict(CodeAttemptNoDeadline, "this attempt has no time limit to extend")
		}
		base := current.DeadlineAt.UTC()
		now := s.clock()
		if now.After(base) {
			base = now
		}
		nextDeadline := base.Add(delta)
		updated, txErr = q.ExtendAttemptDeadline(ctx, attemptID, nextDeadline)
		if txErr != nil {
			return txErr
		}
		recorded, txErr = q.CreateProctorAction(ctx, ProctorAction{
			ID:           actionID,
			QuizID:       quizID,
			AttemptID:    attemptID,
			ActorID:      proctorID,
			Action:       ProctorActionExtendTime,
			Reason:       cleanReason,
			DeltaSeconds: deltaSeconds,
			Metadata:     []byte("{}"),
		})
		return txErr
	})
	if err != nil {
		return ProctorActionOutcome{}, fmt.Errorf("quiz.ProctorExtendTime: %w", err)
	}

	s.enrichActionActor(ctx, &recorded)
	if updated.DeadlineAt != nil && s.signals != nil {
		if syncErr := s.signals.TimerSync(ctx, realtime.AttemptRoom(attemptID), *updated.DeadlineAt); syncErr != nil {
			s.logger.WarnContext(ctx, "broadcast extended timer.sync",
				slog.String("attempt_id", attemptID.String()), slog.Any("error", syncErr))
		}
	}
	s.publish(ctx, ProctorActionRecorded{
		ActionID:     recorded.ID,
		CourseID:     found.Activity.CourseID,
		QuizID:       quizID,
		QuizTitle:    found.Activity.Title,
		AttemptID:    attemptID,
		UserID:       updated.UserID,
		ActorID:      proctorID,
		Action:       recorded.Action,
		Reason:       recorded.Reason,
		DeltaSeconds: recorded.DeltaSeconds,
		OccurredAt:   recorded.CreatedAt,
	})
	s.publishProctorAction(ctx, recorded, updated.Status, updated.DeadlineAt, updated.SubmittedAt)

	return ProctorActionOutcome{
		Action:      recorded,
		AttemptID:   updated.ID,
		Status:      updated.Status,
		DeadlineAt:  updated.DeadlineAt,
		SubmittedAt: updated.SubmittedAt,
	}, nil
}

func normalizeProctorReason(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if !validText(trimmed) {
		return "", apperr.Invalid("reason", "contains invalid characters")
	}
	if utf8.RuneCountInString(trimmed) > MaxProctorReasonLen {
		return "", apperr.Invalid("reason", fmt.Sprintf("must be at most %d characters", MaxProctorReasonLen))
	}
	return trimmed, nil
}

func (s *Service) enrichActionActor(ctx context.Context, act *ProctorAction) {
	if s.directory == nil || act == nil {
		return
	}
	users, err := s.directory.Participants(ctx, []uuid.UUID{act.ActorID})
	if err != nil {
		return
	}
	if u, ok := users[act.ActorID]; ok {
		uCopy := u
		act.Actor = &uCopy
	}
}

func (s *Service) publishProctorMessage(ctx context.Context, quizID uuid.UUID, typ realtime.MessageType, payload any) {
	if s.signals == nil {
		return
	}
	room := realtime.ProctorRoom(quizID)
	msg, err := realtime.NewMessage(typ, room, payload)
	if err != nil {
		s.logger.WarnContext(ctx, "encode proctor realtime message",
			slog.String("type", string(typ)), slog.Any("error", err))
		return
	}
	if err = s.signals.Publish(ctx, room, msg); err != nil {
		s.logger.WarnContext(ctx, "publish proctor realtime message",
			slog.String("type", string(typ)), slog.String("room", room), slog.Any("error", err))
	}
}

func (s *Service) publishProctorPresence(ctx context.Context, quizID, attemptID, userID uuid.UUID, snap PresenceSnapshot) {
	s.publishProctorMessage(ctx, quizID, realtime.TypeProctorPresence, proctorPresenceWire{
		AttemptID:       attemptID,
		UserID:          userID,
		Presence:        snap.PresenceStatus(),
		TabState:        snap.NormalizedTabState(),
		DisconnectCount: snap.DisconnectCount,
		TabHiddenCount:  snap.TabHiddenCount,
		LastSeenAt:      snap.LastSeenAt,
	})
}

func (s *Service) publishProctorProgress(ctx context.Context, attempt Attempt) {
	if s.signals == nil || attempt.IsPreview {
		return
	}
	stats, err := s.store.ListAttemptResponseStats(ctx, []uuid.UUID{attempt.ID})
	if err != nil {
		s.logger.WarnContext(ctx, "read attempt stats for proctor progress",
			slog.String("attempt_id", attempt.ID.String()), slog.Any("error", err))
		return
	}
	stat := stats[attempt.ID]
	s.publishProctorMessage(ctx, attempt.QuizID, realtime.TypeProctorProgress, proctorProgressWire{
		AttemptID:      attempt.ID,
		UserID:         attempt.UserID,
		AnsweredCount:  stat.AnsweredCount,
		TotalQuestions: len(attempt.Slots),
		LastSavedAt:    stat.LastSavedAt,
	})
}

func (s *Service) publishProctorSubmitted(ctx context.Context, attempt Attempt) {
	s.publishProctorMessage(ctx, attempt.QuizID, realtime.TypeProctorSubmitted, proctorSubmittedWire{
		AttemptID:    attempt.ID,
		UserID:       attempt.UserID,
		Status:       attempt.Status,
		SubmitReason: attempt.SubmitReason,
		SubmittedAt:  attempt.SubmittedAt,
	})
}

func (s *Service) publishProctorAction(ctx context.Context, act ProctorAction, status string, deadlineAt, submittedAt *time.Time) {
	actorName := ""
	if act.Actor != nil {
		actorName = act.Actor.FullName
	}
	s.publishProctorMessage(ctx, act.QuizID, realtime.TypeProctorAction, proctorActionWire{
		ActionID:     act.ID,
		QuizID:       act.QuizID,
		AttemptID:    act.AttemptID,
		ActorID:      act.ActorID,
		ActorName:    actorName,
		Action:       act.Action,
		Reason:       act.Reason,
		DeltaSeconds: act.DeltaSeconds,
		DeadlineAt:   deadlineAt,
		Status:       status,
		SubmittedAt:  submittedAt,
		CreatedAt:    act.CreatedAt,
	})
}
