package quiz

import (
	"crypto/rand"
	"fmt"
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

const (
	maxPromptLen       = 20000
	maxInstructionsLen = 100000
	maxFeedbackLen     = 20000
	maxTags            = 20
	maxTagLen          = 50
	maxSearchLen       = 200
	maxQuizQuestions   = 500
	maxSectionTitleLen = 200
	maxAnswersPerSave  = 100
	maxTimeLimit       = 365 * 24 * 60 * 60
	maxAttemptsLimit   = 100
	// maxPoints is the largest value NUMERIC(6,2) holds.
	maxPoints = 9999.99
)

// deadline is when an attempt started at startedAt ends: after the time limit,
// but never after the quiz closes. nil means it runs until submitted.
func deadline(startedAt time.Time, limitSeconds *int32, closeAt *time.Time) *time.Time {
	var end *time.Time
	if limitSeconds != nil {
		at := startedAt.Add(time.Duration(*limitSeconds) * time.Second)
		end = &at
	}
	if closeAt != nil && (end == nil || closeAt.Before(*end)) {
		at := *closeAt
		end = &at
	}
	return end
}

// isOpen reports whether an attempt still takes answers at now: it is in
// progress and its deadline, plus Grace, has not passed.
func isOpen(attempt Attempt, now time.Time) bool {
	return attempt.Status == StatusInProgress &&
		(attempt.DeadlineAt == nil || !now.After(attempt.DeadlineAt.Add(Grace)))
}

// resultsVisible reports whether a student may see the score, the grades of the
// answers and the answer keys of a finished attempt. Staff always may.
func resultsVisible(mode string, closeAt *time.Time, status string, now time.Time) bool {
	if status == StatusInProgress {
		return false
	}
	switch mode {
	case ResultsImmediately:
		return true
	case ResultsAfterClose:
		return closeAt != nil && !now.Before(*closeAt)
	default:
		return false
	}
}

// checkWindow refuses to start an attempt outside open_at and close_at.
func checkWindow(settings Settings, now time.Time) error {
	if settings.OpenAt != nil && now.Before(*settings.OpenAt) {
		return apperr.Conflict(CodeQuizNotOpen, "this quiz is not open yet")
	}
	if settings.CloseAt != nil && !now.Before(*settings.CloseAt) {
		return apperr.Conflict(CodeQuizClosed, "this quiz is closed")
	}
	return nil
}

// normalizeSettings checks the settings an author chose. Times are kept in UTC
// at the precision of the database, and instructions HTML is sanitized while
// preserving legacy plain-text and Markdown instructions.
func normalizeSettings(settings Settings) (Settings, error) {
	if err := prose("instructions", settings.Instructions, maxInstructionsLen); err != nil {
		return Settings{}, err
	}
	if settings.Instructions != "" {
		cleaned := sanitize.HTML(settings.Instructions)
		if sanitize.IsBlank(cleaned) {
			cleaned = ""
		}
		if utf8.RuneCountInString(cleaned) > maxInstructionsLen {
			return Settings{}, apperr.Invalid("instructions", "is too long")
		}
		settings.Instructions = cleaned
	}
	if limit := settings.TimeLimitSeconds; limit != nil && (*limit < 1 || *limit > maxTimeLimit) {
		return Settings{}, apperr.Invalid("time_limit_seconds", "must be between 1 second and 365 days")
	}
	if settings.MaxAttempts < UnlimitedAttempts || settings.MaxAttempts > maxAttemptsLimit {
		return Settings{}, apperr.Invalid("max_attempts", "must be 0 for unlimited, or between 1 and 100")
	}
	if settings.GradingMethod == "" {
		settings.GradingMethod = GradingMethodHighest
	}
	switch settings.GradingMethod {
	case GradingMethodHighest, GradingMethodAverage, GradingMethodFirst, GradingMethodLast:
	default:
		return Settings{}, apperr.Invalid("grading_method", "must be highest, average, first or last")
	}
	if settings.ExamMode == "" {
		settings.ExamMode = ExamModeStandard
	}
	switch settings.ExamMode {
	case ExamModeStandard, ExamModeStrict:
	default:
		return Settings{}, apperr.Invalid("exam_mode", "must be standard or strict")
	}
	switch settings.ShowResultsMode {
	case ResultsImmediately, ResultsAfterClose, ResultsNever:
	default:
		return Settings{}, apperr.Invalid("show_results_mode", "must be immediately, after_close or never")
	}
	if err := checkPoints("max_score", settings.MaxScore); err != nil {
		return Settings{}, err
	}
	settings.OpenAt = storedTime(settings.OpenAt)
	settings.CloseAt = storedTime(settings.CloseAt)
	if settings.OpenAt != nil && settings.CloseAt != nil && settings.CloseAt.Before(*settings.OpenAt) {
		return Settings{}, apperr.Invalid("close_at", "must not be before open_at")
	}
	return settings, nil
}

// normalizeSection checks what an author chose for a sub-test.
func normalizeSection(section Section) (Section, error) {
	section.Title = strings.TrimSpace(section.Title)
	switch {
	case section.Title == "" || utf8.RuneCountInString(section.Title) > maxSectionTitleLen:
		return Section{}, apperr.Invalid("title", "must have 1 to 200 characters")
	case !validText(section.Title) || strings.ContainsFunc(section.Title, unicode.IsControl):
		return Section{}, apperr.Invalid("title", "contains invalid characters")
	}
	if section.MaxScore != nil {
		if err := checkPoints("max_score", *section.MaxScore); err != nil {
			return Section{}, err
		}
	}
	if passing := section.PassingScore; passing != nil {
		if math.IsNaN(*passing) || *passing < 0 || *passing > maxPoints || !hundredths(*passing) {
			return Section{}, apperr.Invalid("passing_score", "must be between 0 and 9999.99, with two decimals")
		}
		if section.MaxScore != nil && *passing > *section.MaxScore {
			return Section{}, apperr.Invalid("passing_score", "must not be above max_score")
		}
	}
	return section, nil
}

// normalizeQuestion checks everything about a question but who writes it.
// Rich-text HTML in the prompt is sanitized with platform/sanitize.HTML while
// preserving plain-text and legacy markdown prompts.
func normalizeQuestion(question Question) (Question, error) {
	if !validKind(question.Kind) {
		return Question{}, apperr.Invalid("kind", "must be mcq, multi_select, true_false, short_answer or essay")
	}
	if err := prose("prompt", question.Prompt, maxPromptLen); err != nil {
		return Question{}, err
	}
	cleanedPrompt := sanitize.HTML(question.Prompt)
	if sanitize.IsBlank(cleanedPrompt) {
		return Question{}, apperr.Invalid("prompt", "is required")
	}
	if utf8.RuneCountInString(cleanedPrompt) > maxPromptLen {
		return Question{}, apperr.Invalid("prompt", fmt.Sprintf("must be at most %d characters", maxPromptLen))
	}
	question.Prompt = cleanedPrompt
	if err := checkPoints("default_points", question.DefaultPoints); err != nil {
		return Question{}, err
	}
	payload, err := normalizePayload(question.Kind, question.Payload)
	if err != nil {
		return Question{}, err
	}
	question.Payload = payload
	if question.Tags, err = normalizeTags(question.Tags); err != nil {
		return Question{}, err
	}
	return question, nil
}

// normalizeTags trims, lower-cases and de-duplicates tags.
func normalizeTags(tags []string) ([]string, error) {
	normalized := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.ToLower(strings.TrimSpace(tag))
		switch {
		case tag == "" || utf8.RuneCountInString(tag) > maxTagLen:
			return nil, apperr.Invalid("tags", "each tag must have 1 to 50 characters")
		case !validText(tag) || strings.ContainsFunc(tag, unicode.IsControl):
			return nil, apperr.Invalid("tags", "contains invalid characters")
		}
		if !slices.Contains(normalized, tag) {
			normalized = append(normalized, tag)
		}
	}
	if len(normalized) > maxTags {
		return nil, apperr.Invalid("tags", "at most 20 tags")
	}
	return normalized, nil
}

// normalizeFilter checks the filters of a bank listing. The search text is
// escaped for LIKE.
func normalizeFilter(filter QuestionFilter) (QuestionFilter, error) {
	if filter.Kind != "" && !validKind(filter.Kind) {
		return QuestionFilter{}, apperr.Invalid("kind", "is not a question kind")
	}
	filter.Tag = strings.ToLower(strings.TrimSpace(filter.Tag))
	filter.Search = strings.TrimSpace(filter.Search)
	if !validText(filter.Tag) || !validText(filter.Search) {
		return QuestionFilter{}, apperr.Invalid("search", "contains invalid characters")
	}
	if utf8.RuneCountInString(filter.Search) > maxSearchLen {
		return QuestionFilter{}, apperr.Invalid("search", "is too long")
	}
	filter.Search = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(filter.Search)
	return filter, nil
}

// checkPoints requires 0 < v <= 9999.99 with at most two decimals.
func checkPoints(field string, v float64) error {
	if math.IsNaN(v) || v <= 0 || v > maxPoints || !hundredths(v) {
		return apperr.Invalid(field, "must be above 0, at most 9999.99, with two decimals")
	}
	return nil
}

// checkAwarded requires 0 <= v <= limit with at most two decimals.
func checkAwarded(v, limit float64) error {
	switch {
	case math.IsNaN(v) || v < 0 || v > limit:
		return apperr.Invalid("points_awarded", "must be between 0 and the points of the question")
	case !hundredths(v):
		return apperr.Invalid("points_awarded", "must not have more than two decimals")
	}
	return nil
}

// hundredths reports whether v has at most two decimals, as the database keeps
// them. Storing more would round a value past a limit it was checked against.
func hundredths(v float64) bool {
	scaled := v * 100
	return math.Abs(scaled-math.Round(scaled)) < 1e-6
}

func storedTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	stored := t.UTC().Truncate(time.Microsecond)
	return &stored
}

// validText rejects strings PostgreSQL cannot store.
func validText(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

// prose checks a free text value, which may span lines.
func prose(field, value string, maxLen int) error {
	if !validText(value) {
		return apperr.Invalid(field, "contains invalid characters")
	}
	if utf8.RuneCountInString(value) > maxLen {
		return apperr.Invalid(field, "is too long")
	}
	return nil
}

// shuffleFunc permutes n elements through swap.
type shuffleFunc func(n int, swap func(i, j int)) error

// cryptoShuffle is a Fisher-Yates shuffle on crypto/rand, so that students
// cannot predict the order of another attempt.
func cryptoShuffle(n int, swap func(i, j int)) error {
	for i := n - 1; i > 0; i-- {
		j, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return fmt.Errorf("quiz.shuffle: %w", err)
		}
		swap(i, int(j.Int64()))
	}
	return nil
}

// buildSlots fixes the questions of a new attempt: their order, pages and
// points, and the order of their options. listed is in the quiz's order, with
// the question drawn for each random slot filled in; questions missing from
// byID are skipped. Shuffled questions stay on their page, or with sections in
// their sub-test, whose order is fixed, unless the quiz mixes them: then its
// shuffle runs across the whole list. A question that locks its option order
// keeps it even when the quiz shuffles options.
func buildSlots(listed []QuizQuestion, byID map[uuid.UUID]Question, settings Settings, sections []Section, shuffle shuffleFunc) ([]Slot, error) {
	slots := make([]Slot, 0, len(listed))
	for _, entry := range groupBySection(listed, sections) {
		question, ok := byID[entry.QuestionID]
		if !ok {
			continue
		}
		slot := Slot{
			QuestionID: entry.QuestionID, Points: entry.Points, PageNumber: max(entry.PageNumber, 1),
			SectionID: entry.SectionID,
		}
		for _, option := range question.Payload.Options {
			slot.Options = append(slot.Options, option.ID)
		}
		locked := question.Payload.LockOptionOrder != nil && *question.Payload.LockOptionOrder
		if settings.ShuffleOptions && !locked && len(slot.Options) > 1 {
			if err := shuffle(len(slot.Options), func(i, j int) {
				slot.Options[i], slot.Options[j] = slot.Options[j], slot.Options[i]
			}); err != nil {
				return nil, err
			}
		}
		slots = append(slots, slot)
	}
	switch {
	case len(sections) > 0 && settings.MixSections && settings.ShuffleQuestions:
		if err := shuffleSlots(slots, shuffle); err != nil {
			return nil, err
		}
	case len(sections) > 0:
		if err := shuffleWithinSections(slots, sections, settings.ShuffleQuestions, shuffle); err != nil {
			return nil, err
		}
	case settings.ShuffleQuestions:
		if err := shuffleWithinPages(slots, shuffle); err != nil {
			return nil, err
		}
	}
	return slots, nil
}

func totalPoints(slots []Slot) float64 {
	total := 0.0
	for _, slot := range slots {
		total += slot.Points
	}
	return round2(total)
}

func slotOf(slots []Slot, questionID uuid.UUID) (Slot, bool) {
	for _, slot := range slots {
		if slot.QuestionID == questionID {
			return slot, true
		}
	}
	return Slot{}, false
}
