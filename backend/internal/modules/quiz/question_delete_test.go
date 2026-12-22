package quiz

import (
	"slices"
	"testing"

	"github.com/google/uuid"
)

func newIDs(count int) []uuid.UUID {
	ids := make([]uuid.UUID, count)
	for i := range ids {
		ids[i] = uuid.New()
	}
	return ids
}

func usageOf(demand map[poolKey]int, pools map[poolKey][]uuid.UUID, fixed ...uuid.UUID) quizUsage {
	usage := quizUsage{fixed: idSet(fixed)}
	for key, need := range poolNeeds(demand, pools) {
		usage.pools = append(usage.pools, questionPool{questions: idSet(pools[key]), need: need})
	}
	return usage
}

func TestPlanDeletion(t *testing.T) {
	t.Parallel()
	bank := newIDs(40)
	parent, child, empty := uuid.New(), uuid.New(), uuid.New()
	whole := poolKey{CategoryID: parent, Subtree: true}
	leaf := poolKey{CategoryID: child}
	gone := poolKey{CategoryID: empty}
	draws := func(count int, pool []uuid.UUID) quizUsage {
		return usageOf(map[poolKey]int{whole: count}, map[poolKey][]uuid.UUID{whole: pool})
	}

	tests := []struct {
		name    string
		ids     []uuid.UUID
		usages  []quizUsage
		deleted []uuid.UUID
		reasons []string
	}{
		{name: "unused", ids: bank[:3], deleted: bank[:3]},
		{name: "listed by a quiz", ids: bank[:3], usages: []quizUsage{usageOf(nil, nil, bank[1])},
			deleted: []uuid.UUID{bank[0], bank[2]}, reasons: []string{CodeQuestionInUse}},
		{name: "surplus of a pool, counted over the batch", ids: bank, usages: []quizUsage{draws(10, bank)},
			deleted: bank[:30], reasons: slices.Repeat([]string{CodeRandomPoolShortage}, 10)},
		{name: "pool with nothing to spare", ids: bank[:2], usages: []quizUsage{draws(2, bank[:2])},
			reasons: []string{CodeRandomPoolShortage, CodeRandomPoolShortage}},
		{name: "outside of the pool", ids: bank[2:4], usages: []quizUsage{draws(2, bank[:2])}, deleted: bank[2:4]},
		// Each quiz draws for itself: the one that needs most decides.
		{name: "two quizzes on one pool", ids: bank[:5], usages: []quizUsage{draws(2, bank[:5]), draws(4, bank[:5])},
			deleted: bank[:1], reasons: slices.Repeat([]string{CodeRandomPoolShortage}, 4)},
		// The child's slot takes a question of the parent's subtree too, so of
		// four questions only one can go.
		{name: "nested pools", ids: bank[:4], usages: []quizUsage{usageOf(
			map[poolKey]int{whole: 2, leaf: 1},
			map[poolKey][]uuid.UUID{whole: bank[:4], leaf: bank[2:4]},
		)}, deleted: bank[:1], reasons: slices.Repeat([]string{CodeRandomPoolShortage}, 3)},
		{name: "listed and drawn", ids: bank[:1], usages: []quizUsage{draws(1, bank[:1]), usageOf(nil, nil, bank[0])},
			reasons: []string{CodeQuestionInUse}},
		// A quiz that is short already only holds on to the pool it is short in.
		{name: "another pool ran dry", ids: bank[:3], usages: []quizUsage{usageOf(
			map[poolKey]int{whole: 1, gone: 5},
			map[poolKey][]uuid.UUID{whole: bank[:3], gone: {}},
		)}, deleted: bank[:2], reasons: []string{CodeRandomPoolShortage}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result := planDeletion(tt.ids, tt.usages)
			if !slices.Equal(result.DeletedIDs, tt.deleted) {
				t.Errorf("deleted = %v, want %v", result.DeletedIDs, tt.deleted)
			}
			reasons := make([]string, len(result.Skipped))
			for i, question := range result.Skipped {
				reasons[i] = question.Reason
				if slices.Contains(result.DeletedIDs, question.QuestionID) {
					t.Errorf("%s is both deleted and skipped", question.QuestionID)
				}
			}
			if !slices.Equal(reasons, tt.reasons) || len(result.DeletedIDs)+len(result.Skipped) != len(tt.ids) {
				t.Errorf("skipped = %v, want %v", reasons, tt.reasons)
			}
		})
	}
}

func TestUniqueIDs(t *testing.T) {
	t.Parallel()
	ids := newIDs(3)
	if got := uniqueIDs([]uuid.UUID{ids[1], ids[0], ids[1], ids[2], ids[0]}); !slices.Equal(got, []uuid.UUID{ids[1], ids[0], ids[2]}) {
		t.Errorf("uniqueIDs = %v", got)
	}
}
