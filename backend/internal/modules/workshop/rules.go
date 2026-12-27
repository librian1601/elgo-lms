package workshop

import (
	"cmp"
	"crypto/rand"
	"math"
	"math/big"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

// round2 rounds v to two decimal places matching PostgreSQL NUMERIC(6,2).
func round2(v float64) float64 {
	r := math.Round(v*100) / 100
	if r == 0 {
		return 0
	}
	return r
}

func finite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func hundredths(v float64) bool {
	scaled := v * 100
	return math.Abs(scaled-math.Round(scaled)) < 1e-6
}

func normalizeTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	utc := t.UTC().Truncate(time.Microsecond)
	return &utc
}

func checkPhase(phase string) error {
	switch phase {
	case PhaseSetup, PhaseSubmission, PhaseAssessment, PhaseGrading, PhaseClosed:
		return nil
	default:
		return apperr.Invalid("phase", "must be setup, submission, assessment, grading, or closed")
	}
}

func validatePhaseTransition(targetPhase string, criteriaCount int) error {
	if err := checkPhase(targetPhase); err != nil {
		return err
	}
	if targetPhase == PhaseAssessment && criteriaCount < 1 {
		return apperr.Conflict(CodeCriteriaRequired,
			"at least one rubric criterion is required before entering the peer assessment phase")
	}
	return nil
}

func checkTitle(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	switch {
	case trimmed == "":
		return "", apperr.Invalid("title", "is required")
	case !utf8.ValidString(trimmed):
		return "", apperr.Invalid("title", "must be valid UTF-8")
	case strings.ContainsFunc(trimmed, unicode.IsControl):
		return "", apperr.Invalid("title", "must not contain control characters")
	case utf8.RuneCountInString(trimmed) > MaxTitleLen:
		return "", apperr.Invalid("title", "must be at most 200 characters")
	}
	return trimmed, nil
}

func checkProse(field, value string, maxLen int) (string, error) {
	if !utf8.ValidString(value) {
		return "", apperr.Invalid(field, "must be valid UTF-8")
	}
	if utf8.RuneCountInString(value) > maxLen {
		return "", apperr.Invalid(field, "exceeds maximum length")
	}
	return strings.TrimSpace(value), nil
}

func sanitizeWorkshopHTML(field, raw string, maxLen int) (string, error) {
	if !utf8.ValidString(raw) {
		return "", apperr.Invalid(field, "must be valid UTF-8")
	}
	if utf8.RuneCountInString(raw) > maxLen {
		return "", apperr.Invalid(field, "exceeds maximum length")
	}
	return sanitize.HTML(raw), nil
}

func checkPositiveScore(field string, v float64) error {
	if !finite(v) || v <= 0 || v > MaxScoreLimit || !hundredths(v) {
		return apperr.Invalid(field, "must be above 0 and at most 9999.99, with up to two decimals")
	}
	return nil
}

func checkRangeScore(field string, v, maxScore float64) error {
	if !finite(v) || v < 0 || v > maxScore || !hundredths(v) {
		return apperr.Invalid(field, "must be between 0 and the maximum score, with up to two decimals")
	}
	return nil
}

func checkWeight(v float64) error {
	if !finite(v) || v <= 0 || v > MaxWeightLimit || !hundredths(v) {
		return apperr.Invalid("weight", "must be above 0 and at most 999.99, with up to two decimals")
	}
	return nil
}

func validateSettings(s Settings) error {
	if err := checkPhase(s.Phase); err != nil {
		return err
	}
	if err := checkPositiveScore("submission_max_score", s.SubmissionMaxScore); err != nil {
		return err
	}
	if err := checkPositiveScore("assessment_max_score", s.AssessmentMaxScore); err != nil {
		return err
	}
	if s.PeersPerSubmission < MinPeersPerSubmission || s.PeersPerSubmission > MaxPeersPerSubmission {
		return apperr.Invalid("peers_per_submission", "must be between 1 and 20")
	}
	if s.SubmissionStartAt != nil && s.SubmissionEndAt != nil && !s.SubmissionEndAt.After(*s.SubmissionStartAt) {
		return apperr.Invalid("submission_end_at", "must be after submission_start_at")
	}
	if s.AssessmentStartAt != nil && s.AssessmentEndAt != nil && !s.AssessmentEndAt.After(*s.AssessmentStartAt) {
		return apperr.Invalid("assessment_end_at", "must be after assessment_start_at")
	}
	return nil
}

func validateCriterionInput(input CriterionInput) (Criterion, error) {
	title, err := checkTitle(input.Title)
	if err != nil {
		return Criterion{}, err
	}
	desc, err := checkProse("description", input.Description, MaxDescriptionLen)
	if err != nil {
		return Criterion{}, err
	}
	if err = checkPositiveScore("max_points", input.MaxPoints); err != nil {
		return Criterion{}, err
	}
	weight := 1.0
	if input.Weight != nil {
		weight = *input.Weight
	}
	if err = checkWeight(weight); err != nil {
		return Criterion{}, err
	}
	return Criterion{
		Title:       title,
		Description: desc,
		MaxPoints:   round2(input.MaxPoints),
		Weight:      round2(weight),
	}, nil
}

func checkSubmissionOpen(s Settings, now time.Time) error {
	if s.Phase != PhaseSubmission {
		return apperr.Conflict(CodePhaseClosed, "submissions are only accepted during the submission phase")
	}
	if s.SubmissionStartAt != nil && now.Before(*s.SubmissionStartAt) {
		return apperr.Conflict(CodeSubmissionNotOpen, "the submission window has not opened yet")
	}
	if s.SubmissionEndAt != nil && now.After(*s.SubmissionEndAt) && !s.AllowLateSubmissions {
		return apperr.Conflict(CodeSubmissionClosed, "the submission deadline has passed")
	}
	return nil
}

func checkAssessmentOpen(s Settings, now time.Time) error {
	if s.Phase != PhaseAssessment {
		return apperr.Conflict(CodePhaseClosed, "peer assessments are only accepted during the assessment phase")
	}
	if s.AssessmentStartAt != nil && now.Before(*s.AssessmentStartAt) {
		return apperr.Conflict(CodeAssessmentNotOpen, "the peer assessment window has not opened yet")
	}
	if s.AssessmentEndAt != nil && now.After(*s.AssessmentEndAt) {
		return apperr.Conflict(CodeAssessmentClosed, "the peer assessment deadline has passed")
	}
	return nil
}

// validateAndScoreAssessment validates that every criterion has a score within
// 0..max_points and computes the weighted score scaled to submissionMaxScore.
func validateAndScoreAssessment(
	criteria []Criterion,
	scores []ScoreInput,
	submissionMaxScore float64,
) ([]AssessmentScore, float64, error) {
	if len(criteria) == 0 {
		return nil, 0, apperr.Conflict(CodeCriteriaRequired, "workshop has no rubric criteria")
	}
	byID := make(map[uuid.UUID]Criterion, len(criteria))
	for _, c := range criteria {
		byID[c.ID] = c
	}
	seen := make(map[uuid.UUID]bool, len(scores))
	normalized := make([]AssessmentScore, 0, len(criteria))

	for _, item := range scores {
		criterion, ok := byID[item.CriterionID]
		if !ok {
			return nil, 0, apperr.Invalid("scores", "contains an unknown rubric criterion")
		}
		if seen[item.CriterionID] {
			return nil, 0, apperr.Invalid("scores", "contains duplicate criterion scores")
		}
		seen[item.CriterionID] = true
		if err := checkRangeScore("points", item.Points, criterion.MaxPoints); err != nil {
			return nil, 0, err
		}
		comment, err := checkProse("comment", item.Comment, MaxCommentLen)
		if err != nil {
			return nil, 0, err
		}
		normalized = append(normalized, AssessmentScore{
			CriterionID: item.CriterionID,
			Points:      round2(item.Points),
			Comment:     comment,
		})
	}
	if len(seen) != len(criteria) {
		return nil, 0, apperr.Invalid("scores", "must provide a score for every rubric criterion")
	}

	totalScore := computeWeightedRubricScore(criteria, normalized, submissionMaxScore)
	return normalized, totalScore, nil
}

// computeWeightedRubricScore calculates the weighted percentage across criteria
// and scales it onto [0, submissionMaxScore].
func computeWeightedRubricScore(criteria []Criterion, scores []AssessmentScore, submissionMaxScore float64) float64 {
	byID := make(map[uuid.UUID]AssessmentScore, len(scores))
	for _, s := range scores {
		byID[s.CriterionID] = s
	}
	var weightedRatioSum float64
	var weightSum float64
	for _, c := range criteria {
		if c.MaxPoints <= 0 || c.Weight <= 0 {
			continue
		}
		s, ok := byID[c.ID]
		if !ok {
			continue
		}
		ratio := math.Min(math.Max(s.Points/c.MaxPoints, 0), 1)
		weightedRatioSum += ratio * c.Weight
		weightSum += c.Weight
	}
	if weightSum == 0 {
		return 0
	}
	return round2((weightedRatioSum / weightSum) * submissionMaxScore)
}

// allocationPair is one planned (submission_id, reviewer_id) assignment.
type allocationPair struct {
	SubmissionID uuid.UUID
	ReviewerID   uuid.UUID
}

// cryptoIntn returns a uniform random int in [0, n) using crypto/rand.
func cryptoIntn(n int) int {
	if n <= 1 {
		return 0
	}
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(v.Int64())
}

// planAutoAllocations plans balanced, duplicate-free, self-review-free peer
// allocations targeting peersPerSubmission reviewers per submission.
func planAutoAllocations(
	submissions []Submission,
	existing []Assessment,
	peersPerSubmission int,
	randIntn func(int) int,
) ([]allocationPair, error) {
	if len(submissions) < 2 {
		return nil, apperr.Conflict(CodeInsufficientSubmissions,
			"at least two submissions are required for automatic peer allocation")
	}
	if randIntn == nil {
		randIntn = cryptoIntn
	}

	target := min(peersPerSubmission, len(submissions)-1)
	if target < 1 {
		target = 1
	}

	// Build reviewer pool from submitters and load counts from all existing allocations.
	reviewerPool := make([]uuid.UUID, 0, len(submissions))
	seenPool := make(map[uuid.UUID]bool, len(submissions))
	for _, sub := range submissions {
		if !seenPool[sub.AuthorID] {
			seenPool[sub.AuthorID] = true
			reviewerPool = append(reviewerPool, sub.AuthorID)
		}
	}

	assignedLoad := make(map[uuid.UUID]int, len(reviewerPool))
	bySubmission := make(map[uuid.UUID]map[uuid.UUID]bool, len(submissions))
	for _, sub := range submissions {
		bySubmission[sub.ID] = make(map[uuid.UUID]bool)
	}
	for _, a := range existing {
		assignedLoad[a.ReviewerID]++
		if set, ok := bySubmission[a.SubmissionID]; ok {
			set[a.ReviewerID] = true
		}
	}

	// Shuffle submissions first so tie-breaking is fair, then prioritize those
	// needing the most reviewers.
	order := slices.Clone(submissions)
	for i := len(order) - 1; i > 0; i-- {
		j := randIntn(i + 1)
		order[i], order[j] = order[j], order[i]
	}
	slices.SortStableFunc(order, func(a, b Submission) int {
		needA := max(0, target-len(bySubmission[a.ID]))
		needB := max(0, target-len(bySubmission[b.ID]))
		return cmp.Compare(needB, needA)
	})

	var planned []allocationPair
	for _, sub := range order {
		existingForSub := bySubmission[sub.ID]
		for len(existingForSub) < target {
			minLoad := math.MaxInt
			var candidates []uuid.UUID
			for _, candidate := range reviewerPool {
				if candidate == sub.AuthorID || existingForSub[candidate] {
					continue
				}
				load := assignedLoad[candidate]
				if load < minLoad {
					minLoad = load
					candidates = candidates[:0]
					candidates = append(candidates, candidate)
				} else if load == minLoad {
					candidates = append(candidates, candidate)
				}
			}
			if len(candidates) == 0 {
				break
			}
			chosen := candidates[randIntn(len(candidates))]
			existingForSub[chosen] = true
			assignedLoad[chosen]++
			planned = append(planned, allocationPair{
				SubmissionID: sub.ID,
				ReviewerID:   chosen,
			})
		}
	}
	return planned, nil
}

// calculatedGrades holds the derived grades for all submissions and reviewers.
type calculatedGrades struct {
	SubmissionComputed   map[uuid.UUID]*float64
	AssessmentGrading    map[uuid.UUID]*float64
	ReviewerComputed     map[uuid.UUID]*float64
	ReviewerOverride     map[uuid.UUID]*float64
	ReviewerEffective    map[uuid.UUID]*float64
	ReviewerAllocTotal   map[uuid.UUID]int
	ReviewerAllocDone    map[uuid.UUID]int
	SubmissionReviewDone map[uuid.UUID]int
}

// computeWorkshopGrades calculates:
//  1. Per-submission computed grade: mean of submitted peer assessment total
//     scores on 0..submission_max_score (nil if zero submitted reviews).
//  2. Per-assessment grading grade: full assessment_max_score when sole reviewer,
//     or consistency-scaled score max(0, 1 - 2*|score - mean|/submission_max) * assessment_max
//     when multiple reviewers evaluated the same submission.
//  3. Per-reviewer overall assessment grade: average across all allocated
//     assessments (unsubmitted allocations count as 0, so the score is
//     proportional to completed allocations). Teacher override_grading_grade
//     takes precedence when set.
func computeWorkshopGrades(
	settings Settings,
	criteria []Criterion,
	submissions []Submission,
	assessments []Assessment,
	allScores []AssessmentScore,
) calculatedGrades {
	scoresByAssessment := make(map[uuid.UUID][]AssessmentScore)
	for _, sc := range allScores {
		scoresByAssessment[sc.AssessmentID] = append(scoresByAssessment[sc.AssessmentID], sc)
	}

	out := calculatedGrades{
		SubmissionComputed:   make(map[uuid.UUID]*float64, len(submissions)),
		AssessmentGrading:    make(map[uuid.UUID]*float64, len(assessments)),
		ReviewerComputed:     make(map[uuid.UUID]*float64),
		ReviewerOverride:     make(map[uuid.UUID]*float64),
		ReviewerEffective:    make(map[uuid.UUID]*float64),
		ReviewerAllocTotal:   make(map[uuid.UUID]int),
		ReviewerAllocDone:    make(map[uuid.UUID]int),
		SubmissionReviewDone: make(map[uuid.UUID]int, len(submissions)),
	}

	type scoredPeer struct {
		assessment Assessment
		score      float64
	}
	submittedBySub := make(map[uuid.UUID][]scoredPeer, len(submissions))
	allocsByReviewer := make(map[uuid.UUID][]Assessment)

	for _, a := range assessments {
		allocsByReviewer[a.ReviewerID] = append(allocsByReviewer[a.ReviewerID], a)
		out.ReviewerAllocTotal[a.ReviewerID]++
		if a.Status != StatusAssessmentSubmitted {
			continue
		}
		out.ReviewerAllocDone[a.ReviewerID]++
		out.SubmissionReviewDone[a.SubmissionID]++

		score := 0.0
		if scs := scoresByAssessment[a.ID]; len(scs) > 0 && len(criteria) > 0 {
			score = computeWeightedRubricScore(criteria, scs, settings.SubmissionMaxScore)
		} else if a.TotalScore != nil {
			score = *a.TotalScore
		}
		score = math.Min(math.Max(score, 0), settings.SubmissionMaxScore)
		submittedBySub[a.SubmissionID] = append(submittedBySub[a.SubmissionID], scoredPeer{
			assessment: a,
			score:      score,
		})
	}

	for _, sub := range submissions {
		peers := submittedBySub[sub.ID]
		if len(peers) == 0 {
			out.SubmissionComputed[sub.ID] = nil
			continue
		}
		var sum float64
		for _, p := range peers {
			sum += p.score
		}
		mean := sum / float64(len(peers))
		comp := round2(math.Min(math.Max(mean, 0), settings.SubmissionMaxScore))
		out.SubmissionComputed[sub.ID] = &comp

		for _, p := range peers {
			var g float64
			if len(peers) == 1 {
				g = round2(settings.AssessmentMaxScore)
			} else {
				deviation := math.Abs(p.score-mean) / settings.SubmissionMaxScore
				factor := math.Max(0, 1-2*deviation)
				g = round2(factor * settings.AssessmentMaxScore)
			}
			val := g
			out.AssessmentGrading[p.assessment.ID] = &val
		}
	}

	for reviewerID, allocs := range allocsByReviewer {
		if len(allocs) == 0 {
			continue
		}
		var compSum float64
		var overrideSum float64
		overrideCount := 0
		for _, a := range allocs {
			if a.Status == StatusAssessmentSubmitted {
				if g := out.AssessmentGrading[a.ID]; g != nil {
					compSum += *g
				} else if a.GradingGrade != nil {
					compSum += *a.GradingGrade
				}
			}
			if a.OverrideGradingGrade != nil {
				overrideSum += *a.OverrideGradingGrade
				overrideCount++
			}
		}
		comp := round2(math.Min(math.Max(compSum/float64(len(allocs)), 0), settings.AssessmentMaxScore))
		out.ReviewerComputed[reviewerID] = &comp
		if overrideCount > 0 {
			ov := round2(math.Min(math.Max(overrideSum/float64(overrideCount), 0), settings.AssessmentMaxScore))
			out.ReviewerOverride[reviewerID] = &ov
			out.ReviewerEffective[reviewerID] = &ov
		} else {
			out.ReviewerEffective[reviewerID] = &comp
		}
	}

	return out
}

// summarizeReviewerGrade computes a reviewer's currently persisted effective
// assessment grade from their stored assessments (without re-running peer
// comparison math).
func summarizeReviewerGrade(allocs []Assessment, maxScore float64) (computed, override, effective *float64) {
	if len(allocs) == 0 {
		return nil, nil, nil
	}
	var compSum float64
	hasComputed := false
	var ovSum float64
	ovCount := 0
	for _, a := range allocs {
		if a.OverrideGradingGrade != nil {
			ovSum += *a.OverrideGradingGrade
			ovCount++
		}
		if a.GradedAt != nil || a.GradingGrade != nil {
			hasComputed = true
			if a.Status == StatusAssessmentSubmitted && a.GradingGrade != nil {
				compSum += *a.GradingGrade
			}
		}
	}
	if hasComputed {
		c := round2(math.Min(math.Max(compSum/float64(len(allocs)), 0), maxScore))
		computed = &c
	}
	if ovCount > 0 {
		o := round2(math.Min(math.Max(ovSum/float64(ovCount), 0), maxScore))
		override = &o
		effective = &o
	} else if computed != nil {
		e := *computed
		effective = &e
	}
	return computed, override, effective
}
