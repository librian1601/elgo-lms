package gradebook

import "github.com/google/uuid"

// Report is the final grade of one student and the items it is made of.
type Report struct {
	// FinalPercentage is nil while nothing counted is graded.
	FinalPercentage *float64
	// Items are those that can count towards the final grade, graded or not, by
	// category in the teacher's order and items without a category last.
	Items []ReportItem
}

// ReportItem is one item of a Report.
type ReportItem struct {
	Item   Item
	Result ItemResult
	// Category is empty for an item without a category.
	Category string
	// Score is the effective score, nil while the item has no grade.
	Score *float64
}

// newReport calculates the grades of one student. Hidden items, and items that
// the rules of Calculate leave out of the final grade, are not part of it.
func newReport(categories []Category, items []Item, scores map[uuid.UUID]float64) Report {
	result := Calculate(categories, items, scores)
	lines := make(map[uuid.UUID][]ReportItem, len(categories)+1)
	names := make(map[uuid.UUID]string, len(categories))
	for _, category := range categories {
		names[category.ID] = category.Name
	}
	for _, item := range items {
		outcome := result.Items[item.ID]
		if !outcome.Counts {
			continue
		}
		line := ReportItem{Item: item, Result: outcome}
		if outcome.Counted {
			score := scores[item.ID]
			line.Score = &score
		}
		key := uuid.Nil // without a category
		if item.CategoryID != nil {
			if name, known := names[*item.CategoryID]; known {
				key, line.Category = *item.CategoryID, name
			}
		}
		lines[key] = append(lines[key], line)
	}

	report := Report{FinalPercentage: result.FinalPercentage}
	for _, category := range categories {
		report.Items = append(report.Items, lines[category.ID]...)
	}
	report.Items = append(report.Items, lines[uuid.Nil]...)
	return report
}
