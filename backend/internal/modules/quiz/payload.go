package quiz

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

const (
	minOptions         = 2
	maxOptions         = 50
	maxOptionIDLen     = 64
	maxOptionTextLen   = 2000
	maxAcceptedAnswers = 50
	maxAcceptedLen     = 500
	maxGuidanceLen     = 20000
	maxShortAnswerLen  = 500
	maxEssayLen        = 50000
	maxOptionWeight    = 1000
)

var optionID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// payloadFields lists the fields each kind accepts. Anything else is refused, so
// that a typo or a key of another kind cannot be stored silently.
var payloadFields = map[string][]string{
	KindMCQ:         {"options", "correct_option_id", "explanation"},
	KindMultiSelect: {"options", "correct_option_ids", "scoring", "explanation"},
	KindTrueFalse:   {"correct_answer", "explanation"},
	KindShortAnswer: {"accepted_answers", "case_sensitive", "explanation"},
	KindEssay:       {"guidance", "rubric", "explanation"},
	KindWeightedMCQ: {"options", "lock_option_order", "explanation"},
}

func validKind(kind string) bool {
	_, ok := payloadFields[kind]
	return ok
}

func (p Payload) present() map[string]bool {
	return map[string]bool{
		"options":            p.Options != nil,
		"correct_option_id":  p.CorrectOptionID != nil,
		"correct_option_ids": p.CorrectOptionIDs != nil,
		"scoring":            p.Scoring != nil,
		"correct_answer":     p.CorrectAnswer != nil,
		"accepted_answers":   p.AcceptedAnswers != nil,
		"case_sensitive":     p.CaseSensitive != nil,
		"guidance":           p.Guidance != nil,
		"rubric":             p.Rubric != nil,
		"explanation":        p.Explanation != nil,
		"lock_option_order":  p.LockOptionOrder != nil,
	}
}

func sanitizeOptionalPayloadHTML(field string, value *string, maxLen int) (*string, error) {
	if value == nil {
		return nil, nil
	}
	if err := prose("payload."+field, *value, maxLen); err != nil {
		return nil, err
	}
	cleaned := sanitize.HTML(*value)
	if sanitize.IsBlank(cleaned) {
		return nil, nil
	}
	if utf8.RuneCountInString(cleaned) > maxLen {
		return nil, invalidPayload(field, fmt.Sprintf("must be at most %d characters", maxLen))
	}
	return &cleaned, nil
}

func invalidPayload(field, reason string) error {
	return apperr.Invalid("payload."+field, reason)
}

// normalizePayload checks a payload against its kind, fills in the defaults and
// returns only the fields of that kind.
func normalizePayload(kind string, p Payload) (Payload, error) {
	allowed, ok := payloadFields[kind]
	if !ok {
		return Payload{}, apperr.Invalid("kind", "must be mcq, multi_select, true_false, short_answer, essay or weighted_mcq")
	}
	for field, set := range p.present() {
		if set && !slices.Contains(allowed, field) {
			return Payload{}, invalidPayload(field, "does not apply to "+kind)
		}
	}

	explanation, err := sanitizeOptionalPayloadHTML("explanation", p.Explanation, maxGuidanceLen)
	if err != nil {
		return Payload{}, err
	}

	switch kind {
	case KindMCQ:
		options, optErr := normalizeOptions(p.Options, false)
		if optErr != nil {
			return Payload{}, optErr
		}
		if p.CorrectOptionID == nil || !hasOption(options, *p.CorrectOptionID) {
			return Payload{}, invalidPayload("correct_option_id", "must be the id of one of the options")
		}
		return Payload{Options: options, CorrectOptionID: p.CorrectOptionID, Explanation: explanation}, nil

	case KindMultiSelect:
		options, optErr := normalizeOptions(p.Options, false)
		if optErr != nil {
			return Payload{}, optErr
		}
		if len(p.CorrectOptionIDs) == 0 {
			return Payload{}, invalidPayload("correct_option_ids", "needs at least one option")
		}
		correct := slices.Clone(p.CorrectOptionIDs)
		for _, id := range correct {
			if !hasOption(options, id) {
				return Payload{}, invalidPayload("correct_option_ids", "must list ids of the options")
			}
		}
		slices.Sort(correct)
		if len(slices.Compact(slices.Clone(correct))) != len(correct) {
			return Payload{}, invalidPayload("correct_option_ids", "must not repeat an option")
		}
		scoring := ScoringAllOrNothing
		if p.Scoring != nil {
			scoring = *p.Scoring
		}
		if scoring != ScoringAllOrNothing && scoring != ScoringPartial {
			return Payload{}, invalidPayload("scoring", "must be all_or_nothing or partial")
		}
		return Payload{Options: options, CorrectOptionIDs: correct, Scoring: &scoring, Explanation: explanation}, nil

	case KindTrueFalse:
		if p.CorrectAnswer == nil {
			return Payload{}, invalidPayload("correct_answer", "is required")
		}
		return Payload{CorrectAnswer: p.CorrectAnswer, Explanation: explanation}, nil

	case KindShortAnswer:
		if len(p.AcceptedAnswers) == 0 || len(p.AcceptedAnswers) > maxAcceptedAnswers {
			return Payload{}, invalidPayload("accepted_answers", fmt.Sprintf("needs 1 to %d answers", maxAcceptedAnswers))
		}
		accepted := make([]string, 0, len(p.AcceptedAnswers))
		for _, answer := range p.AcceptedAnswers {
			answer = squash(answer)
			if answer == "" || !validText(answer) || utf8.RuneCountInString(answer) > maxAcceptedLen {
				return Payload{}, invalidPayload("accepted_answers",
					fmt.Sprintf("each answer must have 1 to %d characters", maxAcceptedLen))
			}
			if !slices.Contains(accepted, answer) {
				accepted = append(accepted, answer)
			}
		}
		caseSensitive := p.CaseSensitive != nil && *p.CaseSensitive
		return Payload{AcceptedAnswers: accepted, CaseSensitive: &caseSensitive, Explanation: explanation}, nil

	case KindWeightedMCQ:
		options, optErr := normalizeOptions(p.Options, true)
		if optErr != nil {
			return Payload{}, optErr
		}
		if maxWeight(options) <= 0 {
			return Payload{}, invalidPayload("options", "at least one option needs a weight above 0")
		}
		locked := p.LockOptionOrder != nil && *p.LockOptionOrder
		return Payload{Options: options, LockOptionOrder: &locked, Explanation: explanation}, nil

	default: // KindEssay
		guidance, gErr := sanitizeOptionalPayloadHTML("guidance", p.Guidance, maxGuidanceLen)
		if gErr != nil {
			return Payload{}, gErr
		}
		rubric, rErr := sanitizeOptionalPayloadHTML("rubric", p.Rubric, maxGuidanceLen)
		if rErr != nil {
			return Payload{}, rErr
		}
		return Payload{Guidance: guidance, Rubric: rubric, Explanation: explanation}, nil
	}
}

// normalizeOptions checks and sanitizes the options of a choice question.
// weighted options must each carry a weight; unweighted ones must carry none.
func normalizeOptions(options []Option, weighted bool) ([]Option, error) {
	if len(options) < minOptions || len(options) > maxOptions {
		return nil, invalidPayload("options", fmt.Sprintf("needs %d to %d options", minOptions, maxOptions))
	}
	seen := make(map[string]bool, len(options))
	normalized := make([]Option, len(options))
	for i, option := range options {
		if len(option.ID) > maxOptionIDLen || !optionID.MatchString(option.ID) {
			return nil, invalidPayload("options", "ids must be 1 to 64 letters, digits, - or _")
		}
		if seen[option.ID] {
			return nil, invalidPayload("options", "ids must be unique")
		}
		seen[option.ID] = true
		if err := prose("payload.options", option.Text, maxOptionTextLen); err != nil {
			return nil, err
		}
		cleaned := strings.TrimSpace(sanitize.HTML(option.Text))
		if sanitize.IsBlank(cleaned) {
			return nil, invalidPayload("options", "every option needs a text")
		}
		if utf8.RuneCountInString(cleaned) > maxOptionTextLen {
			return nil, invalidPayload("options", fmt.Sprintf("must be at most %d characters", maxOptionTextLen))
		}
		option.Text = cleaned
		weight, err := normalizeWeight(option.Weight, weighted)
		if err != nil {
			return nil, err
		}
		option.Weight = weight
		normalized[i] = option
	}
	return normalized, nil
}

func normalizeWeight(weight *float64, weighted bool) (*float64, error) {
	if !weighted {
		if weight != nil {
			return nil, invalidPayload("options", "weights apply only to weighted_mcq")
		}
		return nil, nil
	}
	if weight == nil {
		return nil, invalidPayload("options", "every option needs a weight")
	}
	w := *weight
	if math.IsNaN(w) || math.IsInf(w, 0) || w < 0 || w > maxOptionWeight {
		return nil, invalidPayload("options", fmt.Sprintf("weights must be from 0 to %d", maxOptionWeight))
	}
	return &w, nil
}

// maxWeight returns the highest option weight, 0 when none is set.
func maxWeight(options []Option) float64 {
	highest := 0.0
	for _, option := range options {
		if option.Weight != nil && *option.Weight > highest {
			highest = *option.Weight
		}
	}
	return highest
}

// optionWeight returns the weight of the option with the given id.
func optionWeight(options []Option, id string) (float64, bool) {
	i := slices.IndexFunc(options, func(option Option) bool { return option.ID == id })
	if i < 0 || options[i].Weight == nil {
		return 0, false
	}
	return *options[i].Weight, true
}

func hasOption(options []Option, id string) bool {
	return slices.ContainsFunc(options, func(option Option) bool { return option.ID == id })
}

// squash trims white space and turns every inner run of it into one space, so
// that "New  York " matches "New York".
func squash(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// answerKey returns the parts of a payload that give the answer away: what a
// student may see only with the results. The rubric is for graders.
func answerKey(kind string, p Payload, withRubric bool) *Payload {
	key := Payload{
		CorrectOptionID: p.CorrectOptionID, CorrectOptionIDs: p.CorrectOptionIDs, Scoring: p.Scoring,
		CorrectAnswer: p.CorrectAnswer, AcceptedAnswers: p.AcceptedAnswers, CaseSensitive: p.CaseSensitive,
		Explanation: p.Explanation,
	}
	if kind == KindWeightedMCQ {
		// The weights are the key of a weighted question: they come back as
		// options in the authored order, beside the attempt's own options.
		key.Options = slices.Clone(p.Options)
	}
	if withRubric {
		key.Rubric = p.Rubric
	}
	return &key
}

// attemptQuestion prepares a question for the attempt view. The answer key is
// left out unless reveal is set, whatever the payload holds.
func attemptQuestion(question Question, slot Slot, reveal, staff bool) AttemptQuestion {
	view := AttemptQuestion{
		QuestionID: question.ID, Kind: question.Kind, Prompt: question.Prompt, Points: slot.Points,
		Options: withoutWeights(orderOptions(question.Payload.Options, slot.Options)), Guidance: question.Payload.Guidance,
		PageNumber: slot.page(),
	}
	if reveal {
		view.AnswerKey = answerKey(question.Kind, question.Payload, staff)
	}
	return view
}

// withoutWeights copies options without their weights, which give the answer
// away and leave only in an answer key.
func withoutWeights(options []Option) []Option {
	if options == nil {
		return nil
	}
	stripped := make([]Option, len(options))
	for i, option := range options {
		stripped[i] = Option{ID: option.ID, Text: option.Text}
	}
	return stripped
}

// orderOptions puts the options in the order fixed for an attempt. Options added
// to the question since come last, removed ones are dropped.
func orderOptions(options []Option, order []string) []Option {
	if options == nil {
		return nil
	}
	ordered := make([]Option, 0, len(options))
	for _, id := range order {
		if i := slices.IndexFunc(options, func(option Option) bool { return option.ID == id }); i >= 0 {
			ordered = append(ordered, options[i])
		}
	}
	for _, option := range options {
		if !slices.Contains(order, option.ID) {
			ordered = append(ordered, option)
		}
	}
	return ordered
}

// normalizeAnswer checks an answer against its question. An answer with no
// field set clears the question.
func normalizeAnswer(question Question, a Answer) (Answer, error) {
	invalid := func(reason string) error { return apperr.Invalid("answer_payload", reason) }
	if a.OptionID == nil && a.OptionIDs == nil && a.Value == nil && a.Text == nil {
		return Answer{}, nil
	}
	options := question.Payload.Options

	switch question.Kind {
	case KindMCQ, KindWeightedMCQ:
		if a.OptionIDs != nil || a.Value != nil || a.Text != nil {
			return Answer{}, invalid("an " + question.Kind + " answer is an option_id")
		}
		if a.OptionID == nil || !hasOption(options, *a.OptionID) {
			return Answer{}, invalid("option_id is not an option of the question")
		}
		return Answer{OptionID: a.OptionID}, nil

	case KindMultiSelect:
		if a.OptionID != nil || a.Value != nil || a.Text != nil || a.OptionIDs == nil {
			return Answer{}, invalid("a multi_select answer is a list of option_ids")
		}
		chosen := slices.Clone(a.OptionIDs)
		slices.Sort(chosen)
		if len(slices.Compact(slices.Clone(chosen))) != len(chosen) {
			return Answer{}, invalid("option_ids must not repeat an option")
		}
		for _, id := range chosen {
			if !hasOption(options, id) {
				return Answer{}, invalid("option_ids lists an id that is not an option of the question")
			}
		}
		return Answer{OptionIDs: chosen}, nil

	case KindTrueFalse:
		if a.OptionID != nil || a.OptionIDs != nil || a.Text != nil {
			return Answer{}, invalid("a true_false answer is a value")
		}
		return Answer{Value: a.Value}, nil

	default: // KindShortAnswer and KindEssay
		if a.OptionID != nil || a.OptionIDs != nil || a.Value != nil {
			return Answer{}, invalid("this answer is a text")
		}
		limit := maxEssayLen
		if question.Kind == KindShortAnswer {
			limit = maxShortAnswerLen
		}
		if !validText(*a.Text) {
			return Answer{}, invalid("text contains invalid characters")
		}
		if utf8.RuneCountInString(*a.Text) > limit {
			return Answer{}, invalid(fmt.Sprintf("text must not be longer than %d characters", limit))
		}
		return Answer{Text: a.Text}, nil
	}
}
