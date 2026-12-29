package quiz

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/net/html"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// Attempt selection scopes for psychometric analysis and exam reports.
const (
	ScopeEffective = "effective"
	ScopeAll       = "all"
	ScopeFirst     = "first"
	ScopeLast      = "last"
)

// Supported export formats for /api/v1/quizzes/{id}/reports/export.
const (
	FormatCSV  = "csv"
	FormatXLSX = "xlsx"
	FormatPDF  = "pdf"
)

const (
	histogramBucketCount  = 10
	maxTopShortAnswers    = 5
	maxPromptPreviewRunes = 180
	maxOptionPreviewRunes = 100
	zeroVarianceEpsilon   = 1e-12
)

// AnalysisReport is the complete psychometric item analysis and exam report.
type AnalysisReport struct {
	QuizID            uuid.UUID
	CourseID          uuid.UUID
	QuizTitle         string
	CourseTitle       string
	InstitutionName   string
	GradingMethod     string
	AttemptScope      string
	EffectiveRuleNote string
	GeneratedAt       time.Time
	Summary           AnalysisSummary
	Histogram         []ScoreBucket
	Sections          []SectionAnalysis
	Categories        []CategoryAnalysis
	Items             []ItemAnalysis
}

// AnalysisSummary holds top-level exam descriptive statistics.
type AnalysisSummary struct {
	UniqueParticipants     int
	AnalyzedAttempts       int
	GradedAttempts         int
	PendingGradingAttempts int
	MaxScore               float64
	PassingScore           *float64
	Mean                   *float64
	Median                 *float64
	StdDev                 *float64
	MinScore               *float64
	MaxAchievedScore       *float64
	P25                    *float64
	P75                    *float64
	AvgDurationSeconds     *float64
	PassedCount            *int
	PassRate               *float64
	AllSectionsPassedCount *int
	AllSectionsPassRate    *float64
}

// ScoreBucket represents one 10% interval of the score distribution histogram.
type ScoreBucket struct {
	Index    int
	MinPct   int
	MaxPct   int
	MinScore float64
	MaxScore float64
	Count    int
}

// SectionAnalysis aggregates exam performance for one sub-test (quiz_section).
type SectionAnalysis struct {
	SectionID        *uuid.UUID
	Title            string
	Position         int
	QuestionCount    int
	MaxPoints        float64
	PassingScore     *float64
	ParticipantCount int
	MeanScore        *float64
	MedianScore      *float64
	MinScore         *float64
	MaxScore         *float64
	MeanPct          *float64
	PassedCount      *int
	PassRate         *float64
}

// CategoryAnalysis aggregates item performance by question bank category.
type CategoryAnalysis struct {
	CategoryID    *uuid.UUID
	Name          string
	QuestionCount int
	ResponseCount int
	MeanPct       *float64
}

// OptionDistribution summarizes selection and distractor statistics for one choice.
type OptionDistribution struct {
	OptionID      string
	Label         string
	TextPreview   string
	IsCorrect     bool
	Weight        *float64
	SelectedCount int
	SelectedPct   float64
	UpperPct      *float64
	LowerPct      *float64
	AvgTotalScore *float64
}

// ShortAnswerTopEntry is one frequent submitted short-answer response.
type ShortAnswerTopEntry struct {
	Text      string
	Count     int
	IsCorrect bool
}

// ShortAnswerStats summarizes short-answer outcomes and most common responses.
type ShortAnswerStats struct {
	CorrectCount    int
	IncorrectCount  int
	UnansweredCount int
	TopAnswers      []ShortAnswerTopEntry
}

// EssayStats summarizes manual essay grading coverage and score range.
type EssayStats struct {
	GradedCount   int
	UngradedCount int
	MeanScore     *float64
	MinScore      *float64
	MaxScore      *float64
}

// ItemAnalysis holds psychometric metrics and distractor breakdown for one question.
type ItemAnalysis struct {
	QuestionID        uuid.UUID
	Position          int
	SectionID         *uuid.UUID
	SectionTitle      *string
	CategoryID        *uuid.UUID
	CategoryName      string
	Kind              string
	PromptPreview     string
	MaxPoints         float64
	ShownCount        int
	AnsweredCount     int
	UnansweredCount   int
	GradedCount       int
	CorrectCount      int
	FacilityIndex     *float64
	DiscriminationR   *float64
	DiscriminationD27 *float64
	Options           []OptionDistribution
	ShortAnswerStats  *ShortAnswerStats
	EssayStats        *EssayStats
}

// ReportParticipantRow is one ranked attempt row used by CSV, XLSX, and PDF exports.
type ReportParticipantRow struct {
	Rank            int
	Attempt         Attempt
	User            Participant
	DurationSeconds *float64
	NormalizedScore *float64
	Percent         *float64
	PassedAll       *bool
}

// ReportData bundles the computed AnalysisReport with ranked participant rows
// and normalized section columns so JSON analysis and file exports stay identical.
type ReportData struct {
	Report       AnalysisReport
	Participants []ReportParticipantRow
	SectionCols  []sectionColumn
}

// GetAnalysisReport computes the psychometric item analysis and exam report
// for staff holding quiz:grade or quiz:manage.
func (s *Service) GetAnalysisReport(ctx context.Context, actorID, quizID uuid.UUID, scope string, groupID *uuid.UUID) (AnalysisReport, error) {
	data, err := s.buildReportData(ctx, actorID, quizID, scope, groupID)
	if err != nil {
		return AnalysisReport{}, fmt.Errorf("quiz.GetAnalysisReport: %w", err)
	}
	return data.Report, nil
}

func validateAttemptScope(scope string) (string, error) {
	switch scope {
	case "", ScopeEffective:
		return ScopeEffective, nil
	case ScopeAll, ScopeFirst, ScopeLast:
		return scope, nil
	default:
		return "", apperr.Invalid("attempt_scope", "must be effective, all, first, or last")
	}
}

func (s *Service) buildReportData(ctx context.Context, actorID, quizID uuid.UUID, rawScope string, groupID *uuid.UUID) (ReportData, error) {
	scope, err := validateAttemptScope(rawScope)
	if err != nil {
		return ReportData{}, err
	}
	found, err := s.staffQuiz(ctx, actorID, quizID)
	if err != nil {
		return ReportData{}, err
	}
	filter, err := s.groupFilter(ctx, found.Activity.CourseID, groupID)
	if err != nil {
		return ReportData{}, err
	}

	sections, err := s.store.ListSections(ctx, quizID)
	if err != nil {
		return ReportData{}, err
	}
	quizQuestions, err := s.store.ListQuizQuestions(ctx, quizID)
	if err != nil {
		return ReportData{}, err
	}
	allFinished, err := s.store.ListFinishedQuizAttemptsForAnalysis(ctx, quizID, filter)
	if err != nil {
		return ReportData{}, err
	}

	selected := selectAttemptsByScope(allFinished, scope, found.Settings.GradingMethod)

	attemptIDs := make([]uuid.UUID, len(selected))
	for i, a := range selected {
		attemptIDs[i] = a.ID
	}
	responsesByAttempt, err := s.store.ListResponsesByAttempts(ctx, attemptIDs)
	if err != nil {
		return ReportData{}, err
	}

	// Collect every question ID referenced by fixed slots or attempt draws.
	qIDSet := make(map[uuid.UUID]struct{}, len(quizQuestions))
	for _, qq := range quizQuestions {
		if qq.SlotType == SlotFixed && qq.QuestionID != uuid.Nil {
			qIDSet[qq.QuestionID] = struct{}{}
		}
	}
	for _, a := range selected {
		for _, sl := range a.Slots {
			if sl.QuestionID != uuid.Nil {
				qIDSet[sl.QuestionID] = struct{}{}
			}
		}
	}
	qIDs := make([]uuid.UUID, 0, len(qIDSet))
	for id := range qIDSet {
		qIDs = append(qIDs, id)
	}
	questionsByID, err := s.store.QuestionsByID(ctx, qIDs)
	if err != nil {
		return ReportData{}, err
	}

	catIDSet := make(map[uuid.UUID]struct{})
	for _, q := range questionsByID {
		if q.CategoryID != nil && *q.CategoryID != uuid.Nil {
			catIDSet[*q.CategoryID] = struct{}{}
		}
	}
	catIDs := make([]uuid.UUID, 0, len(catIDSet))
	for id := range catIDSet {
		catIDs = append(catIDs, id)
	}
	catNames, err := s.store.ListQuestionCategoriesByIDs(ctx, catIDs)
	if err != nil {
		return ReportData{}, err
	}

	summaries, err := s.withParticipants(ctx, selected)
	if err != nil {
		return ReportData{}, err
	}

	institutionName := "elgo-lms"
	courseTitle := ""
	if s.reports != nil {
		if name, nameErr := s.reports.InstitutionName(ctx); nameErr != nil {
			s.logger.WarnContext(ctx, "quiz.buildReportData: read institution name", slog.Any("error", nameErr))
		} else if strings.TrimSpace(name) != "" {
			institutionName = strings.TrimSpace(name)
		}
		if title, titleErr := s.reports.CourseTitle(ctx, found.Activity.CourseID); titleErr != nil {
			s.logger.WarnContext(ctx, "quiz.buildReportData: read course title", slog.Any("error", titleErr))
		} else {
			courseTitle = strings.TrimSpace(title)
		}
	}

	return computeAnalysisReport(analysisInput{
		Quiz:            found,
		InstitutionName: institutionName,
		CourseTitle:     courseTitle,
		Scope:           scope,
		GeneratedAt:     s.clock(),
		Sections:        sections,
		QuizQuestions:   quizQuestions,
		Attempts:        summaries,
		Responses:       responsesByAttempt,
		Questions:       questionsByID,
		CategoryNames:   catNames,
	}), nil
}

type analysisInput struct {
	Quiz            Quiz
	InstitutionName string
	CourseTitle     string
	Scope           string
	GeneratedAt     time.Time
	Sections        []Section
	QuizQuestions   []QuizQuestion
	Attempts        []AttemptSummary
	Responses       map[uuid.UUID][]Response
	Questions       map[uuid.UUID]Question
	CategoryNames   map[uuid.UUID]string
}

func effectiveRuleNote(scope, gradingMethod string) string {
	switch scope {
	case ScopeAll:
		return "All finished non-preview attempts are included."
	case ScopeFirst:
		return "First finished non-preview attempt per participant."
	case ScopeLast:
		return "Last finished non-preview attempt per participant."
	default:
		switch gradingMethod {
		case GradingMethodFirst:
			return "Effective attempt per participant: earliest graded attempt (grading_method=first)."
		case GradingMethodLast:
			return "Effective attempt per participant: latest graded attempt (grading_method=last)."
		case GradingMethodAverage:
			return "Effective attempt per participant: latest graded attempt selected for item-level psychometrics (grading_method=average) to avoid duplicating participants."
		default:
			return "Effective attempt per participant: highest graded score (grading_method=highest)."
		}
	}
}

// selectAttemptsByScope filters finished non-preview attempts according to scope
// and gradingMethod. Preview and in_progress attempts are always dropped.
func selectAttemptsByScope(attempts []Attempt, scope, gradingMethod string) []Attempt {
	finished := make([]Attempt, 0, len(attempts))
	for _, a := range attempts {
		if a.IsPreview || a.Status == StatusInProgress {
			continue
		}
		finished = append(finished, a)
	}
	if len(finished) == 0 {
		return nil
	}
	slices.SortStableFunc(finished, func(a, b Attempt) int {
		if c := cmp.Compare(a.Number, b.Number); c != 0 {
			return c
		}
		if a.StartedAt.Before(b.StartedAt) {
			return -1
		}
		if a.StartedAt.After(b.StartedAt) {
			return 1
		}
		return cmp.Compare(a.ID.String(), b.ID.String())
	})
	if scope == ScopeAll {
		return finished
	}

	byUser := make(map[uuid.UUID][]Attempt)
	userOrder := make([]uuid.UUID, 0)
	for _, a := range finished {
		if _, seen := byUser[a.UserID]; !seen {
			userOrder = append(userOrder, a.UserID)
		}
		byUser[a.UserID] = append(byUser[a.UserID], a)
	}

	selected := make([]Attempt, 0, len(userOrder))
	for _, uid := range userOrder {
		list := byUser[uid]
		switch scope {
		case ScopeFirst:
			selected = append(selected, list[0])
		case ScopeLast:
			selected = append(selected, list[len(list)-1])
		default: // ScopeEffective
			selected = append(selected, pickEffectiveAttempt(list, gradingMethod))
		}
	}
	slices.SortStableFunc(selected, func(a, b Attempt) int {
		if a.StartedAt.Before(b.StartedAt) {
			return -1
		}
		if a.StartedAt.After(b.StartedAt) {
			return 1
		}
		return cmp.Compare(a.ID.String(), b.ID.String())
	})
	return selected
}

// pickEffectiveAttempt selects one attempt from a user's attempts sorted by
// attempt_number ASC according to the quiz's grading_method.
func pickEffectiveAttempt(list []Attempt, gradingMethod string) Attempt {
	graded := make([]Attempt, 0, len(list))
	for _, a := range list {
		if a.Status == StatusGraded && a.Score != nil {
			graded = append(graded, a)
		}
	}
	if len(graded) == 0 {
		if gradingMethod == GradingMethodFirst {
			return list[0]
		}
		return list[len(list)-1]
	}
	switch gradingMethod {
	case GradingMethodFirst:
		return graded[0]
	case GradingMethodLast, GradingMethodAverage:
		return graded[len(graded)-1]
	default: // GradingMethodHighest
		best := graded[0]
		bestRatio := attemptScoreRatio(best)
		for _, a := range graded[1:] {
			ratio := attemptScoreRatio(a)
			if ratio > bestRatio || (ratio == bestRatio && a.Number > best.Number) {
				best = a
				bestRatio = ratio
			}
		}
		return best
	}
}

func attemptScoreRatio(a Attempt) float64 {
	if a.Score == nil || a.MaxScore <= 0 {
		return 0
	}
	return *a.Score / a.MaxScore
}

func normalizedAttemptScore(a Attempt, targetMax float64) (float64, bool) {
	if a.Status != StatusGraded || a.Score == nil || targetMax <= 0 {
		return 0, false
	}
	if a.MaxScore <= 0 {
		return 0, true
	}
	if a.MaxScore == targetMax {
		return min(max(round2(*a.Score), 0), targetMax), true
	}
	return scaleScore(*a.Score, a.MaxScore, targetMax), true
}

// computeAnalysisReport executes the full psychometric and reporting pipeline
// purely in memory without touching the database.
func computeAnalysisReport(in analysisInput) ReportData {
	targetMax := in.Quiz.Settings.MaxScore
	if targetMax <= 0 {
		targetMax = DefaultMaxScore
	}

	secDetails := sectionDetails(in.Sections, in.QuizQuestions)
	secCols := sectionColumns(secDetails, in.Attempts)

	// Index attempt responses and raw earned totals per attempt.
	respIndex := make(map[uuid.UUID]map[uuid.UUID]Response, len(in.Attempts))
	rawTotalByAttempt := make(map[uuid.UUID]float64, len(in.Attempts))
	gradedScoreByAttempt := make(map[uuid.UUID]float64, len(in.Attempts))

	uniqueUsers := make(map[uuid.UUID]struct{}, len(in.Attempts))
	gradedScores := make([]float64, 0, len(in.Attempts))
	durations := make([]float64, 0, len(in.Attempts))
	pendingGrading := 0

	thresholdEvaluated := 0
	thresholdPassed := 0

	type gradedAttemptRank struct {
		id    uuid.UUID
		score float64
	}
	gradedForGroups := make([]gradedAttemptRank, 0, len(in.Attempts))

	for _, item := range in.Attempts {
		a := item.Attempt
		uniqueUsers[a.UserID] = struct{}{}

		byQ := make(map[uuid.UUID]Response, len(in.Responses[a.ID]))
		for _, r := range in.Responses[a.ID] {
			byQ[r.QuestionID] = r
		}
		respIndex[a.ID] = byQ

		rawSum := 0.0
		for _, sl := range a.Slots {
			if r, ok := byQ[sl.QuestionID]; ok && r.GradedAt != nil && r.PointsAwarded != nil {
				rawSum += *r.PointsAwarded
			}
		}
		rawTotalByAttempt[a.ID] = rawSum

		if a.SubmittedAt != nil {
			dur := a.SubmittedAt.Sub(a.StartedAt).Seconds()
			if dur < 0 {
				dur = 0
			}
			durations = append(durations, dur)
		}

		if score, ok := normalizedAttemptScore(a, targetMax); ok {
			gradedScores = append(gradedScores, score)
			gradedScoreByAttempt[a.ID] = score
			gradedForGroups = append(gradedForGroups, gradedAttemptRank{id: a.ID, score: score})
			if passed := passedAll(a.SectionScores); passed != nil {
				thresholdEvaluated++
				if *passed {
					thresholdPassed++
				}
			}
		} else {
			pendingGrading++
		}
	}

	// Summary statistics.
	summary := AnalysisSummary{
		UniqueParticipants:     len(uniqueUsers),
		AnalyzedAttempts:       len(in.Attempts),
		GradedAttempts:         len(gradedScores),
		PendingGradingAttempts: pendingGrading,
		MaxScore:               round2(targetMax),
		PassingScore:           combinedPassingScore(secDetails),
	}
	if len(gradedScores) > 0 {
		sorted := slices.Clone(gradedScores)
		slices.Sort(sorted)
		m := meanFloat(sorted)
		summary.Mean = finitePtr2(m)
		summary.Median = finitePtr2(percentileSorted(sorted, 0.50))
		summary.StdDev = finitePtr2(popStdDev(sorted, m))
		summary.MinScore = finitePtr2(sorted[0])
		summary.MaxAchievedScore = finitePtr2(sorted[len(sorted)-1])
		summary.P25 = finitePtr2(percentileSorted(sorted, 0.25))
		summary.P75 = finitePtr2(percentileSorted(sorted, 0.75))
	}
	if len(durations) > 0 {
		summary.AvgDurationSeconds = finitePtr2(meanFloat(durations))
	}
	if thresholdEvaluated > 0 {
		pCount := thresholdPassed
		pRate := round2(float64(thresholdPassed) / float64(thresholdEvaluated) * 100)
		summary.PassedCount = &pCount
		summary.PassRate = &pRate
		allCount := thresholdPassed
		allRate := pRate
		summary.AllSectionsPassedCount = &allCount
		summary.AllSectionsPassRate = &allRate
	}

	// 10-bucket score distribution histogram.
	histogram := buildHistogram(gradedScores, targetMax)

	// Upper & lower 27% groups (only when >= 3 graded attempts exist).
	upperSet := make(map[uuid.UUID]struct{})
	lowerSet := make(map[uuid.UUID]struct{})
	if len(gradedForGroups) >= 3 {
		slices.SortStableFunc(gradedForGroups, func(a, b gradedAttemptRank) int {
			if c := cmp.Compare(b.score, a.score); c != 0 {
				return c
			}
			return cmp.Compare(a.id.String(), b.id.String())
		})
		k := int(math.Round(0.27 * float64(len(gradedForGroups))))
		if k < 1 {
			k = 1
		}
		if 2*k > len(gradedForGroups) {
			k = len(gradedForGroups) / 2
		}
		for i := 0; i < k; i++ {
			upperSet[gradedForGroups[i].id] = struct{}{}
			lowerSet[gradedForGroups[len(gradedForGroups)-1-i].id] = struct{}{}
		}
	}

	// Section breakdown.
	sectionAnalyses := buildSectionAnalyses(secDetails, in.Attempts)

	// Item analysis (fixed slots + any dynamically drawn random questions).
	items, categories := buildItemsAndCategories(
		in,
		respIndex,
		rawTotalByAttempt,
		gradedScoreByAttempt,
		upperSet,
		lowerSet,
	)

	// Ranked participant rows for CSV/XLSX/PDF exports.
	participants := buildParticipantRows(in.Attempts, targetMax)

	report := AnalysisReport{
		QuizID:            in.Quiz.Activity.ID,
		CourseID:          in.Quiz.Activity.CourseID,
		QuizTitle:         in.Quiz.Activity.Title,
		CourseTitle:       in.CourseTitle,
		InstitutionName:   in.InstitutionName,
		GradingMethod:     in.Quiz.Settings.GradingMethod,
		AttemptScope:      in.Scope,
		EffectiveRuleNote: effectiveRuleNote(in.Scope, in.Quiz.Settings.GradingMethod),
		GeneratedAt:       in.GeneratedAt.UTC(),
		Summary:           summary,
		Histogram:         histogram,
		Sections:          sectionAnalyses,
		Categories:        categories,
		Items:             items,
	}

	return ReportData{
		Report:       report,
		Participants: participants,
		SectionCols:  secCols,
	}
}

func combinedPassingScore(sections []SectionDetail) *float64 {
	if len(sections) == 0 {
		return nil
	}
	sum := 0.0
	hasAny := false
	for _, sec := range sections {
		if sec.PassingScore == nil {
			continue
		}
		hasAny = true
		sum += *sec.PassingScore
	}
	if !hasAny {
		return nil
	}
	return finitePtr2(sum)
}

func buildHistogram(scores []float64, maxScore float64) []ScoreBucket {
	buckets := make([]ScoreBucket, histogramBucketCount)
	for i := 0; i < histogramBucketCount; i++ {
		minPct := i * 10
		maxPct := (i + 1) * 10
		buckets[i] = ScoreBucket{
			Index:    i,
			MinPct:   minPct,
			MaxPct:   maxPct,
			MinScore: round2(maxScore * float64(minPct) / 100),
			MaxScore: round2(maxScore * float64(maxPct) / 100),
		}
	}
	if maxScore <= 0 {
		return buckets
	}
	for _, s := range scores {
		pct := (s / maxScore) * 100
		idx := int(math.Floor(pct / 10))
		if idx < 0 {
			idx = 0
		}
		if idx >= histogramBucketCount {
			idx = histogramBucketCount - 1
		}
		buckets[idx].Count++
	}
	return buckets
}

func buildSectionAnalyses(sections []SectionDetail, attempts []AttemptSummary) []SectionAnalysis {
	type secAccum struct {
		sectionID    *uuid.UUID
		title        string
		position     int
		questionCnt  int
		maxPoints    float64
		passingScore *float64
		scores       []float64
		pcts         []float64
		passedCnt    int
		judgedCnt    int
	}

	order := make([]uuid.UUID, 0, len(sections)+1)
	byID := make(map[uuid.UUID]*secAccum, len(sections)+1)
	for i, sec := range sections {
		id := sec.ID
		order = append(order, id)
		byID[id] = &secAccum{
			sectionID:    &id,
			title:        sec.Title,
			position:     i,
			questionCnt:  sec.QuestionCount,
			maxPoints:    sec.EffectiveMaxScore(),
			passingScore: sec.PassingScore,
		}
	}

	for _, item := range attempts {
		a := item.Attempt
		if a.Status != StatusGraded || a.Score == nil {
			continue
		}
		for _, ss := range a.SectionScores {
			key := valueOr(ss.SectionID, uuid.Nil)
			acc, exists := byID[key]
			if !exists {
				order = append(order, key)
				var secIDPtr *uuid.UUID
				title := ss.Title
				if key != uuid.Nil {
					idCopy := key
					secIDPtr = &idCopy
				} else if title == "" {
					title = "Other questions"
				}
				acc = &secAccum{
					sectionID:    secIDPtr,
					title:        title,
					position:     len(order) - 1,
					maxPoints:    ss.MaxScore,
					passingScore: ss.PassingScore,
				}
				byID[key] = acc
			}
			acc.scores = append(acc.scores, ss.Score)
			if ss.MaxScore > 0 {
				acc.pcts = append(acc.pcts, (ss.Score/ss.MaxScore)*100)
			}
			if ss.Passed != nil {
				acc.judgedCnt++
				if *ss.Passed {
					acc.passedCnt++
				}
			}
		}
	}

	out := make([]SectionAnalysis, 0, len(order))
	for pos, id := range order {
		acc := byID[id]
		sa := SectionAnalysis{
			SectionID:        acc.sectionID,
			Title:            acc.title,
			Position:         pos,
			QuestionCount:    acc.questionCnt,
			MaxPoints:        round2(acc.maxPoints),
			PassingScore:     acc.passingScore,
			ParticipantCount: len(acc.scores),
		}
		if len(acc.scores) > 0 {
			sorted := slices.Clone(acc.scores)
			slices.Sort(sorted)
			sa.MeanScore = finitePtr2(meanFloat(sorted))
			sa.MedianScore = finitePtr2(percentileSorted(sorted, 0.50))
			sa.MinScore = finitePtr2(sorted[0])
			sa.MaxScore = finitePtr2(sorted[len(sorted)-1])
		}
		if len(acc.pcts) > 0 {
			sa.MeanPct = finitePtr2(meanFloat(acc.pcts))
		}
		if acc.judgedCnt > 0 {
			pc := acc.passedCnt
			pr := round2(float64(acc.passedCnt) / float64(acc.judgedCnt) * 100)
			sa.PassedCount = &pc
			sa.PassRate = &pr
		}
		out = append(out, sa)
	}
	return out
}

func buildItemsAndCategories(
	in analysisInput,
	respIndex map[uuid.UUID]map[uuid.UUID]Response,
	rawTotalByAttempt map[uuid.UUID]float64,
	gradedScoreByAttempt map[uuid.UUID]float64,
	upperSet map[uuid.UUID]struct{},
	lowerSet map[uuid.UUID]struct{},
) ([]ItemAnalysis, []CategoryAnalysis) {
	secTitles := make(map[uuid.UUID]string, len(in.Sections))
	for _, sec := range in.Sections {
		secTitles[sec.ID] = sec.Title
	}
	for _, item := range in.Attempts {
		for _, sec := range item.Attempt.Sections {
			if _, ok := secTitles[sec.ID]; !ok {
				secTitles[sec.ID] = sec.Title
			}
		}
	}

	type itemBlueprint struct {
		questionID uuid.UUID
		sectionID  *uuid.UUID
		maxPoints  float64
	}
	blueprints := make([]itemBlueprint, 0, len(in.QuizQuestions))
	seenQ := make(map[uuid.UUID]int, len(in.QuizQuestions))
	for _, qq := range in.QuizQuestions {
		if qq.SlotType == SlotFixed && qq.QuestionID != uuid.Nil {
			if _, ok := seenQ[qq.QuestionID]; !ok {
				seenQ[qq.QuestionID] = len(blueprints)
				blueprints = append(blueprints, itemBlueprint{
					questionID: qq.QuestionID,
					sectionID:  qq.SectionID,
					maxPoints:  qq.Points,
				})
			}
		}
	}

	// Discover random-slot questions drawn across analyzed attempts.
	type randomDiscovery struct {
		questionID uuid.UUID
		firstPos   int
		sectionID  *uuid.UUID
		points     float64
	}
	randomFound := make(map[uuid.UUID]*randomDiscovery)
	for _, item := range in.Attempts {
		for pos, sl := range item.Attempt.Slots {
			if sl.QuestionID == uuid.Nil {
				continue
			}
			if _, exists := seenQ[sl.QuestionID]; exists {
				continue
			}
			if existing, ok := randomFound[sl.QuestionID]; ok {
				if pos < existing.firstPos {
					existing.firstPos = pos
				}
			} else {
				randomFound[sl.QuestionID] = &randomDiscovery{
					questionID: sl.QuestionID,
					firstPos:   pos,
					sectionID:  sl.SectionID,
					points:     sl.Points,
				}
			}
		}
	}
	randomList := make([]*randomDiscovery, 0, len(randomFound))
	for _, rd := range randomFound {
		randomList = append(randomList, rd)
	}
	slices.SortStableFunc(randomList, func(a, b *randomDiscovery) int {
		if c := cmp.Compare(a.firstPos, b.firstPos); c != 0 {
			return c
		}
		return cmp.Compare(a.questionID.String(), b.questionID.String())
	})
	for _, rd := range randomList {
		seenQ[rd.questionID] = len(blueprints)
		blueprints = append(blueprints, itemBlueprint{
			questionID: rd.questionID,
			sectionID:  rd.sectionID,
			maxPoints:  rd.points,
		})
	}

	// Category accumulator across all items.
	type catAccum struct {
		id          *uuid.UUID
		name        string
		questions   map[uuid.UUID]struct{}
		fracSum     float64
		responseCnt int
	}
	catByKey := make(map[uuid.UUID]*catAccum)
	catOrder := make([]uuid.UUID, 0)
	getCat := func(catID *uuid.UUID) *catAccum {
		key := uuid.Nil
		name := ""
		var ptr *uuid.UUID
		if catID != nil && *catID != uuid.Nil {
			key = *catID
			idCopy := *catID
			ptr = &idCopy
			name = in.CategoryNames[key]
		}
		if acc, ok := catByKey[key]; ok {
			return acc
		}
		acc := &catAccum{id: ptr, name: name, questions: make(map[uuid.UUID]struct{})}
		catByKey[key] = acc
		catOrder = append(catOrder, key)
		return acc
	}

	// Pre-index attempt slots by question ID for O(1) lookup per attempt.
	attemptSlots := make(map[uuid.UUID]map[uuid.UUID]Slot, len(in.Attempts))
	for _, item := range in.Attempts {
		a := item.Attempt
		m := make(map[uuid.UUID]Slot, len(a.Slots))
		for _, sl := range a.Slots {
			m[sl.QuestionID] = sl
		}
		attemptSlots[a.ID] = m
	}

	items := make([]ItemAnalysis, 0, len(blueprints))
	for idx, bp := range blueprints {
		q, hasQ := in.Questions[bp.questionID]
		if !hasQ {
			q = Question{ID: bp.questionID, Kind: KindMCQ, DefaultPoints: bp.maxPoints}
		}
		maxPts := bp.maxPoints
		if maxPts <= 0 {
			maxPts = q.DefaultPoints
		}

		var secTitlePtr *string
		if bp.sectionID != nil {
			if t, ok := secTitles[*bp.sectionID]; ok && t != "" {
				tc := t
				secTitlePtr = &tc
			}
		}

		catAcc := getCat(q.CategoryID)
		catAcc.questions[q.ID] = struct{}{}

		ia := ItemAnalysis{
			QuestionID:    q.ID,
			Position:      idx + 1,
			SectionID:     bp.sectionID,
			SectionTitle:  secTitlePtr,
			CategoryID:    catAcc.id,
			CategoryName:  catAcc.name,
			Kind:          q.Kind,
			PromptPreview: plainTextPreview(q.Prompt, maxPromptPreviewRunes),
			MaxPoints:     round2(maxPts),
			Options:       []OptionDistribution{},
		}

		// Accumulators for psychometrics.
		facilitySum := 0.0
		facilityDenom := 0
		var corrX, corrY []float64
		var upperFrac, lowerFrac []float64
		upperShown, lowerShown := 0, 0

		// Option stats for MCQ / MultiSelect / WeightedMCQ / TrueFalse.
		type optAccum struct {
			dist          OptionDistribution
			upperSelected int
			lowerSelected int
			totalScoreSum float64
			totalScoreCnt int
		}
		optOrder := make([]string, 0)
		optByID := make(map[string]*optAccum)
		initOption := func(id, label, preview string, correct bool, weight *float64) {
			optOrder = append(optOrder, id)
			optByID[id] = &optAccum{
				dist: OptionDistribution{
					OptionID:    id,
					Label:       label,
					TextPreview: preview,
					IsCorrect:   correct,
					Weight:      weight,
				},
			}
		}
		switch q.Kind {
		case KindMCQ, KindMultiSelect, KindWeightedMCQ:
			highestW := 0.0
			if q.Kind == KindWeightedMCQ {
				highestW = maxWeight(q.Payload.Options)
			}
			for oi, opt := range q.Payload.Options {
				correct := false
				var weightPtr *float64
				switch q.Kind {
				case KindMCQ:
					correct = q.Payload.CorrectOptionID != nil && *q.Payload.CorrectOptionID == opt.ID
				case KindMultiSelect:
					correct = slices.Contains(q.Payload.CorrectOptionIDs, opt.ID)
				case KindWeightedMCQ:
					if opt.Weight != nil {
						w := round2(*opt.Weight)
						weightPtr = &w
						correct = highestW > 0 && *opt.Weight >= highestW
					}
				}
				initOption(opt.ID, optionLetter(oi), plainTextPreview(opt.Text, maxOptionPreviewRunes), correct, weightPtr)
			}
		case KindTrueFalse:
			isTrueCorrect := q.Payload.CorrectAnswer != nil && *q.Payload.CorrectAnswer
			isFalseCorrect := q.Payload.CorrectAnswer != nil && !*q.Payload.CorrectAnswer
			initOption("true", "True", "True", isTrueCorrect, nil)
			initOption("false", "False", "False", isFalseCorrect, nil)
		}

		// Short-answer & essay accumulators.
		type saBucket struct {
			text      string
			count     int
			isCorrect bool
		}
		saBuckets := make(map[string]*saBucket)
		saCaseSensitive := q.Payload.CaseSensitive != nil && *q.Payload.CaseSensitive
		saIncorrect := 0
		var essayScores []float64

		for _, item := range in.Attempts {
			a := item.Attempt
			slot, shown := attemptSlots[a.ID][q.ID]
			if !shown {
				continue
			}
			ia.ShownCount++

			_, inUpper := upperSet[a.ID]
			_, inLower := lowerSet[a.ID]
			if inUpper {
				upperShown++
			}
			if inLower {
				lowerShown++
			}

			resp, hasResp := respIndex[a.ID][q.ID]
			answered := hasResp && isAnswerPresent(q.Kind, resp.Answer)
			if answered {
				ia.AnsweredCount++
			} else {
				ia.UnansweredCount++
			}

			graded := hasResp && resp.GradedAt != nil && resp.PointsAwarded != nil
			if graded {
				ia.GradedCount++
				awarded := *resp.PointsAwarded
				if isResponseCorrect(q.Kind, slot.Points, resp) {
					ia.CorrectCount++
				}
				if slot.Points > 0 {
					frac := min(max(awarded/slot.Points, 0), 1)
					facilitySum += frac
					facilityDenom++

					catAcc.fracSum += frac
					catAcc.responseCnt++

					if _, attemptGraded := gradedScoreByAttempt[a.ID]; attemptGraded {
						rest := rawTotalByAttempt[a.ID] - awarded
						corrX = append(corrX, frac)
						corrY = append(corrY, rest)
						if inUpper {
							upperFrac = append(upperFrac, frac)
						}
						if inLower {
							lowerFrac = append(lowerFrac, frac)
						}
					}
				}
				if q.Kind == KindEssay {
					essayScores = append(essayScores, awarded)
				}
			}

			// Option & distractor accounting.
			totalScore, hasTotal := gradedScoreByAttempt[a.ID]
			recordOption := func(optID string) {
				acc, ok := optByID[optID]
				if !ok {
					return
				}
				acc.dist.SelectedCount++
				if inUpper {
					acc.upperSelected++
				}
				if inLower {
					acc.lowerSelected++
				}
				if hasTotal {
					acc.totalScoreSum += totalScore
					acc.totalScoreCnt++
				}
			}
			switch q.Kind {
			case KindMCQ, KindWeightedMCQ:
				if answered && resp.Answer.OptionID != nil {
					recordOption(*resp.Answer.OptionID)
				}
			case KindMultiSelect:
				if answered {
					dedup := make(map[string]struct{}, len(resp.Answer.OptionIDs))
					for _, oid := range resp.Answer.OptionIDs {
						if _, seen := dedup[oid]; seen {
							continue
						}
						dedup[oid] = struct{}{}
						recordOption(oid)
					}
				}
			case KindTrueFalse:
				if answered && resp.Answer.Value != nil {
					if *resp.Answer.Value {
						recordOption("true")
					} else {
						recordOption("false")
					}
				}
			case KindShortAnswer:
				if answered && resp.Answer.Text != nil {
					display := squash(*resp.Answer.Text)
					key := display
					if !saCaseSensitive {
						key = strings.ToLower(display)
					}
					correct := isResponseCorrect(q.Kind, slot.Points, resp)
					if !correct {
						saIncorrect++
					}
					if b, ok := saBuckets[key]; ok {
						b.count++
						b.isCorrect = b.isCorrect || correct
					} else {
						saBuckets[key] = &saBucket{text: display, count: 1, isCorrect: correct}
					}
				}
			}
		}

		// Finalize psychometric indices (strictly nil when undefined; 0 NaN/Inf).
		if facilityDenom > 0 {
			ia.FacilityIndex = finitePtr2((facilitySum / float64(facilityDenom)) * 100)
		}
		ia.DiscriminationR = pearsonCorrelation4(corrX, corrY)
		if len(upperFrac) > 0 && len(lowerFrac) > 0 {
			d := meanFloat(upperFrac) - meanFloat(lowerFrac)
			ia.DiscriminationD27 = finitePtr4(min(max(d, -1), 1))
		}

		// Finalize option distributions.
		if len(optOrder) > 0 {
			ia.Options = make([]OptionDistribution, 0, len(optOrder))
			for _, oid := range optOrder {
				acc := optByID[oid]
				d := acc.dist
				if ia.ShownCount > 0 {
					d.SelectedPct = round2(float64(d.SelectedCount) / float64(ia.ShownCount) * 100)
				}
				if len(upperSet) > 0 && upperShown > 0 {
					d.UpperPct = finitePtr2(float64(acc.upperSelected) / float64(upperShown) * 100)
				}
				if len(lowerSet) > 0 && lowerShown > 0 {
					d.LowerPct = finitePtr2(float64(acc.lowerSelected) / float64(lowerShown) * 100)
				}
				if acc.totalScoreCnt > 0 {
					d.AvgTotalScore = finitePtr2(acc.totalScoreSum / float64(acc.totalScoreCnt))
				}
				ia.Options = append(ia.Options, d)
			}
		}

		if q.Kind == KindShortAnswer {
			topList := make([]ShortAnswerTopEntry, 0, len(saBuckets))
			for _, b := range saBuckets {
				topList = append(topList, ShortAnswerTopEntry{
					Text:      b.text,
					Count:     b.count,
					IsCorrect: b.isCorrect,
				})
			}
			slices.SortStableFunc(topList, func(a, b ShortAnswerTopEntry) int {
				if c := cmp.Compare(b.Count, a.Count); c != 0 {
					return c
				}
				return cmp.Compare(strings.ToLower(a.Text), strings.ToLower(b.Text))
			})
			if len(topList) > maxTopShortAnswers {
				topList = topList[:maxTopShortAnswers]
			}
			ia.ShortAnswerStats = &ShortAnswerStats{
				CorrectCount:    ia.CorrectCount,
				IncorrectCount:  saIncorrect,
				UnansweredCount: ia.UnansweredCount,
				TopAnswers:      topList,
			}
		}

		if q.Kind == KindEssay {
			es := &EssayStats{
				GradedCount:   len(essayScores),
				UngradedCount: ia.ShownCount - len(essayScores),
			}
			if len(essayScores) > 0 {
				sorted := slices.Clone(essayScores)
				slices.Sort(sorted)
				es.MeanScore = finitePtr2(meanFloat(sorted))
				es.MinScore = finitePtr2(sorted[0])
				es.MaxScore = finitePtr2(sorted[len(sorted)-1])
			}
			ia.EssayStats = es
		}

		items = append(items, ia)
	}

	// Build category summaries (named categories alphabetically, uncategorized last).
	categories := make([]CategoryAnalysis, 0, len(catOrder))
	for _, key := range catOrder {
		acc := catByKey[key]
		ca := CategoryAnalysis{
			CategoryID:    acc.id,
			Name:          acc.name,
			QuestionCount: len(acc.questions),
			ResponseCount: acc.responseCnt,
		}
		if acc.responseCnt > 0 {
			ca.MeanPct = finitePtr2((acc.fracSum / float64(acc.responseCnt)) * 100)
		}
		categories = append(categories, ca)
	}
	slices.SortStableFunc(categories, func(a, b CategoryAnalysis) int {
		aNil := a.CategoryID == nil
		bNil := b.CategoryID == nil
		if aNil != bNil {
			if aNil {
				return 1
			}
			return -1
		}
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})

	return items, categories
}

func buildParticipantRows(attempts []AttemptSummary, targetMax float64) []ReportParticipantRow {
	rows := make([]ReportParticipantRow, len(attempts))
	for i, item := range attempts {
		a := item.Attempt
		user := valueOr(item.User, Participant{ID: a.UserID})
		var durPtr *float64
		if a.SubmittedAt != nil {
			d := a.SubmittedAt.Sub(a.StartedAt).Seconds()
			if d < 0 {
				d = 0
			}
			durPtr = finitePtr2(d)
		}
		var scorePtr, pctPtr *float64
		if norm, ok := normalizedAttemptScore(a, targetMax); ok {
			scorePtr = finitePtr2(norm)
			if targetMax > 0 {
				pctPtr = finitePtr2((norm / targetMax) * 100)
			}
		}
		rows[i] = ReportParticipantRow{
			Attempt:         a,
			User:            user,
			DurationSeconds: durPtr,
			NormalizedScore: scorePtr,
			Percent:         pctPtr,
			PassedAll:       passedAll(a.SectionScores),
		}
	}

	// Rank graded attempts descending by normalized score; ungraded rows follow.
	slices.SortStableFunc(rows, func(a, b ReportParticipantRow) int {
		aGraded := a.NormalizedScore != nil
		bGraded := b.NormalizedScore != nil
		if aGraded != bGraded {
			if aGraded {
				return -1
			}
			return 1
		}
		if aGraded && bGraded {
			if c := cmp.Compare(*b.NormalizedScore, *a.NormalizedScore); c != 0 {
				return c
			}
		}
		if a.DurationSeconds != nil && b.DurationSeconds != nil {
			if c := cmp.Compare(*a.DurationSeconds, *b.DurationSeconds); c != 0 {
				return c
			}
		}
		if a.Attempt.StartedAt.Before(b.Attempt.StartedAt) {
			return -1
		}
		if a.Attempt.StartedAt.After(b.Attempt.StartedAt) {
			return 1
		}
		return cmp.Compare(a.Attempt.ID.String(), b.Attempt.ID.String())
	})

	prevScore := math.NaN()
	prevRank := 0
	for i := range rows {
		if rows[i].NormalizedScore == nil {
			rows[i].Rank = 0
			continue
		}
		score := *rows[i].NormalizedScore
		if i > 0 && !math.IsNaN(prevScore) && score == prevScore {
			rows[i].Rank = prevRank
		} else {
			rows[i].Rank = i + 1
			prevRank = i + 1
			prevScore = score
		}
	}
	return rows
}

func isAnswerPresent(kind string, ans Answer) bool {
	switch kind {
	case KindMCQ, KindWeightedMCQ:
		return ans.OptionID != nil && *ans.OptionID != ""
	case KindMultiSelect:
		return len(ans.OptionIDs) > 0
	case KindTrueFalse:
		return ans.Value != nil
	case KindShortAnswer, KindEssay:
		return ans.Text != nil && strings.TrimSpace(*ans.Text) != ""
	default:
		return false
	}
}

func isResponseCorrect(kind string, slotPoints float64, resp Response) bool {
	if resp.IsCorrect != nil {
		return *resp.IsCorrect
	}
	if kind == KindEssay && resp.GradedAt != nil && resp.PointsAwarded != nil && slotPoints > 0 {
		return *resp.PointsAwarded >= slotPoints-1e-6
	}
	return false
}

// ---- Math & formatting helpers (strictly NaN/Inf-free) ----

func meanFloat(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range vals {
		sum += v
	}
	return sum / float64(len(vals))
}

func percentileSorted(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n == 1 {
		return sorted[0]
	}
	idx := p * float64(n-1)
	lo := int(math.Floor(idx))
	hi := int(math.Ceil(idx))
	if lo == hi {
		return sorted[lo]
	}
	return sorted[lo] + (idx-float64(lo))*(sorted[hi]-sorted[lo])
}

// popStdDev returns the population standard deviation across vals.
func popStdDev(vals []float64, m float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	sumSq := 0.0
	for _, v := range vals {
		d := v - m
		sumSq += d * d
	}
	return math.Sqrt(sumSq / float64(len(vals)))
}

// pearsonCorrelation4 computes Pearson r rounded to 4 decimals. Returns nil
// whenever n < 3 or either series has zero variance (zero NaN/Inf guarantee).
func pearsonCorrelation4(xs, ys []float64) *float64 {
	n := len(xs)
	if n < 3 || len(ys) != n {
		return nil
	}
	mx := meanFloat(xs)
	my := meanFloat(ys)
	var cov, varX, varY float64
	for i := 0; i < n; i++ {
		dx := xs[i] - mx
		dy := ys[i] - my
		cov += dx * dy
		varX += dx * dx
		varY += dy * dy
	}
	if varX <= zeroVarianceEpsilon || varY <= zeroVarianceEpsilon {
		return nil
	}
	denom := math.Sqrt(varX * varY)
	if denom <= zeroVarianceEpsilon || math.IsNaN(denom) || math.IsInf(denom, 0) {
		return nil
	}
	r := cov / denom
	if math.IsNaN(r) || math.IsInf(r, 0) {
		return nil
	}
	return finitePtr4(min(max(r, -1), 1))
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

func finitePtr2(v float64) *float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	r := round2(v)
	return &r
}

func finitePtr4(v float64) *float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	r := round4(v)
	return &r
}

// optionLetter formats 0 -> "A", 25 -> "Z", 26 -> "AA".
func optionLetter(index int) string {
	if index < 0 {
		return ""
	}
	var chars []byte
	for n := index; ; n = n/26 - 1 {
		chars = append(chars, byte('A'+(n%26)))
		if n < 26 {
			break
		}
	}
	slices.Reverse(chars)
	return string(chars)
}

// plainTextPreview strips HTML tags safely and truncates cleanly by rune count.
func plainTextPreview(raw string, maxRunes int) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	doc, err := html.Parse(strings.NewReader(trimmed))
	var out string
	if err != nil {
		out = squash(trimmed)
	} else {
		var b strings.Builder
		hasImg := false
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			if n.Type == html.ElementNode {
				switch n.Data {
				case "script", "style":
					return
				case "img":
					hasImg = true
				case "p", "div", "br", "li", "tr", "td", "th", "h1", "h2", "h3", "h4", "h5", "h6":
					b.WriteByte(' ')
				}
			}
			if n.Type == html.TextNode {
				b.WriteString(n.Data)
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(doc)
		out = squash(b.String())
		if out == "" && hasImg {
			out = "[image]"
		}
	}
	if maxRunes > 0 && utf8.RuneCountInString(out) > maxRunes {
		runes := []rune(out)
		return strings.TrimSpace(string(runes[:maxRunes-1])) + "…"
	}
	return out
}
