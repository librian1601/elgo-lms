package gradebook

import (
	"math"
	"testing"

	"github.com/google/uuid"
)

func ptr[T any](v T) *T { return &v }

// Fixed IDs keep the cases readable.
var (
	catA  = uuid.MustParse("00000000-0000-7000-8000-0000000000a1")
	catB  = uuid.MustParse("00000000-0000-7000-8000-0000000000b1")
	catZ  = uuid.MustParse("00000000-0000-7000-8000-0000000000f1")
	item1 = uuid.MustParse("00000000-0000-7000-8000-000000000001")
	item2 = uuid.MustParse("00000000-0000-7000-8000-000000000002")
	item3 = uuid.MustParse("00000000-0000-7000-8000-000000000003")
	item4 = uuid.MustParse("00000000-0000-7000-8000-000000000004")
)

func category(id uuid.UUID, weight float64) Category {
	return Category{ID: id, Weight: weight}
}

func item(id uuid.UUID, cat *uuid.UUID, maxScore, weight float64) Item {
	return Item{ID: id, CategoryID: cat, MaxScore: maxScore, Weight: weight, SourceType: SourceManual}
}

func hidden(i Item) Item {
	i.IsHidden = true
	return i
}

func sameFloat(got *float64, want *float64) bool {
	if got == nil || want == nil {
		return got == want
	}
	return math.Abs(*got-*want) < 1e-9
}

func show(v *float64) any {
	if v == nil {
		return "nil"
	}
	return *v
}

func TestCalculateFinalPercentage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		categories []Category
		items      []Item
		scores     map[uuid.UUID]float64
		weighted   bool
		final      *float64
		letter     string
	}{
		{
			name:  "no items",
			final: nil,
		},
		{
			name:   "nothing graded yet",
			items:  []Item{item(item1, nil, 100, 1), item(item2, nil, 100, 1)},
			scores: map[uuid.UUID]float64{},
			final:  nil,
		},
		{
			name:   "equal item weights",
			items:  []Item{item(item1, nil, 100, 1), item(item2, nil, 100, 1)},
			scores: map[uuid.UUID]float64{item1: 80, item2: 60},
			final:  ptr(70.0), letter: "B",
		},
		{
			name:   "item weights 3 to 1",
			items:  []Item{item(item1, nil, 100, 3), item(item2, nil, 100, 1)},
			scores: map[uuid.UUID]float64{item1: 80, item2: 60},
			final:  ptr(75.0), letter: "B",
		},
		{
			name:   "different maximum scores are normalized",
			items:  []Item{item(item1, nil, 10, 1), item(item2, nil, 50, 1)},
			scores: map[uuid.UUID]float64{item1: 8, item2: 30},
			final:  ptr(70.0), letter: "B",
		},
		{
			name:   "ungraded items are left out, not taken as 0",
			items:  []Item{item(item1, nil, 100, 1), item(item2, nil, 100, 1)},
			scores: map[uuid.UUID]float64{item1: 90},
			final:  ptr(90.0), letter: "A",
		},
		{
			name:   "an item of weight 0 does not count",
			items:  []Item{item(item1, nil, 100, 1), item(item2, nil, 100, 0)},
			scores: map[uuid.UUID]float64{item1: 50, item2: 100},
			final:  ptr(50.0), letter: "D",
		},
		{
			name:   "only items of weight 0 give no final grade",
			items:  []Item{item(item1, nil, 100, 0)},
			scores: map[uuid.UUID]float64{item1: 100},
			final:  nil,
		},
		{
			name:   "hidden items do not count",
			items:  []Item{item(item1, nil, 100, 1), hidden(item(item2, nil, 100, 1))},
			scores: map[uuid.UUID]float64{item1: 40, item2: 100},
			final:  ptr(40.0), letter: "D",
		},
		{
			name:   "scores are kept between 0 and the maximum",
			items:  []Item{item(item1, nil, 10, 1), item(item2, nil, 10, 1)},
			scores: map[uuid.UUID]float64{item1: 15, item2: -5},
			final:  ptr(50.0), letter: "D",
		},
		{
			name:   "thirds are rounded to two decimals",
			items:  []Item{item(item1, nil, 3, 1)},
			scores: map[uuid.UUID]float64{item1: 1},
			final:  ptr(33.33), letter: "E",
		},
		{
			name:       "categories of weight 0 leave the item mode on",
			categories: []Category{category(catA, 0)},
			items:      []Item{item(item1, &catA, 100, 1), item(item2, nil, 100, 1)},
			scores:     map[uuid.UUID]float64{item1: 100, item2: 50},
			final:      ptr(75.0), letter: "B",
		},
		{
			name:       "weighted categories 60/40",
			categories: []Category{category(catA, 60), category(catB, 40)},
			items: []Item{
				item(item1, &catA, 100, 1), item(item2, &catA, 100, 1), item(item3, &catB, 100, 1),
			},
			scores:   map[uuid.UUID]float64{item1: 80, item2: 100, item3: 50},
			weighted: true, final: ptr(74.0), letter: "B",
		},
		{
			name:       "category weights are relative when they do not add up to 100",
			categories: []Category{category(catA, 30), category(catB, 10)},
			items:      []Item{item(item1, &catA, 100, 1), item(item3, &catB, 100, 1)},
			scores:     map[uuid.UUID]float64{item1: 90, item3: 50},
			weighted:   true, final: ptr(80.0), letter: "B",
		},
		{
			name:       "a category without grades does not drag the final grade down",
			categories: []Category{category(catA, 60), category(catB, 40)},
			items:      []Item{item(item1, &catA, 100, 1), item(item3, &catB, 100, 1)},
			scores:     map[uuid.UUID]float64{item1: 90},
			weighted:   true, final: ptr(90.0), letter: "A",
		},
		{
			name:       "item weights apply inside a category",
			categories: []Category{category(catA, 50), category(catB, 50)},
			items: []Item{
				item(item1, &catA, 100, 3), item(item2, &catA, 100, 1), item(item3, &catB, 100, 1),
			},
			// catA: (3*100 + 1*60) / 4 = 90; final: (90 + 70) / 2 = 80.
			scores:   map[uuid.UUID]float64{item1: 100, item2: 60, item3: 70},
			weighted: true, final: ptr(80.0), letter: "B",
		},
		{
			name:       "items without a weighted category do not count in weighted mode",
			categories: []Category{category(catA, 100), category(catZ, 0)},
			items: []Item{
				item(item1, &catA, 100, 1), item(item2, nil, 100, 1), item(item4, &catZ, 100, 1),
			},
			scores:   map[uuid.UUID]float64{item1: 60, item2: 100, item4: 100},
			weighted: true, final: ptr(60.0), letter: "C",
		},
		{
			name:       "nothing graded in weighted categories gives no final grade",
			categories: []Category{category(catA, 100)},
			items:      []Item{item(item1, &catA, 100, 1), item(item2, nil, 100, 1)},
			scores:     map[uuid.UUID]float64{item2: 100},
			weighted:   true, final: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := Calculate(tt.categories, tt.items, tt.scores)
			if got.Weighted != tt.weighted {
				t.Errorf("weighted = %v, want %v", got.Weighted, tt.weighted)
			}
			if !sameFloat(got.FinalPercentage, tt.final) {
				t.Errorf("final = %v, want %v", show(got.FinalPercentage), show(tt.final))
			}
			if got.Letter != tt.letter {
				t.Errorf("letter = %q, want %q", got.Letter, tt.letter)
			}
			if got.FinalPercentage == nil {
				return
			}
			// The contributions of the counted items make up the final grade,
			// and their shares add up to 100.
			var contributions, shares float64
			for _, outcome := range got.Items {
				contributions += outcome.Contribution
				shares += outcome.EffectiveWeight
			}
			if math.Abs(contributions-*got.FinalPercentage) > 0.02 {
				t.Errorf("contributions add up to %v, want %v", contributions, *got.FinalPercentage)
			}
			if math.Abs(shares-100) > 0.02 {
				t.Errorf("effective weights add up to %v, want 100", shares)
			}
		})
	}
}

func TestCalculateBreakdown(t *testing.T) {
	t.Parallel()
	categories := []Category{category(catA, 60), category(catB, 40)}
	items := []Item{
		item(item1, &catA, 100, 1), item(item2, &catA, 50, 1),
		item(item3, &catB, 100, 1), hidden(item(item4, &catB, 100, 1)),
	}
	got := Calculate(categories, items, map[uuid.UUID]float64{item1: 80, item2: 50, item4: 100})

	wantItems := map[uuid.UUID]ItemResult{
		item1: {Percent: ptr(80.0), Counts: true, Counted: true, EffectiveWeight: 50, Contribution: 40},
		item2: {Percent: ptr(100.0), Counts: true, Counted: true, EffectiveWeight: 50, Contribution: 50},
		// Ungraded: counts once graded.
		item3: {Counts: true},
		// Hidden: graded, but never counts.
		item4: {Percent: ptr(100.0)},
	}
	for id, want := range wantItems {
		outcome := got.Items[id]
		if !sameFloat(outcome.Percent, want.Percent) || outcome.Counts != want.Counts ||
			outcome.Counted != want.Counted || outcome.EffectiveWeight != want.EffectiveWeight ||
			outcome.Contribution != want.Contribution {
			t.Errorf("item %s = %+v (percent %v), want %+v (percent %v)",
				id, outcome, show(outcome.Percent), want, show(want.Percent))
		}
	}

	categoryA := got.Categories[catA]
	if !sameFloat(categoryA.Percent, ptr(90.0)) || categoryA.EffectiveWeight != 100 || categoryA.Contribution != 90 {
		t.Errorf("category A = %+v (percent %v)", categoryA, show(categoryA.Percent))
	}
	if categoryB, ok := got.Categories[catB]; ok {
		t.Errorf("category B without counted grades = %+v, want none", categoryB)
	}
	if !sameFloat(got.FinalPercentage, ptr(90.0)) || got.Letter != "A" {
		t.Errorf("final = %v %q, want 90 A", show(got.FinalPercentage), got.Letter)
	}
}

func TestCalculateIsDeterministic(t *testing.T) {
	t.Parallel()
	categories := []Category{category(catA, 33.33), category(catB, 66.67), category(catZ, 12.5)}
	items := []Item{
		item(item1, &catA, 7, 1.5), item(item2, &catB, 13, 2.25), item(item3, &catZ, 9, 0.75),
	}
	scores := map[uuid.UUID]float64{item1: 5.25, item2: 11.5, item3: 3}
	first := Calculate(categories, items, scores)
	for range 50 {
		if again := Calculate(categories, items, scores); !sameFloat(again.FinalPercentage, first.FinalPercentage) {
			t.Fatalf("final = %v, then %v", show(first.FinalPercentage), show(again.FinalPercentage))
		}
	}
}

func TestNominal(t *testing.T) {
	t.Parallel()
	categories := []Category{category(catA, 75), category(catB, 25)}
	items := []Item{
		item(item1, &catA, 100, 1), item(item2, &catA, 20, 2), item(item3, &catB, 10, 1),
		item(item4, nil, 100, 1),
	}
	got := Nominal(categories, items)
	want := map[uuid.UUID]float64{item1: 25, item2: 50, item3: 25, item4: 0}
	for id, share := range want {
		if got.Items[id].EffectiveWeight != share {
			t.Errorf("nominal weight of %s = %v, want %v", id, got.Items[id].EffectiveWeight, share)
		}
	}
	if got.Items[item4].Counts {
		t.Error("an item without a category counts in weighted mode")
	}
}

func TestLetter(t *testing.T) {
	t.Parallel()
	tests := []struct {
		percent float64
		want    string
	}{
		{100, "A"}, {85, "A"}, {84.99, "B"}, {70, "B"}, {69.99, "C"}, {55, "C"},
		{54.99, "D"}, {40, "D"}, {39.99, "E"}, {0, "E"},
	}
	for _, tt := range tests {
		if got := Letter(tt.percent); got != tt.want {
			t.Errorf("Letter(%v) = %q, want %q", tt.percent, got, tt.want)
		}
	}
}

func TestEntryScorePrefersOverride(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		entry Entry
		want  *float64
	}{
		{"no grade", Entry{}, nil},
		{"raw only", Entry{RawScore: ptr(70.0)}, ptr(70.0)},
		{"override only", Entry{OverrideScore: ptr(55.0)}, ptr(55.0)},
		{"override wins", Entry{RawScore: ptr(70.0), OverrideScore: ptr(90.0)}, ptr(90.0)},
		{"override of 0 wins", Entry{RawScore: ptr(70.0), OverrideScore: ptr(0.0)}, ptr(0.0)},
	}
	for _, tt := range tests {
		if got := tt.entry.Score(); !sameFloat(got, tt.want) {
			t.Errorf("%s: score = %v, want %v", tt.name, show(got), show(tt.want))
		}
	}

	scores := Scores(map[uuid.UUID]Entry{
		item1: {RawScore: ptr(70.0), OverrideScore: ptr(90.0)},
		item2: {Feedback: "feedback only"},
	})
	if len(scores) != 1 || scores[item1] != 90 {
		t.Errorf("Scores = %v, want only %s: 90", scores, item1)
	}
}
