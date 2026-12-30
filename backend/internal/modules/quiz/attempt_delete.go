package quiz

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
)

// DeleteAttempt removes a single real attempt of quizID (and its responses and
// proctor actions) atomically, terminates its realtime session when active and
// forceActive is true, and publishes post-commit grade/completion updates.
func (s *Service) DeleteAttempt(ctx context.Context, actorID, quizID, attemptID uuid.UUID, forceActive bool) (DeleteAttemptsResult, error) {
	if attemptID == uuid.Nil {
		return DeleteAttemptsResult{}, apperr.Invalid("attempt_id", "is required")
	}
	res, err := s.deleteAttempts(ctx, actorID, quizID, []uuid.UUID{attemptID}, forceActive, true)
	if err != nil {
		return DeleteAttemptsResult{}, fmt.Errorf("quiz.DeleteAttempt: %w", err)
	}
	return res, nil
}

// BulkDeleteAttempts removes 1..500 real attempts of quizID atomically in a
// single transaction, terminates any active realtime sessions when forceActive
// is true, and recalculates or clears affected participants' grades post-commit.
func (s *Service) BulkDeleteAttempts(ctx context.Context, actorID, quizID uuid.UUID, rawAttemptIDs []uuid.UUID, forceActive bool) (DeleteAttemptsResult, error) {
	if len(rawAttemptIDs) == 0 || len(rawAttemptIDs) > MaxBulkDeleteAttempts {
		return DeleteAttemptsResult{}, apperr.Invalid("attempt_ids",
			fmt.Sprintf("must provide between 1 and %d attempt IDs", MaxBulkDeleteAttempts))
	}
	ids := make([]uuid.UUID, 0, len(rawAttemptIDs))
	seen := make(map[uuid.UUID]struct{}, len(rawAttemptIDs))
	for _, id := range rawAttemptIDs {
		if id == uuid.Nil {
			return DeleteAttemptsResult{}, apperr.Invalid("attempt_ids", "must contain valid UUIDs")
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 || len(ids) > MaxBulkDeleteAttempts {
		return DeleteAttemptsResult{}, apperr.Invalid("attempt_ids",
			fmt.Sprintf("must provide between 1 and %d attempt IDs", MaxBulkDeleteAttempts))
	}
	res, err := s.deleteAttempts(ctx, actorID, quizID, ids, forceActive, false)
	if err != nil {
		return DeleteAttemptsResult{}, fmt.Errorf("quiz.BulkDeleteAttempts: %w", err)
	}
	return res, nil
}

// staffQuiz loads a live quiz for a caller holding either quiz:manage or quiz:grade.
func (s *Service) staffQuiz(ctx context.Context, actorID, quizID uuid.UUID) (Quiz, error) {
	act, err := s.activities.Find(ctx, quizID)
	if err != nil {
		return Quiz{}, err
	}
	if err = isQuiz(act); err != nil {
		return Quiz{}, err
	}
	allowed, err := s.isStaff(ctx, actorID, act.ID)
	if err != nil {
		return Quiz{}, err
	}
	if !allowed {
		return Quiz{}, fmt.Errorf("quiz: missing %s or %s: %w", CapManage, CapGrade, apperr.ErrForbidden)
	}
	return s.load(ctx, act)
}

func (s *Service) deleteAttempts(
	ctx context.Context, actorID, quizID uuid.UUID, ids []uuid.UUID, forceActive, single bool,
) (DeleteAttemptsResult, error) {
	found, err := s.staffQuiz(ctx, actorID, quizID)
	if err != nil {
		return DeleteAttemptsResult{}, err
	}

	var activeIDs []uuid.UUID
	var deletedIDs []uuid.UUID
	var affectedUserIDs []uuid.UUID
	var settings Settings

	err = s.store.InTx(ctx, func(q Querier) error {
		activeIDs = nil
		deletedIDs = nil
		affectedUserIDs = nil

		lockedQuiz, txErr := q.LockQuizForShare(ctx, quizID)
		if txErr != nil {
			return txErr
		}
		settings = lockedQuiz

		targets, txErr := q.LockAttemptsForDelete(ctx, quizID, ids)
		if txErr != nil {
			return txErr
		}
		if len(targets) != len(ids) {
			if single {
				return fmt.Errorf("quiz: attempt not found in quiz: %w", apperr.ErrNotFound)
			}
			return apperr.Invalid("attempt_ids", "one or more attempts do not exist or belong to another quiz")
		}

		userSet := make(map[uuid.UUID]struct{}, len(targets))
		for _, target := range targets {
			if target.Status == StatusInProgress {
				activeIDs = append(activeIDs, target.ID)
			}
			userSet[target.UserID] = struct{}{}
		}
		if len(activeIDs) > 0 && !forceActive {
			return apperr.ConflictWithDetails(
				CodeActiveAttemptsPresent,
				fmt.Sprintf("%d in-progress attempt(s) are selected; confirm force_active to terminate and delete them", len(activeIDs)),
				map[string]string{"active_count": strconv.Itoa(len(activeIDs))},
			)
		}

		if _, txErr = q.DeleteAttemptsByIDs(ctx, quizID, ids); txErr != nil {
			return txErr
		}
		deletedIDs = slices.Clone(ids)
		affectedUserIDs = make([]uuid.UUID, 0, len(userSet))
		for uid := range userSet {
			affectedUserIDs = append(affectedUserIDs, uid)
		}
		slices.SortFunc(affectedUserIDs, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
		return nil
	})
	if err != nil {
		return DeleteAttemptsResult{}, err
	}

	// Terminate active realtime sessions across all cluster nodes after commit.
	if s.signals != nil {
		for _, attemptID := range activeIDs {
			if sigErr := s.signals.TerminateAttempt(ctx, quizID, attemptID, realtime.ReasonDeleted); sigErr != nil {
				s.logger.WarnContext(ctx, "terminate deleted active attempt realtime session",
					slog.String("quiz_id", quizID.String()),
					slog.String("attempt_id", attemptID.String()),
					slog.Any("error", sigErr))
			}
		}
	}

	// Structured audit log for accountability.
	userStrings := make([]string, len(affectedUserIDs))
	for i, uid := range affectedUserIDs {
		userStrings[i] = uid.String()
	}
	s.logger.InfoContext(ctx, "quiz attempts deleted",
		slog.String("user_id", actorID.String()),
		slog.String("quiz_id", quizID.String()),
		slog.Int("deleted_count", len(deletedIDs)),
		slog.Any("affected_user_ids", userStrings),
		slog.Bool("included_active", len(activeIDs) > 0),
		slog.Int("terminated_active_count", len(activeIDs)),
	)

	s.publish(ctx, AttemptsDeleted{
		CourseID: found.Activity.CourseID, QuizID: quizID, QuizTitle: found.Activity.Title,
		AttemptIDs: deletedIDs, UserIDs: affectedUserIDs, ActiveCount: len(activeIDs),
		ActorID: actorID, OccurredAt: s.clock(),
	})

	// Recompute or clear gradebook & completion state per affected participant.
	s.resyncUsersAfterAttemptDelete(ctx, found.Activity, settings, actorID, affectedUserIDs)

	return DeleteAttemptsResult{
		DeletedCount:          len(deletedIDs),
		DeletedIDs:            deletedIDs,
		AffectedUserIDs:       affectedUserIDs,
		TerminatedActiveCount: len(activeIDs),
	}, nil
}

func (s *Service) resyncUsersAfterAttemptDelete(
	ctx context.Context, act Activity, settings Settings, actorID uuid.UUID, userIDs []uuid.UUID,
) {
	now := s.clock()
	for _, userID := range userIDs {
		gradedAttempts, err := s.store.ListGradedUserAttempts(ctx, act.ID, userID)
		if err != nil {
			s.logger.ErrorContext(ctx, "resync grades after attempt deletion: list graded attempts",
				slog.String("quiz_id", act.ID.String()),
				slog.String("user_id", userID.String()),
				slog.Any("error", err))
			continue
		}
		if score, ok := aggregateQuizScore(settings.GradingMethod, settings.MaxScore, gradedAttempts); ok {
			effectiveAt := now
			for _, g := range gradedAttempts {
				if g.GradedAt.After(effectiveAt) {
					effectiveAt = g.GradedAt.Add(time.Microsecond)
				}
			}
			last := gradedAttempts[len(gradedAttempts)-1]
			s.publish(ctx, QuizGraded{
				CourseID:     act.CourseID,
				ActivityID:   act.ID,
				AttemptID:    last.ID,
				UserID:       userID,
				Title:        act.Title,
				Score:        score,
				MaxScore:     settings.MaxScore,
				GradedBy:     &actorID,
				GradedAt:     effectiveAt,
				Aggregated:   true,
				ForceReplace: true,
			})
			continue
		}

		allRemaining, err := s.store.ListUserAttempts(ctx, act.ID, userID)
		if err != nil {
			s.logger.ErrorContext(ctx, "resync completion after attempt deletion: list user attempts",
				slog.String("quiz_id", act.ID.String()),
				slog.String("user_id", userID.String()),
				slog.Any("error", err))
		}
		hasSubmitted := slices.ContainsFunc(allRemaining, func(a Attempt) bool {
			return a.Status != StatusInProgress
		})
		s.publish(ctx, QuizGradeCleared{
			CourseID:             act.CourseID,
			ActivityID:           act.ID,
			UserID:               userID,
			HasSubmittedAttempts: hasSubmitted,
			ClearedBy:            actorID,
			OccurredAt:           now,
		})
	}
}
