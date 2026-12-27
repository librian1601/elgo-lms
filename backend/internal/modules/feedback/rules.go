package feedback

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func validateWindow(openAt, closeAt *time.Time) error {
	if openAt != nil && closeAt != nil && !closeAt.After(*openAt) {
		return apperr.Invalid("close_at", "must be after open_at")
	}
	return nil
}

func normalizeTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func notOpenYet(settings Settings, now time.Time) bool {
	return settings.OpenAt != nil && now.Before(*settings.OpenAt)
}

func isClosed(settings Settings, now time.Time) bool {
	return settings.CloseAt != nil && !now.Before(*settings.CloseAt)
}

func isOpen(settings Settings, now time.Time) bool {
	return !notOpenYet(settings, now) && !isClosed(settings, now)
}

// checkOpen refuses a response outside the window [open_at, close_at).
func checkOpen(settings Settings, now time.Time) error {
	if notOpenYet(settings, now) {
		return apperr.Conflict(CodeNotOpen, "this feedback is not open yet")
	}
	if isClosed(settings, now) {
		return apperr.Conflict(CodeClosed, "this feedback is closed")
	}
	return nil
}

// canViewSummary reports whether a reader may see the summary. Participants see
// it only when the survey shares it, and not before they have responded, so that
// it does not steer their answers.
func canViewSummary(settings Settings, manage, responded bool, now time.Time) bool {
	return manage || (settings.ShowSummary && (responded || isClosed(settings, now)))
}

func isChoice(kind string) bool {
	return kind == QuestionSingleChoice || kind == QuestionMultiChoice
}

func isText(kind string) bool {
	return kind == QuestionShortText || kind == QuestionLongText
}

func validKind(kind string) bool {
	return isChoice(kind) || isText(kind) || kind == QuestionRating || kind == QuestionLabel
}

// asksSomething reports whether any question can be answered.
func asksSomething(questions []Question) bool {
	return slices.ContainsFunc(questions, func(q Question) bool { return q.Kind != QuestionLabel })
}

// cleanText trims raw and refuses what does not belong in it. Line breaks and
// tabs are allowed in multiline text only.
func cleanText(field, raw string, maxLen int, multiline bool) (string, error) {
	text := strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
	invalid := func(r rune) bool {
		return unicode.IsControl(r) && (!multiline || (r != '\n' && r != '\t'))
	}
	switch {
	case !utf8.ValidString(text) || strings.ContainsFunc(text, invalid):
		return "", apperr.Invalid(field, "contains invalid characters")
	case utf8.RuneCountInString(text) > maxLen:
		return "", apperr.Invalid(field, "is too long")
	}
	return text, nil
}

// buildQuestion checks the content of a question. current holds the options the
// question has already, whose ids the input may repeat; new options get new ids.
func buildQuestion(input QuestionInput, current []Option) (Question, error) {
	if !validKind(input.Kind) {
		return Question{}, apperr.Invalid("kind", "is not a question kind")
	}
	prompt, err := cleanText("prompt", input.Prompt, maxPrompt, true)
	if err != nil {
		return Question{}, err
	}
	if prompt == "" {
		return Question{}, apperr.Invalid("prompt", "is required")
	}
	question := Question{
		Kind:     input.Kind,
		Prompt:   prompt,
		Required: input.Required && input.Kind != QuestionLabel,
	}
	if isChoice(input.Kind) {
		question.Options, err = buildOptions(input.Options, current)
		if err != nil {
			return Question{}, err
		}
	} else if len(input.Options) > 0 {
		return Question{}, apperr.Invalid("options", "are only for choice questions")
	}
	switch {
	case input.Kind != QuestionRating && input.RatingMax != nil:
		return Question{}, apperr.Invalid("rating_max", "is only for rating questions")
	case input.Kind != QuestionRating:
	case input.RatingMax == nil:
		question.RatingMax = defaultRatingMax
	case *input.RatingMax < minRatingMax || *input.RatingMax > maxRatingMax:
		return Question{}, apperr.Invalid("rating_max", fmt.Sprintf("must be between %d and %d", minRatingMax, maxRatingMax))
	default:
		question.RatingMax = *input.RatingMax
	}
	return question, nil
}

func buildOptions(inputs []OptionInput, current []Option) ([]Option, error) {
	if len(inputs) < minOptions || len(inputs) > maxOptions {
		return nil, apperr.Invalid("options", fmt.Sprintf("must have between %d and %d options", minOptions, maxOptions))
	}
	used := make(map[uuid.UUID]bool, len(inputs))
	options := make([]Option, len(inputs))
	for i, input := range inputs {
		field := fmt.Sprintf("options[%d]", i)
		label, err := cleanText(field+".label", input.Label, maxOptionLabel, false)
		if err != nil {
			return nil, err
		}
		if label == "" {
			return nil, apperr.Invalid(field+".label", "is required")
		}
		var id uuid.UUID
		if input.ID == nil {
			id, err = uuid.NewV7()
			if err != nil {
				return nil, fmt.Errorf("feedback.buildOptions: %w", err)
			}
		} else {
			id = *input.ID
			if !slices.ContainsFunc(current, func(o Option) bool { return o.ID == id }) {
				return nil, apperr.Invalid(field+".id", "does not belong to this question")
			}
		}
		if used[id] {
			return nil, apperr.Invalid(field+".id", "is repeated")
		}
		used[id] = true
		options[i] = Option{ID: id, Label: label}
	}
	return options, nil
}

// checkAnswered refuses a change that would leave answers without a meaning: once
// a question has some, its kind and scale stay and no option goes away.
func checkAnswered(current, next Question) error {
	keepsOptions := !slices.ContainsFunc(current.Options, func(o Option) bool {
		return !slices.ContainsFunc(next.Options, func(n Option) bool { return n.ID == o.ID })
	})
	if current.Kind == next.Kind && current.RatingMax == next.RatingMax && keepsOptions {
		return nil
	}
	return errQuestionAnswered()
}

func errQuestionAnswered() error {
	return apperr.Conflict(CodeQuestionAnswered, "this question has answers already")
}

// answerField names the answer to a question in validation errors.
func answerField(questionID uuid.UUID) string {
	return "answers." + questionID.String()
}

// checkAnswers matches answers with the questions of the survey and returns the
// ones that say something, in the order of the questions.
func checkAnswers(questions []Question, answers []Answer) ([]Answer, error) {
	byQuestion := make(map[uuid.UUID]Answer, len(answers))
	for _, answer := range answers {
		if _, repeated := byQuestion[answer.QuestionID]; repeated {
			return nil, apperr.Invalid(answerField(answer.QuestionID), "is repeated")
		}
		if !slices.ContainsFunc(questions, func(q Question) bool {
			return q.ID == answer.QuestionID && q.Kind != QuestionLabel
		}) {
			return nil, apperr.Invalid(answerField(answer.QuestionID), "is not a question of this feedback")
		}
		byQuestion[answer.QuestionID] = answer
	}

	accepted := make([]Answer, 0, len(answers))
	missing := make(map[string]string)
	for _, question := range questions {
		answer, given := byQuestion[question.ID]
		if given {
			var err error
			answer, given, err = checkAnswer(question, answer)
			if err != nil {
				return nil, err
			}
		}
		switch {
		case given:
			accepted = append(accepted, answer)
		case question.Required:
			missing[answerField(question.ID)] = "is required"
		}
	}
	if len(missing) > 0 {
		return nil, &apperr.ValidationError{Fields: missing}
	}
	if len(accepted) == 0 {
		return nil, apperr.Invalid("answers", "must answer at least one question")
	}
	return accepted, nil
}

// checkAnswer checks the answer to one question. given is false when the answer
// is empty.
func checkAnswer(question Question, answer Answer) (checked Answer, given bool, err error) {
	field := answerField(question.ID)
	wrongShape := apperr.Invalid(field, "does not match the kind of the question")
	checked.QuestionID = question.ID
	switch {
	case isChoice(question.Kind):
		if answer.Rating != nil || answer.Text != nil {
			return Answer{}, false, wrongShape
		}
		checked.OptionIDs, err = checkOptionIDs(question, answer.OptionIDs)
		return checked, len(checked.OptionIDs) > 0, err
	case question.Kind == QuestionRating:
		if len(answer.OptionIDs) > 0 || answer.Text != nil {
			return Answer{}, false, wrongShape
		}
		if answer.Rating == nil {
			return Answer{}, false, nil
		}
		if *answer.Rating < 1 || *answer.Rating > question.RatingMax {
			return Answer{}, false, apperr.Invalid(field, fmt.Sprintf("must be between 1 and %d", question.RatingMax))
		}
		checked.Rating = answer.Rating
		return checked, true, nil
	default:
		if len(answer.OptionIDs) > 0 || answer.Rating != nil {
			return Answer{}, false, wrongShape
		}
		if answer.Text == nil {
			return Answer{}, false, nil
		}
		long := question.Kind == QuestionLongText
		maxLen := maxShortText
		if long {
			maxLen = maxLongText
		}
		text, textErr := cleanText(field, *answer.Text, maxLen, long)
		if textErr != nil || text == "" {
			return Answer{}, false, textErr
		}
		checked.Text = &text
		return checked, true, nil
	}
}

// checkOptionIDs returns the picked options in the order the question lists them.
func checkOptionIDs(question Question, picked []uuid.UUID) ([]uuid.UUID, error) {
	field := answerField(question.ID)
	if question.Kind == QuestionSingleChoice && len(picked) > 1 {
		return nil, apperr.Invalid(field, "only one option may be selected")
	}
	chosen := make([]uuid.UUID, 0, len(picked))
	for _, option := range question.Options {
		if slices.Contains(picked, option.ID) {
			chosen = append(chosen, option.ID)
		}
	}
	if len(chosen) != len(picked) {
		return nil, apperr.Invalid(field, "contains an unknown or repeated option")
	}
	return chosen, nil
}

// newSubmission returns the row to store for a response of userID. The one of an
// anonymous survey has nothing that leads back to the participant: no user, a
// random id instead of a UUIDv7, which carries the time to the millisecond, and
// only the day it was sent.
func newSubmission(settings Settings, userID uuid.UUID, now time.Time, answers []Answer) (Submission, error) {
	id, err := newResponseID(settings.Anonymous)
	if err != nil {
		return Submission{}, err
	}
	submission := Submission{ID: id, ActivityID: settings.ActivityID, Answers: answers}
	if settings.Anonymous {
		submission.SubmittedAt = now.UTC().Truncate(24 * time.Hour)
	} else {
		submission.UserID = &userID
		submission.SubmittedAt = now.UTC()
	}
	return submission, nil
}

// newResponseID returns the id of a submission or one of its answers.
func newResponseID(anonymous bool) (uuid.UUID, error) {
	generate := uuid.NewV7
	if anonymous {
		generate = uuid.NewRandom
	}
	id, err := generate()
	if err != nil {
		return uuid.Nil, fmt.Errorf("feedback.newResponseID: %w", err)
	}
	return id, nil
}

// present returns submissions the way managers may see them. In an anonymous
// survey it drops who sent them and when, even if the rows said so.
func present(settings Settings, submissions []Submission, people map[uuid.UUID]Person) []SubmissionView {
	views := make([]SubmissionView, len(submissions))
	for i, submission := range submissions {
		views[i] = SubmissionView{ID: submission.ID, Answers: submission.Answers}
		if settings.Anonymous || submission.UserID == nil {
			continue
		}
		person, known := people[*submission.UserID]
		if !known {
			person = Person{ID: *submission.UserID}
		}
		if person.FullName == "" {
			person.FullName = submission.UserID.String()
		}
		submittedAt := submission.SubmittedAt.UTC()
		views[i].Respondent = &person
		views[i].SubmittedAt = &submittedAt
	}
	return views
}

// respondentIDs returns the users to resolve for present: none in an anonymous
// survey.
func respondentIDs(settings Settings, submissions []Submission) []uuid.UUID {
	if settings.Anonymous {
		return nil
	}
	seen := make(map[uuid.UUID]bool, len(submissions))
	ids := make([]uuid.UUID, 0, len(submissions))
	for _, submission := range submissions {
		if submission.UserID != nil && !seen[*submission.UserID] {
			seen[*submission.UserID] = true
			ids = append(ids, *submission.UserID)
		}
	}
	return ids
}

// summarize lays the counts of the store out by question.
func summarize(settings Settings, questions []Question, tally Tally) Summary {
	summary := Summary{
		Anonymous:     settings.Anonymous,
		ResponseCount: tally.Responses,
		Questions:     make([]QuestionSummary, 0, len(questions)),
	}
	for _, question := range questions {
		if question.Kind == QuestionLabel {
			continue
		}
		entry := QuestionSummary{Question: question, AnswerCount: tally.Answers[question.ID]}
		switch {
		case isChoice(question.Kind):
			entry.Options = make([]OptionCount, len(question.Options))
			for i, option := range question.Options {
				entry.Options[i] = OptionCount{Option: option, Count: tally.Options[option.ID]}
			}
		case question.Kind == QuestionRating:
			entry.Ratings, entry.AverageRating = rate(question.RatingMax, tally.Ratings[question.ID])
		default:
			entry.Texts = tally.Texts[question.ID]
			if entry.Texts == nil {
				entry.Texts = []string{}
			}
		}
		summary.Questions = append(summary.Questions, entry)
	}
	return summary
}

// rate returns how often each score from 1 to ratingMax was given, and their
// average unless there are none.
func rate(ratingMax int, counts map[int]int) (ratings []int, average *float64) {
	ratings = make([]int, ratingMax)
	total, sum := 0, 0
	for i := range ratings {
		count := counts[i+1]
		ratings[i] = count
		total += count
		sum += count * (i + 1)
	}
	if total == 0 {
		return ratings, nil
	}
	mean := float64(sum) / float64(total)
	return ratings, &mean
}

// normalize applies the default page size and rejects values out of range.
func (p Page) normalize() (Page, error) {
	if p.Limit == 0 {
		p.Limit = DefaultPageSize
	}
	if p.Limit < 1 || p.Limit > MaxPageSize {
		return Page{}, apperr.Invalid("limit", "must be between 1 and 100")
	}
	if p.Offset < 0 || p.Offset > 1<<30 {
		return Page{}, apperr.Invalid("offset", "is out of range")
	}
	return p, nil
}
