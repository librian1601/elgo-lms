package quiz

import (
	"cmp"
	"slices"

	"github.com/google/uuid"
)

// sectionRanks orders the slots of a quiz by sub-test: the place of each one in
// sections. Slots outside of them come last, see rankOf.
func sectionRanks(sections []Section) map[uuid.UUID]int {
	ranks := make(map[uuid.UUID]int, len(sections))
	for i, section := range sections {
		ranks[section.ID] = i
	}
	return ranks
}

func rankOf(ranks map[uuid.UUID]int, sectionID *uuid.UUID) int {
	if sectionID != nil {
		if rank, ok := ranks[*sectionID]; ok {
			return rank
		}
	}
	return len(ranks)
}

// groupBySection puts the slots of a quiz in the order of its sub-tests, those
// outside of any last, and otherwise keeps their order. Positions and pages are
// numbered anew: a page starts wherever the slots next to each other were on
// different ones. Without sub-tests the list is returned as it is.
func groupBySection(listed []QuizQuestion, sections []Section) []QuizQuestion {
	if len(sections) == 0 {
		return listed
	}
	ranks := sectionRanks(sections)
	grouped := slices.Clone(listed)
	slices.SortStableFunc(grouped, func(a, b QuizQuestion) int {
		return cmp.Compare(rankOf(ranks, a.SectionID), rankOf(ranks, b.SectionID))
	})
	page, before := int32(0), int32(0)
	for i := range grouped {
		if grouped[i].PageNumber != before || page == 0 {
			before = grouped[i].PageNumber
			page++
		}
		grouped[i].PageNumber = page
		grouped[i].Position = int32(i) // #nosec G115 -- at most maxQuizQuestions
	}
	return grouped
}

// shuffleSlots shuffles slots among themselves, whatever their sub-tests and
// pages. The pages keep their order and sizes: a question takes the page of the
// place it lands on, and its sub-test goes with it.
func shuffleSlots(slots []Slot, shuffle shuffleFunc) error {
	return shuffle(len(slots), func(i, j int) {
		slots[i], slots[j] = slots[j], slots[i]
		slots[i].PageNumber, slots[j].PageNumber = slots[j].PageNumber, slots[i].PageNumber
	})
}

// shuffleWithinSections shuffles the slots of each sub-test that asks for it
// among themselves, or of all of them when the quiz shuffles its questions.
// slots must be grouped by sub-test.
func shuffleWithinSections(slots []Slot, sections []Section, all bool, shuffle shuffleFunc) error {
	ranks := sectionRanks(sections)
	for start := 0; start < len(slots); {
		rank, end := rankOf(ranks, slots[start].SectionID), start+1
		for end < len(slots) && rankOf(ranks, slots[end].SectionID) == rank {
			end++
		}
		group := slots[start:end]
		start = end
		if len(group) < 2 || (!all && (rank == len(sections) || !sections[rank].ShuffleQuestions)) {
			continue
		}
		if err := shuffleSlots(group, shuffle); err != nil {
			return err
		}
	}
	return nil
}

// sectionDetails adds up the slots of each sub-test.
func sectionDetails(sections []Section, listed []QuizQuestion) []SectionDetail {
	details := make([]SectionDetail, len(sections))
	for i, section := range sections {
		details[i].Section = section
		for _, entry := range listed {
			if entry.SectionID != nil && *entry.SectionID == section.ID {
				details[i].QuestionCount++
				details[i].TotalPoints += entry.Points
			}
		}
		details[i].TotalPoints = round2(details[i].TotalPoints)
	}
	return details
}

// quizMaxScore is the maximum score of a quiz with sub-tests: what they can
// score, plus the points of the slots outside of them.
func quizMaxScore(sections []Section, listed []QuizQuestion) float64 {
	total := 0.0
	for _, detail := range sectionDetails(sections, listed) {
		total += detail.EffectiveMaxScore()
	}
	ranks := sectionRanks(sections)
	for _, entry := range listed {
		if rankOf(ranks, entry.SectionID) == len(sections) {
			total += entry.Points
		}
	}
	return round2(total)
}

// snapshotSections fixes the sub-tests of a new attempt. One without questions
// is left out: nobody could score in it, or pass it.
func snapshotSections(sections []Section, slots []Slot) []AttemptSection {
	snapshot := make([]AttemptSection, 0, len(sections))
	for _, section := range sections {
		if slices.ContainsFunc(slots, func(slot Slot) bool {
			return slot.SectionID != nil && *slot.SectionID == section.ID
		}) {
			snapshot = append(snapshot, AttemptSection{
				ID: section.ID, Title: section.Title, Position: section.Position,
				MaxScore: section.MaxScore, PassingScore: section.PassingScore,
			})
		}
	}
	return snapshot
}

// scoreSections scores each sub-test of an attempt from the points awarded per
// question, in order, and then the questions outside of any, if there are.
func scoreSections(sections []AttemptSection, slots []Slot, awarded map[uuid.UUID]float64) []SectionScore {
	if len(sections) == 0 {
		return nil
	}
	places := make(map[uuid.UUID]int, len(sections))
	scores := make([]SectionScore, len(sections)+1)
	for i, section := range sections {
		id := section.ID
		places[id] = i
		scores[i] = SectionScore{SectionID: &id, Title: section.Title, PassingScore: section.PassingScore}
	}
	for _, slot := range slots {
		place := rankOf(places, slot.SectionID)
		scores[place].RawPoints += awarded[slot.QuestionID]
		scores[place].RawMaxPoints += slot.Points
	}
	for i := range scores {
		score := &scores[i]
		score.RawPoints, score.RawMaxPoints = round2(score.RawPoints), round2(score.RawMaxPoints)
		score.Score, score.MaxScore = score.RawPoints, score.RawMaxPoints
		if i < len(sections) && sections[i].MaxScore != nil && score.RawMaxPoints > 0 {
			score.MaxScore = *sections[i].MaxScore
			score.Score = scaleScore(score.RawPoints, score.RawMaxPoints, score.MaxScore)
		}
		if score.PassingScore != nil {
			passed := score.Score >= *score.PassingScore
			score.Passed = &passed
		}
	}
	if scores[len(sections)].RawMaxPoints == 0 {
		scores = scores[:len(sections)]
	}
	return scores
}

// attemptMaxScore is the maximum score of a new attempt: what its sub-tests can
// score, or quizMax without any.
func attemptMaxScore(sections []AttemptSection, slots []Slot, quizMax float64) float64 {
	if len(sections) == 0 {
		return quizMax
	}
	total := 0.0
	for _, score := range scoreSections(sections, slots, nil) {
		total += score.MaxScore
	}
	return round2(total)
}

// scoreAttempt turns the points awarded per question into the score of an
// attempt: the sum of its sub-tests, or without any the share of all points
// earned on the scale of its maximum score.
func scoreAttempt(attempt Attempt, awarded map[uuid.UUID]float64) (float64, []SectionScore) {
	sections := scoreSections(attempt.Sections, attempt.Slots, awarded)
	total := 0.0
	if len(sections) == 0 {
		for _, slot := range attempt.Slots {
			total += awarded[slot.QuestionID]
		}
		return scaleScore(total, totalPoints(attempt.Slots), attempt.MaxScore), nil
	}
	for _, section := range sections {
		total += section.Score
	}
	return min(round2(total), attempt.MaxScore), sections
}

// passedAll reports whether every sub-test with a passing score was passed; nil
// without any.
func passedAll(scores []SectionScore) *bool {
	var passed *bool
	for _, score := range scores {
		if score.Passed == nil {
			continue
		}
		so := *score.Passed && (passed == nil || *passed)
		passed = &so
	}
	return passed
}
