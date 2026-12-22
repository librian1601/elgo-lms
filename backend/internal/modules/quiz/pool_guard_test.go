package quiz

import (
	"maps"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/google/uuid"
)

// clone is a layout to change without changing b.
func (b bankLayout) clone() bankLayout {
	questions := make(map[uuid.UUID][]uuid.UUID, len(b.questions))
	for category, ids := range b.questions {
		questions[category] = slices.Clone(ids)
	}
	return bankLayout{parents: maps.Clone(b.parents), questions: questions}
}

// refuses reports whether guardPools would refuse the change for one quiz.
func (b bankLayout) refuses(demand map[poolKey]int, fixed map[uuid.UUID]bool, change func(bankLayout)) bool {
	after := b.clone()
	change(after)
	return drained(demand, b.pools(demand, fixed), after.pools(demand, fixed))
}

func TestBankLayoutChanges(t *testing.T) {
	t.Parallel()
	// parent holds a and b, and a holds deep; outside is a tree of its own.
	parent, a, b, deep, outside := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	inParent, inA, inB, inDeep := newIDs(1), newIDs(2), newIDs(2), newIDs(1)
	bank := bankLayout{
		parents:   map[uuid.UUID]uuid.UUID{parent: uuid.Nil, a: parent, b: parent, deep: a, outside: uuid.Nil},
		questions: map[uuid.UUID][]uuid.UUID{parent: inParent, a: inA, b: inB, deep: inDeep},
	}
	tree := func(id uuid.UUID) poolKey { return poolKey{CategoryID: id, Subtree: true} }
	only := func(id uuid.UUID) poolKey { return poolKey{CategoryID: id} }
	move := func(target uuid.UUID, ids ...uuid.UUID) func(bankLayout) {
		return func(bank bankLayout) { bank.moveQuestions(ids, target) }
	}
	reparent := func(id uuid.UUID, to *uuid.UUID) func(bankLayout) {
		return func(bank bankLayout) { bank.moveCategory(id, to) }
	}
	dissolve := func(id, target uuid.UUID) func(bankLayout) {
		return func(bank bankLayout) { bank.dissolveCategory(id, target) }
	}

	tests := []struct {
		name    string
		demand  map[poolKey]int
		fixed   []uuid.UUID
		change  func(bankLayout)
		refused bool
	}{
		{name: "surplus leaves", demand: map[poolKey]int{only(a): 1}, change: move(outside, inA[0])},
		{name: "needed question leaves", demand: map[poolKey]int{only(a): 2}, change: move(outside, inA[0]), refused: true},
		{name: "batch takes more than the surplus", demand: map[poolKey]int{only(a): 1}, change: move(outside, inA...), refused: true},
		{name: "to where it is already", demand: map[poolKey]int{only(a): 2}, change: move(a, inA...)},
		{name: "the quiz lists the other one", demand: map[poolKey]int{only(a): 1}, fixed: inA[:1], change: move(outside, inA[1]), refused: true},
		{name: "a listed question leaves", demand: map[poolKey]int{only(a): 1}, fixed: inA[:1], change: move(outside, inA[0])},

		// The subtree of parent holds six questions.
		{name: "between subcategories", demand: map[poolKey]int{tree(parent): 6}, change: move(b, inA...)},
		{name: "between subcategories, one drawn itself", demand: map[poolKey]int{tree(parent): 1, only(a): 1}, change: move(b, inA...), refused: true},
		{name: "deeper", demand: map[poolKey]int{tree(parent): 6}, change: move(deep, inParent...)},
		{name: "deeper, out of the category itself", demand: map[poolKey]int{only(parent): 1}, change: move(deep, inParent...), refused: true},
		{name: "out of the tree", demand: map[poolKey]int{tree(parent): 5}, change: move(outside, inA...), refused: true},
		{name: "out of the tree, surplus", demand: map[poolKey]int{tree(parent): 4}, change: move(outside, inA...)},

		{name: "subcategory to the top level", demand: map[poolKey]int{tree(parent): 4}, change: reparent(a, nil), refused: true},
		{name: "subcategory to the top level, surplus", demand: map[poolKey]int{tree(parent): 3}, change: reparent(a, nil)},
		{name: "subcategory to another tree", demand: map[poolKey]int{tree(parent): 4}, change: reparent(a, &outside), refused: true},
		{name: "subcategory within the tree", demand: map[poolKey]int{tree(parent): 6}, change: reparent(a, &b)},
		{name: "subcategory takes its own pool along", demand: map[poolKey]int{tree(a): 3}, change: reparent(a, &outside)},
		{name: "subcategory leaves questions of its own only", demand: map[poolKey]int{only(parent): 1}, change: reparent(a, nil)},

		{name: "contents to the parent", demand: map[poolKey]int{tree(parent): 6}, change: dissolve(a, parent)},
		{name: "contents out of the tree", demand: map[poolKey]int{tree(parent): 4}, change: dissolve(a, outside), refused: true},
		{name: "contents out of the tree, surplus", demand: map[poolKey]int{tree(parent): 3}, change: dissolve(a, outside)},
		{name: "subcategory of it is drawn", demand: map[poolKey]int{tree(deep): 1}, change: dissolve(a, outside)},

		// Short before the change: it may lose nothing more, but gain.
		{name: "short pool loses", demand: map[poolKey]int{only(a): 5}, change: move(outside, inA[0]), refused: true},
		{name: "short pool gains", demand: map[poolKey]int{only(a): 5}, change: move(a, inB...)},
		{name: "short pool elsewhere", demand: map[poolKey]int{only(outside): 5}, change: move(b, inA...)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if refused := bank.refuses(tt.demand, idSet(tt.fixed), tt.change); refused != tt.refused {
				t.Errorf("refused = %v, want %v", refused, tt.refused)
			}
		})
	}
}

// On random banks, a change is refused exactly when the quiz, whose slots could
// all be drawn before, can no longer draw them after it.
func TestDrainedMatchesDraw(t *testing.T) {
	t.Parallel()
	random := rand.New(rand.NewPCG(1, 2))
	draws := func(demand map[poolKey]int, pools map[poolKey][]uuid.UUID) bool {
		var listed []QuizQuestion
		for key, count := range demand {
			for range count {
				listed = append(listed, QuizQuestion{SlotType: SlotRandom, CategoryID: &key.CategoryID, IncludeSubcategories: key.Subtree})
			}
		}
		_, err := drawRandom(listed, pools, map[uuid.UUID]bool{}, first)
		return err == nil
	}

	outcomes := map[bool]int{}
	for outcomes[false]+outcomes[true] < 4000 {
		categories := newIDs(2 + random.IntN(5))
		bank := bankLayout{parents: map[uuid.UUID]uuid.UUID{}, questions: map[uuid.UUID][]uuid.UUID{}}
		var all []uuid.UUID
		for i, id := range categories {
			bank.parents[id] = uuid.Nil
			if i > 0 && random.IntN(4) > 0 {
				bank.parents[id] = categories[random.IntN(i)]
			}
			bank.questions[id] = newIDs(random.IntN(4))
			all = append(all, bank.questions[id]...)
		}
		anywhere := func() uuid.UUID { return categories[random.IntN(len(categories))] }
		demand := map[poolKey]int{}
		for range 1 + random.IntN(3) {
			demand[poolKey{CategoryID: anywhere(), Subtree: random.IntN(2) == 0}] += 1 + random.IntN(2)
		}
		random.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
		fixed := idSet(all[:random.IntN(len(all)/3+1)])
		if !draws(demand, bank.pools(demand, fixed)) {
			continue
		}

		source, target := anywhere(), anywhere()
		var change func(bankLayout)
		kind := random.IntN(3)
		switch {
		case kind == 0:
			moving := all[:random.IntN(len(all)+1)]
			change = func(bank bankLayout) { bank.moveQuestions(moving, target) }
		case source == target || bank.below(target, source):
			continue // The service refuses cycles before the guard.
		case kind == 1:
			change = func(bank bankLayout) { bank.moveCategory(source, &target) }
		case demand[poolKey{CategoryID: source}]+demand[poolKey{CategoryID: source, Subtree: true}] > 0:
			continue // A category that is drawn from is not deleted.
		default:
			change = func(bank bankLayout) { bank.dissolveCategory(source, target) }
		}

		after := bank.clone()
		change(after)
		refused, drawable := bank.refuses(demand, fixed, change), draws(demand, after.pools(demand, fixed))
		if refused == drawable {
			t.Fatalf("refused = %v, but the slots can be drawn = %v\ndemand %v\nbefore %+v\nafter %+v", refused, drawable, demand, bank, after)
		}
		outcomes[refused]++
	}
	if outcomes[true] < 200 || outcomes[false] < 200 {
		t.Errorf("one-sided cases: %v", outcomes)
	}
}
