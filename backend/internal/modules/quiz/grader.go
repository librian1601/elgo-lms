package quiz

import (
	"math"
	"slices"
	"strings"
)

// grade is what the grader decides for one answer.
type grade struct {
	Points float64
	// Correct is nil where right and wrong do not apply: an unanswered essay.
	Correct *bool
	// Manual says that a grader has to decide; Points and Correct are unset.
	Manual bool
}

// gradeAnswer grades one answer worth points. Objective kinds are graded
// completely; an answered essay is left to a grader, and an unanswered one
// scores 0. The answer was checked against the question when it was saved, but
// the question may have changed since, so nothing is assumed about it.
func gradeAnswer(question Question, points float64, answer Answer) grade {
	key := question.Payload
	right := func(ok bool) grade {
		if ok {
			return grade{Points: points, Correct: &ok}
		}
		return grade{Points: 0, Correct: &ok}
	}

	switch question.Kind {
	case KindMCQ:
		return right(answer.OptionID != nil && key.CorrectOptionID != nil && *answer.OptionID == *key.CorrectOptionID)

	case KindMultiSelect:
		fraction, exact := multiSelectFraction(key, answer.OptionIDs)
		if key.Scoring != nil && *key.Scoring == ScoringPartial {
			return grade{Points: round2(points * fraction), Correct: &exact}
		}
		return right(exact)

	case KindWeightedMCQ:
		return gradeWeighted(key.Options, points, answer)

	case KindTrueFalse:
		return right(answer.Value != nil && key.CorrectAnswer != nil && *answer.Value == *key.CorrectAnswer)

	case KindShortAnswer:
		return right(answer.Text != nil && acceptsText(key, *answer.Text))

	case KindEssay:
		if answer.Text == nil || strings.TrimSpace(*answer.Text) == "" {
			return grade{Points: 0}
		}
		return grade{Manual: true}
	}
	no := false
	return grade{Points: 0, Correct: &no}
}

// gradeWeighted scores a weighted_mcq: points × the chosen weight / the highest
// weight, to the cent. Only a highest-weight choice counts as correct; no
// answer, or an option that is gone, scores 0.
func gradeWeighted(options []Option, points float64, answer Answer) grade {
	no := false
	highest := maxWeight(options)
	if answer.OptionID == nil || highest <= 0 {
		return grade{Points: 0, Correct: &no}
	}
	weight, ok := optionWeight(options, *answer.OptionID)
	if !ok {
		return grade{Points: 0, Correct: &no}
	}
	best := weight >= highest
	return grade{Points: round2(points * weight / highest), Correct: &best}
}

// multiSelectFraction returns (right choices − wrong choices) / correct options,
// never below 0, and whether the choice is exactly the correct set. Choosing
// every option therefore earns nothing more than the right ones would.
func multiSelectFraction(key Payload, chosen []string) (fraction float64, exact bool) {
	if len(key.CorrectOptionIDs) == 0 {
		return 0, false
	}
	hits, wrongs := 0, 0
	seen := map[string]bool{}
	for _, id := range chosen {
		if seen[id] {
			continue
		}
		seen[id] = true
		if slices.Contains(key.CorrectOptionIDs, id) {
			hits++
		} else {
			wrongs++
		}
	}
	exact = hits == len(key.CorrectOptionIDs) && wrongs == 0
	return max(0, float64(hits-wrongs)/float64(len(key.CorrectOptionIDs))), exact
}

// acceptsText compares a short answer with the accepted ones, ignoring
// surrounding white space and runs of it, and case unless the key asks for it.
func acceptsText(key Payload, text string) bool {
	text = squash(text)
	if text == "" {
		return false
	}
	caseSensitive := key.CaseSensitive != nil && *key.CaseSensitive
	return slices.ContainsFunc(key.AcceptedAnswers, func(accepted string) bool {
		accepted = squash(accepted)
		if caseSensitive {
			return text == accepted
		}
		return strings.EqualFold(text, accepted)
	})
}

// scaleScore puts the points earned on the scale of maxScore: earned / total ×
// maxScore, rounded to two decimals as the database stores it.
func scaleScore(earned, total, maxScore float64) float64 {
	if total <= 0 {
		return 0
	}
	return min(max(round2(earned/total*maxScore), 0), maxScore)
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// aggregateQuizScore computes a participant's final quiz score on the scale of
// targetMax from their non-preview graded attempts according to method
// (highest, average, first, or last). Returns ok=false when attempts is empty.
func aggregateQuizScore(method string, targetMax float64, attempts []GradedAttempt) (float64, bool) {
	if len(attempts) == 0 || targetMax <= 0 {
		return 0, false
	}
	scaled := func(a GradedAttempt) float64 {
		if a.MaxScore <= 0 {
			return 0
		}
		if a.MaxScore == targetMax {
			return min(max(round2(a.Score), 0), targetMax)
		}
		return scaleScore(a.Score, a.MaxScore, targetMax)
	}

	switch method {
	case GradingMethodFirst:
		chosen := attempts[0]
		for _, a := range attempts[1:] {
			if a.Number < chosen.Number {
				chosen = a
			}
		}
		return scaled(chosen), true

	case GradingMethodLast:
		chosen := attempts[0]
		for _, a := range attempts[1:] {
			if a.Number >= chosen.Number {
				chosen = a
			}
		}
		return scaled(chosen), true

	case GradingMethodAverage:
		sum := 0.0
		for _, a := range attempts {
			sum += scaled(a)
		}
		return min(max(round2(sum/float64(len(attempts))), 0), targetMax), true

	default: // GradingMethodHighest
		best := scaled(attempts[0])
		for _, a := range attempts[1:] {
			if v := scaled(a); v > best {
				best = v
			}
		}
		return best, true
	}
}
