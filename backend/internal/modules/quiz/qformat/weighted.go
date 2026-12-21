package qformat

import (
	"math"
	"strconv"
)

// How single-choice questions of an import are mapped, whatever the format.
const (
	// MCQMappingStandard keeps them as mcq with their correct option.
	MCQMappingStandard = "standard"
	// MCQMappingWeightedDesc weights the first option N down to the last at 1.
	MCQMappingWeightedDesc = "weighted_desc"
	// MCQMappingWeightedAsc weights the first option 1 up to the last at N.
	MCQMappingWeightedAsc = "weighted_asc"
)

// ValidMCQMapping reports whether mapping is one of the mcq mappings. The empty
// string means standard.
func ValidMCQMapping(mapping string) bool {
	switch mapping {
	case "", MCQMappingStandard, MCQMappingWeightedDesc, MCQMappingWeightedAsc:
		return true
	default:
		return false
	}
}

// ApplyMCQMapping turns every parsed mcq into a weighted_mcq weighted by option
// position, as mapping says. Its correct option is dropped, and default points
// of 1 become the highest weight. Other kinds, questions the file already
// weights and items in error are left as they are. result is not modified.
func ApplyMCQMapping(result ParseResult, mapping string) ParseResult {
	if mapping != MCQMappingWeightedDesc && mapping != MCQMappingWeightedAsc {
		return result
	}
	items := make([]ParsedItem, len(result.Items))
	for i, item := range result.Items {
		items[i] = item
		if item.Question == nil || item.Question.Kind != KindMCQ {
			continue
		}
		mapped := weightByPosition(*item.Question, mapping == MCQMappingWeightedDesc)
		items[i].Kind = mapped.Kind
		items[i].Question = &mapped
	}
	result.Items = items
	return result
}

// weightByPosition returns q as a weighted_mcq whose weights follow the option
// order: N…1 when descending, 1…N otherwise.
func weightByPosition(q Question, descending bool) Question {
	n := len(q.Options)
	options := make([]Option, n)
	for i, option := range q.Options {
		weight := float64(i + 1)
		if descending {
			weight = float64(n - i)
		}
		options[i] = Option{ID: option.ID, Text: option.Text, Weight: floatPtr(weight)}
	}
	q.Kind = KindWeightedMCQ
	q.Options = options
	q.CorrectOptionID = nil
	q.CorrectOptionIDs = nil
	q.Scoring = nil
	if q.DefaultPoints == 1 && n > 0 {
		q.DefaultPoints = float64(n)
	}
	return q
}

// weightFromPercent turns a percentage credit (GIFT %n%, Moodle fraction) into
// a weight on the scale of the question's points: 100% of 1 point weighs 1.
// Negative credit weighs 0.
func weightFromPercent(percent, points float64) float64 {
	if percent <= 0 || math.IsNaN(percent) || math.IsInf(percent, 0) {
		return 0
	}
	return roundWeight(percent / 100 * points)
}

// percentOfMax renders weight as a percentage of the highest weight, as GIFT
// writes credit, with at most five decimals.
func percentOfMax(weight, highest float64) string {
	if highest <= 0 || weight <= 0 {
		return "0"
	}
	return strconv.FormatFloat(math.Round(weight/highest*100*100000)/100000, 'f', -1, 64)
}

func roundWeight(v float64) float64 {
	return math.Round(v*10000) / 10000
}

func formatWeight(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func maxOptionWeight(options []Option) float64 {
	highest := 0.0
	for _, option := range options {
		if option.Weight != nil && *option.Weight > highest {
			highest = *option.Weight
		}
	}
	return highest
}

func optionWeightOf(option Option) float64 {
	if option.Weight == nil {
		return 0
	}
	return *option.Weight
}

func floatPtr(v float64) *float64 { return &v }
