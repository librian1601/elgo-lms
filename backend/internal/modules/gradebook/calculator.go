package gradebook

import (
	"math"

	"github.com/google/uuid"
)

// The calculation of final grades. It is pure: the same categories, items and
// scores always give the same Result.
//
//   - The score of an item is its effective score, the override if set,
//     otherwise the raw score (Entry.Score). Its percentage is score / max_score
//     * 100, kept between 0 and 100.
//   - Only graded items count: an item without a grade is left out, not taken
//     as 0. Hidden items and items with weight 0 never count.
//   - Weighted mode, when at least one category weighs more than 0: the
//     percentage of a category is the weighted mean of its counted items (by
//     item weight), and the final grade is the weighted mean of the categories
//     that have a counted item (by category weight). Category weights are thus
//     relative: they need not add up to 100, and a category without grades does
//     not drag the final grade down. Items without a category, or in a category
//     of weight 0, do not count in this mode.
//   - Otherwise the final grade is the weighted mean of all counted items, by
//     item weight.
//   - Without any counted item there is no final grade (nil), never NaN.
//
// Percentages, weights and contributions are rounded to two decimals at the
// end; the final grade is computed before rounding its parts.

// Letter thresholds: the lowest final percentage of each letter.
const (
	letterA = 85
	letterB = 70
	letterC = 55
	letterD = 40
)

// ItemResult is the outcome of one item.
type ItemResult struct {
	// Percent is nil while the item has no grade.
	Percent *float64
	// Counts reports whether the item can count towards the final grade.
	Counts bool
	// Counted reports whether it does: it counts and is graded.
	Counted bool
	// EffectiveWeight is its share of the final grade in percent, among the
	// counted items.
	EffectiveWeight float64
	// Contribution is its part of the final grade in percentage points.
	Contribution float64
}

// CategoryResult is the outcome of one category.
type CategoryResult struct {
	// Percent is nil while no counted item of the category is graded.
	Percent         *float64
	EffectiveWeight float64
	Contribution    float64
}

// Result is the outcome of a calculation.
type Result struct {
	// Weighted reports whether weighted categories decide the final grade.
	Weighted bool
	// FinalPercentage is nil while nothing counted is graded.
	FinalPercentage *float64
	// Letter is empty while there is no final grade.
	Letter     string
	Items      map[uuid.UUID]ItemResult
	Categories map[uuid.UUID]CategoryResult
}

// bucket gathers the counted items that share a weight in the final grade: one
// category in weighted mode, the whole course otherwise.
type bucket struct {
	weight float64
	// itemWeight and weighted are the sums of the item weights and of the item
	// weights times their percentages.
	itemWeight float64
	weighted   float64
}

func (b *bucket) percent() float64 { return b.weighted / b.itemWeight }

// Calculate computes the grades of one student. scores holds the effective
// scores of the graded items; items without one are ungraded.
func Calculate(categories []Category, items []Item, scores map[uuid.UUID]float64) Result {
	categoryWeights := make(map[uuid.UUID]float64, len(categories))
	weighted := false
	for _, category := range categories {
		categoryWeights[category.ID] = category.Weight
		if category.Weight > 0 {
			weighted = true
		}
	}

	result := Result{
		Weighted:   weighted,
		Items:      make(map[uuid.UUID]ItemResult, len(items)),
		Categories: make(map[uuid.UUID]CategoryResult, len(categories)),
	}

	// The whole course is the bucket of the unweighted mode.
	courseBucket := uuid.Nil
	buckets := make(map[uuid.UUID]*bucket)
	// order keeps the sums below in item order, so that rounding never depends
	// on map iteration.
	var order []uuid.UUID
	percents := make(map[uuid.UUID]float64, len(items))
	for _, item := range items {
		var outcome ItemResult
		score, graded := scores[item.ID]
		graded = graded && item.MaxScore > 0 && !math.IsNaN(score)
		if graded {
			percents[item.ID] = clampPercent(score / item.MaxScore * 100)
			outcome.Percent = rounded(percents[item.ID])
		}

		key, eligible := courseBucket, !item.IsHidden && item.Weight > 0 && item.MaxScore > 0
		if weighted {
			switch {
			case item.CategoryID == nil || categoryWeights[*item.CategoryID] <= 0:
				eligible = false
			default:
				key = *item.CategoryID
			}
		}
		outcome.Counts = eligible
		outcome.Counted = eligible && graded
		if outcome.Counted {
			b, ok := buckets[key]
			if !ok {
				b = &bucket{weight: 1}
				if weighted {
					b.weight = categoryWeights[key]
				}
				buckets[key] = b
				order = append(order, key)
			}
			b.itemWeight += item.Weight
			b.weighted += item.Weight * percents[item.ID]
		}
		result.Items[item.ID] = outcome
	}

	var totalWeight float64
	for _, key := range order {
		totalWeight += buckets[key].weight
	}
	if totalWeight <= 0 {
		return result
	}

	var final float64
	for _, key := range order {
		b := buckets[key]
		final += b.weight / totalWeight * b.percent()
	}
	result.FinalPercentage = rounded(final)
	result.Letter = Letter(*result.FinalPercentage)

	// The share of each counted item, and from them the categories.
	type sums struct{ itemWeight, weighted, effective, contribution float64 }
	byCategory := make(map[uuid.UUID]*sums)
	for _, item := range items {
		outcome := result.Items[item.ID]
		if !outcome.Counted {
			continue
		}
		key := courseBucket
		if weighted {
			key = *item.CategoryID
		}
		b := buckets[key]
		share := b.weight / totalWeight * item.Weight / b.itemWeight
		outcome.EffectiveWeight = round2(share * 100)
		outcome.Contribution = round2(share * percents[item.ID])
		result.Items[item.ID] = outcome

		if item.CategoryID == nil {
			continue
		}
		s, ok := byCategory[*item.CategoryID]
		if !ok {
			s = &sums{}
			byCategory[*item.CategoryID] = s
		}
		s.itemWeight += item.Weight
		s.weighted += item.Weight * percents[item.ID]
		s.effective += share * 100
		s.contribution += share * percents[item.ID]
	}
	for id, s := range byCategory {
		result.Categories[id] = CategoryResult{
			Percent:         rounded(s.weighted / s.itemWeight),
			EffectiveWeight: round2(s.effective),
			Contribution:    round2(s.contribution),
		}
	}
	return result
}

// Nominal is the result were every item graded in full: the items that count
// and their share of the final grade.
func Nominal(categories []Category, items []Item) Result {
	full := make(map[uuid.UUID]float64, len(items))
	for _, item := range items {
		full[item.ID] = item.MaxScore
	}
	return Calculate(categories, items, full)
}

// Letter is the letter of a final percentage.
func Letter(percent float64) string {
	switch {
	case percent >= letterA:
		return "A"
	case percent >= letterB:
		return "B"
	case percent >= letterC:
		return "C"
	case percent >= letterD:
		return "D"
	default:
		return "E"
	}
}

// Scores gathers the effective scores of entries, by item.
func Scores(entries map[uuid.UUID]Entry) map[uuid.UUID]float64 {
	scores := make(map[uuid.UUID]float64, len(entries))
	for itemID, entry := range entries {
		if score := entry.Score(); score != nil {
			scores[itemID] = *score
		}
	}
	return scores
}

// Percent is the percentage of a score on an item, nil without a score.
func Percent(item Item, score *float64) *float64 {
	if score == nil || item.MaxScore <= 0 {
		return nil
	}
	return rounded(clampPercent(*score / item.MaxScore * 100))
}

func clampPercent(p float64) float64 {
	return math.Min(math.Max(p, 0), 100)
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func rounded(v float64) *float64 {
	r := round2(v)
	return &r
}
