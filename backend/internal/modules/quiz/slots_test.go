package quiz

import (
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"
)

// first always picks the first candidate.
func first(int) (int, error) { return 0, nil }

func fixedChoice(id uuid.UUID, page *int32) QuestionChoice {
	return QuestionChoice{QuestionID: id, PageNumber: page}
}

func randomChoice(category uuid.UUID, page *int32) QuestionChoice {
	return QuestionChoice{SlotType: SlotRandom, CategoryID: &category, PageNumber: page}
}

func TestNormalizeChoices(t *testing.T) {
	t.Parallel()
	q1, q2, cat := uuid.New(), uuid.New(), uuid.New()

	got, err := normalizeChoices([]QuestionChoice{
		fixedChoice(q1, nil), randomChoice(cat, ptr(int32(3))), fixedChoice(q2, nil),
		randomChoice(cat, ptr(int32(7))),
	})
	if err != nil {
		t.Fatalf("normalizeChoices: %v", err)
	}
	pages := make([]int32, len(got))
	for i, choice := range got {
		pages[i] = *choice.PageNumber
	}
	// Pages carry over and their gaps close: 1, 3, 3, 7 becomes 1, 2, 2, 3.
	if !slices.Equal(pages, []int32{1, 2, 2, 3}) || got[0].SlotType != SlotFixed || got[1].SlotType != SlotRandom {
		t.Errorf("normalized = %+v (pages %v)", got, pages)
	}

	tests := []struct {
		name    string
		choices []QuestionChoice
		field   string
	}{
		{name: "fixed without question", choices: []QuestionChoice{{}}, field: "question_id"},
		{name: "fixed with category", choices: []QuestionChoice{{QuestionID: q1, CategoryID: &cat}}, field: "random_category_id"},
		{name: "random without category", choices: []QuestionChoice{{SlotType: SlotRandom}}, field: "random_category_id"},
		{name: "random with question", choices: []QuestionChoice{{SlotType: SlotRandom, CategoryID: &cat, QuestionID: q1}}, field: "question_id"},
		{name: "unknown slot type", choices: []QuestionChoice{{SlotType: "lucky", QuestionID: q1}}, field: "slot_type"},
		{name: "question twice", choices: []QuestionChoice{fixedChoice(q1, nil), fixedChoice(q1, nil)}, field: "questions"},
		{name: "zero points", choices: []QuestionChoice{{QuestionID: q1, Points: ptr(0.0)}}, field: "points"},
		{name: "page 0", choices: []QuestionChoice{fixedChoice(q1, ptr(int32(0)))}, field: "page_number"},
		{name: "page going back", choices: []QuestionChoice{
			fixedChoice(q1, ptr(int32(2))), fixedChoice(q2, ptr(int32(1))),
		}, field: "page_number"},
		{name: "too many", choices: make([]QuestionChoice, maxQuizQuestions+1), field: "questions"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := normalizeChoices(tt.choices); invalidField(err) != tt.field {
				t.Errorf("normalizeChoices = %v, want field %q", err, tt.field)
			}
		})
	}
}

func TestShortPool(t *testing.T) {
	t.Parallel()
	q1, q2, q3 := uuid.New(), uuid.New(), uuid.New()
	parent, child, other := uuid.New(), uuid.New(), uuid.New()
	// The parent's subtree holds q1 and q2, the child holds q1, and an
	// unrelated category holds q3.
	subtree := poolKey{CategoryID: parent, Subtree: true}
	leaf := poolKey{CategoryID: child}
	apart := poolKey{CategoryID: other}
	pools := map[poolKey][]uuid.UUID{subtree: {q1, q2}, leaf: {q1}, apart: {q3}}

	tests := []struct {
		name   string
		demand map[poolKey]int
		short  bool
	}{
		{name: "one slot each", demand: map[poolKey]int{subtree: 1, leaf: 1, apart: 1}},
		{name: "subtree full", demand: map[poolKey]int{subtree: 2}},
		{name: "two from the child", demand: map[poolKey]int{leaf: 2}, short: true},
		// The child's slot uses up a question of the parent's subtree too.
		{name: "nested pools overflow", demand: map[poolKey]int{subtree: 2, leaf: 1}, short: true},
		{name: "empty pool", demand: map[poolKey]int{{CategoryID: uuid.New()}: 1}, short: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if short := shortPool(tt.demand, pools); short != tt.short {
				t.Errorf("shortPool = %v, want %v", short, tt.short)
			}
		})
	}
}

func TestDrawRandom(t *testing.T) {
	t.Parallel()
	q1, q2, q3, fixed := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	parent, child := uuid.New(), uuid.New()
	pools := map[poolKey][]uuid.UUID{
		{CategoryID: parent, Subtree: true}: {q1, q2},
		{CategoryID: child}:                 {q1},
	}
	listed := []QuizQuestion{
		{SlotType: SlotFixed, QuestionID: fixed},
		{SlotType: SlotRandom, CategoryID: &parent, IncludeSubcategories: true},
		{SlotType: SlotRandom, CategoryID: &child},
	}

	// Drawn in the listed order, the parent's slot would take q1 and leave the
	// child's slot with nothing; the smaller pool picks first instead.
	picks, err := drawRandom(listed, pools, map[uuid.UUID]bool{fixed: true}, first)
	if err != nil || picks[1] != q2 || picks[2] != q1 || len(picks) != 2 {
		t.Fatalf("drawRandom = %v, %v", picks, err)
	}

	// A question used elsewhere in the attempt is never drawn again.
	_, err = drawRandom(listed, pools, map[uuid.UUID]bool{q2: true}, first)
	if conflictCode(err) != CodeRandomShortage {
		t.Errorf("drawRandom with q2 taken = %v, want %s", err, CodeRandomShortage)
	}

	failing := errors.New("no entropy")
	if _, err = drawRandom(listed, pools, map[uuid.UUID]bool{}, func(int) (int, error) { return 0, failing }); !errors.Is(err, failing) {
		t.Errorf("drawRandom with a failing pick = %v", err)
	}

	// Every draw is a distinct question of its pool.
	wide := map[poolKey][]uuid.UUID{{CategoryID: parent}: {q1, q2, q3}}
	slots := []QuizQuestion{
		{SlotType: SlotRandom, CategoryID: &parent}, {SlotType: SlotRandom, CategoryID: &parent},
		{SlotType: SlotRandom, CategoryID: &parent},
	}
	for range 20 {
		picks, err = drawRandom(slots, wide, map[uuid.UUID]bool{}, cryptoPick)
		if err != nil {
			t.Fatal(err)
		}
		drawn := map[uuid.UUID]bool{picks[0]: true, picks[1]: true, picks[2]: true}
		if len(drawn) != 3 {
			t.Fatalf("drew a question twice: %v", picks)
		}
	}
}

func TestBuildSlotsKeepsPages(t *testing.T) {
	t.Parallel()
	q1, q2, q3, q4 := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	byID := map[uuid.UUID]Question{q1: {ID: q1}, q2: {ID: q2}, q3: {ID: q3}, q4: {ID: q4}}
	listed := []QuizQuestion{
		{QuestionID: q1, PageNumber: 1}, {QuestionID: q2, PageNumber: 1},
		{QuestionID: q3, PageNumber: 2}, {QuestionID: q4, PageNumber: 2},
	}
	slots, err := buildSlots(listed, byID, Settings{ShuffleQuestions: true}, nil, reverse)
	if err != nil {
		t.Fatal(err)
	}
	got := []uuid.UUID{slots[0].QuestionID, slots[1].QuestionID, slots[2].QuestionID, slots[3].QuestionID}
	// Shuffled within each page, the pages in order.
	if !slices.Equal(got, []uuid.UUID{q2, q1, q4, q3}) || slots[0].PageNumber != 1 || slots[2].PageNumber != 2 {
		t.Errorf("slots = %+v", slots)
	}
	// An attempt from before pages shows page 1.
	if (Slot{}).page() != 1 {
		t.Error("a slot without a page is not on page 1")
	}
}
