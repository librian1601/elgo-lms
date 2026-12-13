package choice

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func validShowResults(v string) error {
	switch v {
	case ShowResultsNever, ShowResultsAfterAnswer, ShowResultsAfterClose, ShowResultsAlways:
		return nil
	default:
		return apperr.Invalid("show_results", "must be never, after_answer, after_close or always")
	}
}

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

func normalizeLabel(raw string, index int) (string, error) {
	label := strings.TrimSpace(raw)
	field := fmt.Sprintf("options[%d].label", index)
	switch {
	case !utf8.ValidString(label) || strings.ContainsFunc(label, unicode.IsControl):
		return "", apperr.Invalid(field, "contains invalid characters")
	case label == "":
		return "", apperr.Invalid(field, "is required")
	case utf8.RuneCountInString(label) > maxLabel:
		return "", apperr.Invalid(field, "is too long")
	}
	return label, nil
}

func validateMaxAnswers(v *int32, index int) error {
	if v == nil {
		return nil
	}
	if *v < 1 || *v > maxQuota {
		return apperr.Invalid(fmt.Sprintf("options[%d].max_answers", index), "must be between 1 and 100000")
	}
	return nil
}

func validateNewOptions(inputs []OptionInput) ([]OptionInput, error) {
	if len(inputs) < minOptions || len(inputs) > maxOptions {
		return nil, apperr.Invalid("options", fmt.Sprintf("must have between %d and %d options", minOptions, maxOptions))
	}
	out := make([]OptionInput, len(inputs))
	for i, opt := range inputs {
		label, err := normalizeLabel(opt.Label, i)
		if err != nil {
			return nil, err
		}
		if err := validateMaxAnswers(opt.MaxAnswers, i); err != nil {
			return nil, err
		}
		out[i] = OptionInput{Label: label, MaxAnswers: opt.MaxAnswers}
	}
	return out, nil
}

func validateUpsertOptions(inputs []OptionUpsert) ([]OptionUpsert, error) {
	if len(inputs) < minOptions || len(inputs) > maxOptions {
		return nil, apperr.Invalid("options", fmt.Sprintf("must have between %d and %d options", minOptions, maxOptions))
	}
	seenIDs := make(map[uuid.UUID]struct{}, len(inputs))
	out := make([]OptionUpsert, len(inputs))
	for i, opt := range inputs {
		label, err := normalizeLabel(opt.Label, i)
		if err != nil {
			return nil, err
		}
		if err := validateMaxAnswers(opt.MaxAnswers, i); err != nil {
			return nil, err
		}
		if opt.ID != nil {
			if _, dup := seenIDs[*opt.ID]; dup {
				return nil, apperr.Invalid(fmt.Sprintf("options[%d].id", i), "duplicate option id")
			}
			seenIDs[*opt.ID] = struct{}{}
		}
		out[i] = OptionUpsert{ID: opt.ID, Label: label, MaxAnswers: opt.MaxAnswers}
	}
	return out, nil
}

func validateSelectedOptionIDs(ids []uuid.UUID) error {
	if len(ids) == 0 || len(ids) > maxOptions {
		return apperr.Invalid("option_ids", "at least one option must be selected")
	}
	seen := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			return apperr.Invalid("option_ids", "contains an invalid option id")
		}
		if _, dup := seen[id]; dup {
			return apperr.Invalid("option_ids", "contains duplicate option ids")
		}
		seen[id] = struct{}{}
	}
	return nil
}

// isOpenWindow reports whether now falls within [openAt, closeAt).
func isOpenWindow(openAt, closeAt *time.Time, now time.Time) bool {
	if openAt != nil && now.Before(*openAt) {
		return false
	}
	if closeAt != nil && !now.Before(*closeAt) {
		return false
	}
	return true
}

// isClosedWindow reports whether closeAt has passed.
func isClosedWindow(closeAt *time.Time, now time.Time) bool {
	return closeAt != nil && !now.Before(*closeAt)
}

// canSeeResults evaluates the show_results policy for a caller.
func canSeeResults(showResults string, manage, hasAnswered, closed bool) bool {
	if manage {
		return true
	}
	switch showResults {
	case ShowResultsAlways:
		return true
	case ShowResultsAfterAnswer:
		return hasAnswered
	case ShowResultsAfterClose:
		return closed
	default:
		return false
	}
}
