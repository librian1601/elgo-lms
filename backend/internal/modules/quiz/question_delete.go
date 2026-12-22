package quiz

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const maxBulkDeleteQuestions = 500

// questionPool is what the random slots of one quiz draw from: the questions
// of a category, and how many of them the slots need.
type questionPool struct {
	questions map[uuid.UUID]bool
	need      int
}

// quizUsage is what a live quiz needs of the question bank.
type quizUsage struct {
	fixed map[uuid.UUID]bool
	pools []questionPool
}

// refusal is the reason a question cannot be deleted, a Code constant, or ""
// if it can.
func refusal(usages []quizUsage, questionID uuid.UUID) string {
	for _, usage := range usages {
		if usage.fixed[questionID] {
			return CodeQuestionInUse
		}
	}
	for _, usage := range usages {
		for _, pool := range usage.pools {
			if pool.questions[questionID] && len(pool.questions) <= pool.need {
				return CodeRandomPoolShortage
			}
		}
	}
	return ""
}

// planDeletion splits ids, in their order, into the questions that can go and
// those a live quiz still needs. Each question that goes leaves the pools of
// usages, so the batch as a whole never takes more than the random slots can
// spare.
func planDeletion(ids []uuid.UUID, usages []quizUsage) DeleteQuestionsResult {
	result := DeleteQuestionsResult{DeletedIDs: []uuid.UUID{}, Skipped: []SkippedQuestion{}}
	for _, id := range ids {
		if reason := refusal(usages, id); reason != "" {
			result.Skipped = append(result.Skipped, SkippedQuestion{QuestionID: id, Reason: reason})
			continue
		}
		for _, usage := range usages {
			for _, pool := range usage.pools {
				delete(pool.questions, id)
			}
		}
		result.DeletedIDs = append(result.DeletedIDs, id)
	}
	return result
}

// loadUsage reads what a quiz needs of the question bank.
func loadUsage(ctx context.Context, q Querier, courseID, quizID uuid.UUID) (quizUsage, error) {
	listed, err := q.ListQuizQuestions(ctx, quizID)
	if err != nil {
		return quizUsage{}, err
	}
	fixed := fixedIDs(listed)
	usage := quizUsage{fixed: idSet(fixed)}
	demand := randomDemand(listed)
	if len(demand) == 0 {
		return usage, nil
	}
	pools, err := loadPools(ctx, q, courseID, sortedKeys(demand), fixed)
	if err != nil {
		return quizUsage{}, err
	}
	for key, need := range poolNeeds(demand, pools) {
		usage.pools = append(usage.pools, questionPool{questions: idSet(pools[key]), need: need})
	}
	return usage, nil
}

// deletedQuizzes reports which of the quizzes were deleted, which only the
// activity module knows. It must not be called inside a transaction.
func (s *Service) deletedQuizzes(ctx context.Context, quizIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	deleted := make(map[uuid.UUID]bool, len(quizIDs))
	for _, quizID := range quizIDs {
		if _, err := s.activities.Find(ctx, quizID); errors.Is(err, apperr.ErrNotFound) {
			deleted[quizID] = true
		} else if err != nil {
			return nil, err
		}
	}
	return deleted, nil
}

// deleteQuestions soft-deletes the questions of a course that no live quiz
// needs. ids must not repeat; one that is not in the bank of the course fails
// the whole call with the error of missing.
func (s *Service) deleteQuestions(
	ctx context.Context, actorID, courseID uuid.UUID, ids []uuid.UUID, missing func(uuid.UUID) error,
) (DeleteQuestionsResult, error) {
	candidates, err := s.store.QuizzesDependingOnQuestions(ctx, courseID, ids)
	if err != nil {
		return DeleteQuestionsResult{}, err
	}
	deletedQuizzes, err := s.deletedQuizzes(ctx, candidates)
	if err != nil {
		return DeleteQuestionsResult{}, err
	}

	var result DeleteQuestionsResult
	err = s.store.InTx(ctx, func(q Querier) error {
		// With the tree lock no other delete shrinks the pools counted below, and
		// no quiz saves random slots that count on them. The row locks keep
		// quizzes from listing the questions. Both last until commit.
		if txErr := q.LockQuestionCategoryTree(ctx, courseID); txErr != nil {
			return txErr
		}
		live, txErr := q.LockCourseQuestionsForDelete(ctx, courseID, ids)
		if txErr != nil {
			return txErr
		}
		found := idSet(live)
		for _, id := range ids {
			if !found[id] {
				return missing(id)
			}
		}
		// Read again under the locks. A quiz that appeared since the first look
		// was just saved, so it counts as live.
		using, txErr := q.QuizzesDependingOnQuestions(ctx, courseID, ids)
		if txErr != nil {
			return txErr
		}
		usages := make([]quizUsage, 0, len(using))
		for _, quizID := range using {
			if deletedQuizzes[quizID] {
				continue
			}
			usage, usageErr := loadUsage(ctx, q, courseID, quizID)
			if usageErr != nil {
				return usageErr
			}
			usages = append(usages, usage)
		}
		result = planDeletion(ids, usages)
		if len(result.DeletedIDs) == 0 {
			return nil
		}
		return q.DeleteQuestions(ctx, courseID, result.DeletedIDs)
	})
	if err != nil {
		return DeleteQuestionsResult{}, err
	}
	if len(result.DeletedIDs) > 0 {
		s.publish(ctx, QuestionsDeleted{CourseID: courseID, QuestionIDs: result.DeletedIDs, ActorID: actorID})
	}
	return result, nil
}

// DeleteQuestion removes a question from the bank, unless a live quiz lists it
// or needs it for its random slots. Deleted quizzes and past attempts do not
// hold it back: attempts keep the questions they were given.
func (s *Service) DeleteQuestion(ctx context.Context, actorID, questionID uuid.UUID) error {
	question, err := s.bankQuestion(ctx, actorID, questionID)
	if err != nil {
		return fmt.Errorf("quiz.DeleteQuestion: %w", err)
	}
	result, err := s.deleteQuestions(ctx, actorID, question.CourseID, []uuid.UUID{questionID},
		func(uuid.UUID) error { return apperr.ErrNotFound })
	if err != nil {
		return fmt.Errorf("quiz.DeleteQuestion: %w", err)
	}
	if len(result.Skipped) == 0 {
		return nil
	}
	if result.Skipped[0].Reason == CodeRandomPoolShortage {
		return apperr.Conflict(CodeRandomPoolShortage,
			"the random slots of a quiz need every question left in this category, add questions or remove slots first")
	}
	return apperr.Conflict(CodeQuestionInUse, "a quiz uses this question, remove it from the quiz first")
}

// BulkDeleteQuestions removes the questions of a course's bank that no live
// quiz needs, by the rules of DeleteQuestion, and reports the others.
func (s *Service) BulkDeleteQuestions(ctx context.Context, actorID, courseID uuid.UUID, questionIDs []uuid.UUID) (DeleteQuestionsResult, error) {
	if len(questionIDs) == 0 || len(questionIDs) > maxBulkDeleteQuestions {
		return DeleteQuestionsResult{}, apperr.Invalid("question_ids",
			fmt.Sprintf("must list between 1 and %d questions", maxBulkDeleteQuestions))
	}
	if err := s.manageBank(ctx, actorID, courseID); err != nil {
		return DeleteQuestionsResult{}, fmt.Errorf("quiz.BulkDeleteQuestions: %w", err)
	}
	result, err := s.deleteQuestions(ctx, actorID, courseID, uniqueIDs(questionIDs), notInBank)
	if err != nil {
		return DeleteQuestionsResult{}, fmt.Errorf("quiz.BulkDeleteQuestions: %w", err)
	}
	return result, nil
}

// notInBank refuses a batch that names a question outside the course's bank.
func notInBank(id uuid.UUID) error {
	return apperr.Invalid("question_ids", "question "+id.String()+" is not in the question bank of this course")
}

// uniqueIDs drops repeated ids and keeps the order of the others.
func uniqueIDs(ids []uuid.UUID) []uuid.UUID {
	unique := make([]uuid.UUID, 0, len(ids))
	seen := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	return unique
}

func idSet(ids []uuid.UUID) map[uuid.UUID]bool {
	set := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}
