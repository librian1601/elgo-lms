package quiz

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"slices"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// poolKey names the questions a random slot draws from: the live questions of
// a category, or of the category and every category below it.
type poolKey struct {
	CategoryID uuid.UUID
	Subtree    bool
}

// pickFunc returns an index in [0, n), each with the same chance.
type pickFunc func(n int) (int, error)

// cryptoPick draws on crypto/rand, so that students cannot predict which
// questions another attempt gets.
func cryptoPick(n int) (int, error) {
	j, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0, fmt.Errorf("quiz.pick: %w", err)
	}
	return int(j.Int64()), nil
}

// normalizeChoices checks a slot list before anything is read and fills in
// the defaults: the slot type, and the page, which carries over from the entry
// before. Pages must not decrease along the list; gaps are closed, so the
// pages are numbered 1, 2, 3 and so on.
func normalizeChoices(choices []QuestionChoice) ([]QuestionChoice, error) {
	if len(choices) > maxQuizQuestions {
		return nil, apperr.Invalid("questions", "at most 500 questions")
	}
	normalized := make([]QuestionChoice, len(choices))
	fixed := make(map[uuid.UUID]bool, len(choices))
	previous := int32(1)
	for i, choice := range choices {
		switch choice.SlotType {
		case "", SlotFixed:
			choice.SlotType = SlotFixed
			if choice.QuestionID == uuid.Nil {
				return nil, apperr.Invalid("question_id", "is required for a fixed slot")
			}
			if choice.CategoryID != nil || choice.IncludeSubcategories {
				return nil, apperr.Invalid("random_category_id", "is only for random slots")
			}
			if fixed[choice.QuestionID] {
				return nil, apperr.Invalid("questions", "lists a question twice")
			}
			fixed[choice.QuestionID] = true
		case SlotRandom:
			if choice.CategoryID == nil {
				return nil, apperr.Invalid("random_category_id", "is required for a random slot")
			}
			if choice.QuestionID != uuid.Nil {
				return nil, apperr.Invalid("question_id", "is only for fixed slots")
			}
		default:
			return nil, apperr.Invalid("slot_type", "must be fixed or random")
		}
		if choice.Points != nil {
			if err := checkPoints("points", *choice.Points); err != nil {
				return nil, err
			}
		}
		page := previous
		if choice.PageNumber != nil {
			page = *choice.PageNumber
			if page < 1 || page > maxQuizQuestions {
				return nil, apperr.Invalid("page_number", "must be between 1 and 500")
			}
			if page < previous {
				return nil, apperr.Invalid("page_number", "must not decrease along the list")
			}
		}
		previous = page
		choice.PageNumber = &page
		normalized[i] = choice
	}
	// Close the gaps: 1, 3, 3, 7 becomes 1, 2, 2, 3.
	next, last := int32(0), int32(0)
	for i := range normalized {
		if *normalized[i].PageNumber != last {
			last = *normalized[i].PageNumber
			next++
		}
		page := next
		normalized[i].PageNumber = &page
	}
	return normalized, nil
}

// randomDemand counts the random slots that draw from each pool.
func randomDemand(listed []QuizQuestion) map[poolKey]int {
	demand := map[poolKey]int{}
	for _, entry := range listed {
		if entry.SlotType == SlotRandom {
			demand[entry.pool()]++
		}
	}
	return demand
}

// fixedIDs lists the questions of the fixed slots.
func fixedIDs(listed []QuizQuestion) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(listed))
	for _, entry := range listed {
		if entry.SlotType != SlotRandom {
			ids = append(ids, entry.QuestionID)
		}
	}
	return ids
}

// sortedKeys orders the pools for reproducible checks and messages.
func sortedKeys(demand map[poolKey]int) []poolKey {
	keys := make([]poolKey, 0, len(demand))
	for key := range demand {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(a, b poolKey) int {
		if c := cmp.Compare(a.CategoryID.String(), b.CategoryID.String()); c != 0 {
			return c
		}
		switch {
		case a.Subtree == b.Subtree:
			return 0
		case a.Subtree:
			return 1
		default:
			return -1
		}
	})
	return keys
}

// poolNeeds counts, for each pool, the random slots that draw from it or from
// a pool within it. The pools of a category tree are nested or disjoint, a
// laminar family, so every slot can get a question of its own exactly when no
// pool holds fewer questions than it needs (Hall's condition, which for a
// laminar family needs checking on the pools themselves only). Slots of an
// empty pool get no question anywhere, so they add to no other pool's need.
func poolNeeds(demand map[poolKey]int, pools map[poolKey][]uuid.UUID) map[poolKey]int {
	sets := make(map[poolKey]map[uuid.UUID]bool, len(pools))
	for key, ids := range pools {
		sets[key] = idSet(ids)
	}
	within := func(inner, outer map[uuid.UUID]bool) bool {
		if len(inner) > len(outer) {
			return false
		}
		for id := range inner {
			if !outer[id] {
				return false
			}
		}
		return true
	}
	needs := make(map[poolKey]int, len(demand))
	for outer := range demand {
		for inner, count := range demand {
			if inner == outer || (len(sets[inner]) > 0 && within(sets[inner], sets[outer])) {
				needs[outer] += count
			}
		}
	}
	return needs
}

// shortPool reports whether a pool cannot serve the random slots that need it.
func shortPool(demand map[poolKey]int, pools map[poolKey][]uuid.UUID) bool {
	for key, need := range poolNeeds(demand, pools) {
		if need > len(pools[key]) {
			return true
		}
	}
	return false
}

// drawRandom picks a question for every random slot of listed, each one once
// and none of used, which it extends. Slots with smaller pools pick first: in
// a laminar family that fills every slot whenever shortPool reports no
// shortage, since a pool picked from is either within each later one or apart
// from it. It returns the picks by index in listed.
func drawRandom(listed []QuizQuestion, pools map[poolKey][]uuid.UUID, used map[uuid.UUID]bool, pick pickFunc) (map[int]uuid.UUID, error) {
	order := make([]int, 0, len(listed))
	for i, entry := range listed {
		if entry.SlotType == SlotRandom {
			order = append(order, i)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Compare(len(pools[listed[a].pool()]), len(pools[listed[b].pool()]))
	})
	picks := make(map[int]uuid.UUID, len(order))
	for _, i := range order {
		pool := pools[listed[i].pool()]
		candidates := make([]uuid.UUID, 0, len(pool))
		for _, id := range pool {
			if !used[id] {
				candidates = append(candidates, id)
			}
		}
		if len(candidates) == 0 {
			return nil, apperr.Conflict(CodeRandomShortage,
				"the question bank no longer has enough questions for the random slots of this quiz")
		}
		j, err := pick(len(candidates))
		if err != nil {
			return nil, err
		}
		picks[i] = candidates[j]
		used[candidates[j]] = true
	}
	return picks, nil
}

// loadPools reads the pool of each key from the course's live questions,
// leaving out exclude. A category that is gone, or of another course, has an
// empty pool.
func loadPools(ctx context.Context, q Querier, courseID uuid.UUID, keys []poolKey, exclude []uuid.UUID) (map[poolKey][]uuid.UUID, error) {
	if exclude == nil {
		exclude = []uuid.UUID{}
	}
	pools := make(map[poolKey][]uuid.UUID, len(keys))
	for _, key := range keys {
		categories := []uuid.UUID{key.CategoryID}
		if key.Subtree {
			subtree, err := q.ListQuestionCategorySubtreeIDs(ctx, courseID, key.CategoryID)
			if err != nil {
				return nil, err
			}
			categories = subtree
		}
		if len(categories) == 0 {
			pools[key] = []uuid.UUID{}
			continue
		}
		ids, err := q.ListLiveQuestionIDsInCategories(ctx, courseID, categories, exclude)
		if err != nil {
			return nil, err
		}
		pools[key] = ids
	}
	return pools, nil
}

// checkRandomSlots refuses random slots of categories outside the course, and
// slot lists the bank cannot fill.
func checkRandomSlots(ctx context.Context, q Querier, courseID uuid.UUID, listed []QuizQuestion) error {
	demand := randomDemand(listed)
	if len(demand) == 0 {
		return nil
	}
	keys := sortedKeys(demand)
	for _, key := range keys {
		// Locked until commit: a category that quizzes draw from cannot be
		// deleted, see DeleteQuestionCategory.
		if _, err := q.LockQuestionCategoryForShare(ctx, courseID, key.CategoryID); err != nil {
			if errors.Is(err, apperr.ErrNotFound) {
				return apperr.Invalid("random_category_id",
					"category "+key.CategoryID.String()+" is not a question category of this course")
			}
			return err
		}
	}
	pools, err := loadPools(ctx, q, courseID, keys, fixedIDs(listed))
	if err != nil {
		return err
	}
	if shortPool(demand, pools) {
		return apperr.Conflict(CodeRandomShortage,
			"the question bank does not have enough questions for these random slots, besides the questions the quiz lists already")
	}
	return nil
}

// availableCounts is the size of each random slot's pool, the quiz's fixed
// questions left out.
func availableCounts(ctx context.Context, q Querier, courseID uuid.UUID, listed []QuizQuestion) (map[poolKey]int, error) {
	demand := randomDemand(listed)
	if len(demand) == 0 {
		return map[poolKey]int{}, nil
	}
	pools, err := loadPools(ctx, q, courseID, sortedKeys(demand), fixedIDs(listed))
	if err != nil {
		return nil, err
	}
	counts := make(map[poolKey]int, len(pools))
	for key, ids := range pools {
		counts[key] = len(ids)
	}
	return counts, nil
}

// shuffleWithinPages shuffles the slots of each page among themselves; pages
// keep their order. slots must be sorted by page.
func shuffleWithinPages(slots []Slot, shuffle shuffleFunc) error {
	for start := 0; start < len(slots); {
		end := start + 1
		for end < len(slots) && slots[end].page() == slots[start].page() {
			end++
		}
		if page := slots[start:end]; len(page) > 1 {
			if err := shuffle(len(page), func(i, j int) { page[i], page[j] = page[j], page[i] }); err != nil {
				return err
			}
		}
		start = end
	}
	return nil
}
