package quiz

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// maxForceSubmit bounds the attempts named in one ForceSubmit.
const maxForceSubmit = 1000

// ListAttempts returns a page of the real attempts of a quiz, oldest first,
// for a grader. groupID keeps the attempts of the members of a group of the
// course.
func (s *Service) ListAttempts(ctx context.Context, graderID, quizID uuid.UUID, status string, groupID *uuid.UUID, page Page) (AttemptPage, error) {
	_, filter, err := s.attemptFilter(ctx, graderID, quizID, status, groupID)
	if err != nil {
		return AttemptPage{}, fmt.Errorf("quiz.ListAttempts: %w", err)
	}
	attempts, total, err := s.store.ListQuizAttempts(ctx, quizID, filter, page)
	if err != nil {
		return AttemptPage{}, fmt.Errorf("quiz.ListAttempts: %w", err)
	}
	items, err := s.withParticipants(ctx, attempts)
	if err != nil {
		return AttemptPage{}, fmt.Errorf("quiz.ListAttempts: %w", err)
	}
	return AttemptPage{Items: items, Total: total, Page: page}, nil
}

// attemptFilter checks the filters of a listing of attempts for a grader.
func (s *Service) attemptFilter(ctx context.Context, graderID, quizID uuid.UUID, status string, groupID *uuid.UUID) (Quiz, AttemptFilter, error) {
	switch status {
	case "", StatusInProgress, StatusSubmitted, StatusAutoSubmitted, StatusGrading, StatusGraded:
	default:
		return Quiz{}, AttemptFilter{}, apperr.Invalid("status", "is not an attempt status")
	}
	found, err := s.privileged(ctx, graderID, quizID, CapGrade)
	if err != nil {
		return Quiz{}, AttemptFilter{}, err
	}
	filter, err := s.groupFilter(ctx, found.Activity.CourseID, groupID)
	if err != nil {
		return Quiz{}, AttemptFilter{}, err
	}
	filter.Status = status
	return found, filter, nil
}

// withParticipants adds the users of attempts, for those that still exist.
func (s *Service) withParticipants(ctx context.Context, attempts []Attempt) ([]AttemptSummary, error) {
	ids := make([]uuid.UUID, len(attempts))
	for i, attempt := range attempts {
		ids[i] = attempt.UserID
	}
	users, err := s.directory.Participants(ctx, ids)
	if err != nil {
		return nil, err
	}
	items := make([]AttemptSummary, len(attempts))
	for i, attempt := range attempts {
		items[i] = AttemptSummary{Attempt: attempt}
		if user, ok := users[attempt.UserID]; ok {
			items[i].User = &user
		}
	}
	return items, nil
}

// AttemptStats sums up the real attempts of a quiz for a grader, those of the
// members of a group with groupID.
func (s *Service) AttemptStats(ctx context.Context, graderID, quizID uuid.UUID, groupID *uuid.UUID) (AttemptStats, error) {
	found, err := s.privileged(ctx, graderID, quizID, CapGrade)
	if err != nil {
		return AttemptStats{}, fmt.Errorf("quiz.AttemptStats: %w", err)
	}
	filter, err := s.groupFilter(ctx, found.Activity.CourseID, groupID)
	if err != nil {
		return AttemptStats{}, fmt.Errorf("quiz.AttemptStats: %w", err)
	}
	stats, err := s.store.QuizAttemptStats(ctx, quizID, found.Settings.MaxScore, filter)
	if err != nil {
		return AttemptStats{}, fmt.Errorf("quiz.AttemptStats: %w", err)
	}
	return stats, nil
}

// groupFilter keeps the members of a group of the course; nil keeps everyone.
func (s *Service) groupFilter(ctx context.Context, courseID uuid.UUID, groupID *uuid.UUID) (AttemptFilter, error) {
	if groupID == nil {
		return AttemptFilter{}, nil
	}
	if s.groups == nil {
		return AttemptFilter{}, apperr.Invalid("group_id", "is not a group of this course")
	}
	members, err := s.groups.ListGroupMemberIDs(ctx, courseID, *groupID)
	if errors.Is(err, apperr.ErrNotFound) {
		return AttemptFilter{}, apperr.Invalid("group_id", "is not a group of this course")
	}
	if err != nil {
		return AttemptFilter{}, err
	}
	return AttemptFilter{OnlyUsers: true, UserIDs: members}, nil
}

// GradeResponse grades the answer to an essay of a closed attempt, or changes
// that grade. Once every essay of the attempt is graded, the attempt is, see
// scoreAttempt.
func (s *Service) GradeResponse(ctx context.Context, graderID, attemptID, questionID uuid.UUID, points float64, feedback string) (AttemptView, error) {
	if err := prose("feedback", feedback, maxFeedbackLen); err != nil {
		return AttemptView{}, err
	}
	attempt, err := s.store.GetAttempt(ctx, attemptID)
	if err != nil {
		return AttemptView{}, fmt.Errorf("quiz.GradeResponse: %w", err)
	}
	found, err := s.privileged(ctx, graderID, attempt.QuizID, CapGrade)
	if err != nil {
		return AttemptView{}, fmt.Errorf("quiz.GradeResponse: %w", err)
	}

	var graded *closed
	err = s.store.InTx(ctx, func(q Querier) error {
		graded = nil
		current, txErr := q.LockAttemptForUpdate(ctx, attemptID)
		if txErr != nil {
			return txErr
		}
		attempt = current
		if current.Status != StatusGrading && current.Status != StatusGraded {
			return apperr.Conflict(CodeAttemptNotSubmitted, "the attempt has not been submitted yet")
		}
		slot, ok := slotOf(current.Slots, questionID)
		if !ok {
			return fmt.Errorf("quiz: question is not part of the attempt: %w", apperr.ErrNotFound)
		}
		questions, txErr := q.QuestionsByID(ctx, []uuid.UUID{questionID})
		if txErr != nil {
			return txErr
		}
		if question, found := questions[questionID]; !found || question.Kind != KindEssay {
			return apperr.Invalid("question_id", "only essays are graded by hand")
		}
		if txErr = checkAwarded(points, slot.Points); txErr != nil {
			return txErr
		}
		now := s.clock()
		if _, txErr = q.GradeResponse(ctx, attemptID, questionID, ManualGrade{
			Points: points, Feedback: feedback, GradedBy: graderID, GradedAt: now,
		}); txErr != nil {
			return txErr
		}

		responses, txErr := q.ListResponses(ctx, attemptID)
		if txErr != nil {
			return txErr
		}
		awarded := make(map[uuid.UUID]float64, len(responses))
		for _, response := range responses {
			if _, listed := slotOf(current.Slots, response.QuestionID); !listed {
				continue
			}
			if response.GradedAt == nil || response.PointsAwarded == nil {
				// Another essay still waits for a grader.
				return nil
			}
			awarded[response.QuestionID] = *response.PointsAwarded
		}
		score, sections := scoreAttempt(current, awarded)
		if attempt, txErr = q.GradeAttempt(ctx, attemptID, score, sections, now); txErr != nil {
			return txErr
		}
		graded = &closed{Attempt: attempt}
		return nil
	})
	if err != nil {
		return AttemptView{}, fmt.Errorf("quiz.GradeResponse: %w", err)
	}
	if graded != nil {
		s.announce(ctx, *graded, &graderID)
	}

	view, err := s.view(ctx, found, attempt, true)
	if err != nil {
		return AttemptView{}, fmt.Errorf("quiz.GradeResponse: %w", err)
	}
	return view, nil
}

// ForceSubmit closes open attempts of a quiz for a grader or proctor: those
// named, or all of them. Each is stored closed and graded with an audit entry
// before its clients are told. It returns the attempts it closed.
func (s *Service) ForceSubmit(ctx context.Context, actorID, quizID uuid.UUID, attemptIDs []uuid.UUID) ([]uuid.UUID, error) {
	if len(attemptIDs) > maxForceSubmit {
		return nil, apperr.Invalid("attempt_ids", "at most 1000 attempts")
	}
	found, err := s.privileged(ctx, actorID, quizID, CapProctor)
	if err != nil {
		var gradeErr error
		if found, gradeErr = s.privileged(ctx, actorID, quizID, CapGrade); gradeErr != nil {
			return nil, fmt.Errorf("quiz.ForceSubmit: %w", err)
		}
	}
	open, err := s.store.OpenAttemptIDs(ctx, quizID, attemptIDs)
	if err != nil {
		return nil, fmt.Errorf("quiz.ForceSubmit: %w", err)
	}

	// One transaction per attempt, so that the autosaves of the others go on.
	closedIDs := make([]uuid.UUID, 0, len(open))
	for _, attemptID := range open {
		var ended *closed
		var recorded *ProctorAction
		actionID, idErr := uuid.NewV7()
		if idErr != nil {
			return nil, fmt.Errorf("quiz.ForceSubmit: %w", idErr)
		}
		txErr := s.store.InTx(ctx, func(q Querier) error {
			ended = nil
			recorded = nil
			attempt, lockErr := q.LockAttemptForUpdate(ctx, attemptID)
			if lockErr != nil {
				return lockErr
			}
			if attempt.Status != StatusInProgress {
				return nil
			}
			now := s.clock()
			finalized, finErr := s.finalize(ctx, q, attempt, ReasonInstructor, now)
			if finErr != nil {
				return finErr
			}
			act, actErr := q.CreateProctorAction(ctx, ProctorAction{
				ID:           actionID,
				QuizID:       quizID,
				AttemptID:    attemptID,
				ActorID:      actorID,
				Action:       ProctorActionForceSubmit,
				Reason:       "",
				DeltaSeconds: 0,
				Metadata:     []byte("{}"),
			})
			if actErr != nil {
				return actErr
			}
			ended = &closed{Attempt: finalized, Reason: ReasonInstructor}
			recorded = &act
			return nil
		})
		if txErr != nil {
			return nil, fmt.Errorf("quiz.ForceSubmit: %w", txErr)
		}
		if ended != nil {
			closedIDs = append(closedIDs, ended.Attempt.ID)
			s.announce(ctx, *ended, nil)
			if recorded != nil {
				s.enrichActionActor(ctx, recorded)
				s.publish(ctx, ProctorActionRecorded{
					ActionID:     recorded.ID,
					CourseID:     found.Activity.CourseID,
					QuizID:       quizID,
					QuizTitle:    found.Activity.Title,
					AttemptID:    attemptID,
					UserID:       ended.Attempt.UserID,
					ActorID:      actorID,
					Action:       recorded.Action,
					Reason:       recorded.Reason,
					DeltaSeconds: recorded.DeltaSeconds,
					OccurredAt:   recorded.CreatedAt,
				})
				s.publishProctorAction(ctx, *recorded, ended.Attempt.Status, ended.Attempt.DeadlineAt, ended.Attempt.SubmittedAt)
			}
		}
	}
	return closedIDs, nil
}
