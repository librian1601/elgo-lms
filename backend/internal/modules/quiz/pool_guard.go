package quiz

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// bankLayout is how the question bank of a course is arranged. Changes are
// tried on it before they are made, see guardPools.
type bankLayout struct {
	// parents holds the parent of every live category, uuid.Nil at the top level.
	parents map[uuid.UUID]uuid.UUID
	// questions holds the live questions directly in each category.
	questions map[uuid.UUID][]uuid.UUID
}

// moveQuestions puts live questions, listed once each, into target.
func (b bankLayout) moveQuestions(ids []uuid.UUID, target uuid.UUID) {
	moving := idSet(ids)
	for category, questions := range b.questions {
		b.questions[category] = slices.DeleteFunc(questions, func(id uuid.UUID) bool { return moving[id] })
	}
	b.questions[target] = append(b.questions[target], ids...)
}

// moveCategory puts a category, with everything below it, under parent, or at
// the top level for nil.
func (b bankLayout) moveCategory(id uuid.UUID, parent *uuid.UUID) {
	b.parents[id] = valueOr(parent, uuid.Nil)
}

// dissolveCategory removes a category and leaves its questions and direct
// subcategories to target.
func (b bankLayout) dissolveCategory(id, target uuid.UUID) {
	for category, parent := range b.parents {
		if parent == id {
			b.parents[category] = target
		}
	}
	b.questions[target] = append(b.questions[target], b.questions[id]...)
	delete(b.questions, id)
	delete(b.parents, id)
}

// below reports whether a category is somewhere under ancestor.
func (b bankLayout) below(category, ancestor uuid.UUID) bool {
	for range maxQuestionCategoryDepth {
		category = b.parents[category]
		if category == ancestor || category == uuid.Nil {
			return category == ancestor
		}
	}
	return false
}

// pools is loadPools on the layout: the questions each pool of demand draws
// from, but for exclude.
func (b bankLayout) pools(demand map[poolKey]int, exclude map[uuid.UUID]bool) map[poolKey][]uuid.UUID {
	pools := make(map[poolKey][]uuid.UUID, len(demand))
	for key := range demand {
		pool := []uuid.UUID{}
		for category, questions := range b.questions {
			if category != key.CategoryID && (!key.Subtree || !b.below(category, key.CategoryID)) {
				continue
			}
			for _, id := range questions {
				if !exclude[id] {
					pool = append(pool, id)
				}
			}
		}
		pools[key] = pool
	}
	return pools
}

// drained reports whether a pool lost questions its random slots need: the
// rule by which refusal holds back a delete. A pool that was short before and
// loses nothing does not count, so a bank can always be put in order.
func drained(demand map[poolKey]int, before, after map[poolKey][]uuid.UUID) bool {
	for key, need := range poolNeeds(demand, after) {
		if size := len(after[key]); size < len(before[key]) && size < need {
			return true
		}
	}
	return false
}

// deletedQuizzes finds the deleted quizzes among those that list one of the
// questions or draw random ones from the course's bank. Only the activity
// module knows, and it must not be asked inside a transaction.
func (s *Service) deletedQuizzes(ctx context.Context, courseID uuid.UUID, questionIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	quizIDs, err := s.store.QuizzesDependingOnQuestions(ctx, courseID, questionIDs)
	if err != nil {
		return nil, err
	}
	deleted := make(map[uuid.UUID]bool, len(quizIDs))
	for _, quizID := range quizIDs {
		if _, err = s.activities.Find(ctx, quizID); errors.Is(err, apperr.ErrNotFound) {
			deleted[quizID] = true
		} else if err != nil {
			return nil, err
		}
	}
	return deleted, nil
}

// guardPools refuses a change of where questions or categories are if it takes
// from a random slot of a live quiz a question it needs. The change is tried
// on the layout of the bank, so nothing is written yet. The caller holds
// LockQuestionCategoryTree: until it commits, no other request changes the
// pools, or saves random slots that count on them. Quizzes missing from
// deletedQuizzes count as live, including one saved since that was read.
func guardPools(ctx context.Context, q Querier, courseID uuid.UUID, deletedQuizzes map[uuid.UUID]bool, change func(bankLayout)) error {
	quizIDs, err := q.QuizzesDependingOnQuestions(ctx, courseID, nil)
	if err != nil {
		return err
	}
	type draw struct {
		demand map[poolKey]int
		fixed  map[uuid.UUID]bool
		before map[poolKey][]uuid.UUID
	}
	draws := make([]draw, 0, len(quizIDs))
	for _, quizID := range quizIDs {
		if deletedQuizzes[quizID] {
			continue
		}
		listed, listErr := q.ListQuizQuestions(ctx, quizID)
		if listErr != nil {
			return listErr
		}
		draws = append(draws, draw{demand: randomDemand(listed), fixed: idSet(fixedIDs(listed))})
	}
	if len(draws) == 0 {
		return nil
	}

	layout, err := q.QuestionBankLayout(ctx, courseID)
	if err != nil {
		return err
	}
	for i := range draws {
		draws[i].before = layout.pools(draws[i].demand, draws[i].fixed)
	}
	change(layout)
	for _, d := range draws {
		if drained(d.demand, d.before, layout.pools(d.demand, d.fixed)) {
			return apperr.Conflict(CodeRandomPoolShortage,
				"the random slots of a quiz need the questions this change takes from their category, add questions or remove slots first")
		}
	}
	return nil
}
