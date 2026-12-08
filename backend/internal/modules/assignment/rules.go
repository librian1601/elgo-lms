package assignment

import (
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	maxInstructionsLen = 100000
	maxTextLen         = 100000
	maxFeedbackLen     = 20000
	// maxScoreLimit is the largest value NUMERIC(6,2) holds.
	maxScoreLimit = 9999.99
)

// lateness applies the deadlines to a submission made at now. late says that it
// is past the due time; an error says that it is not accepted at all:
//
//   - after late_cutoff_at nothing is accepted;
//   - without allow_late nothing is accepted after due_at.
//
// A submission exactly at a deadline still meets it.
func lateness(settings Settings, now time.Time) (late bool, err error) {
	late = settings.DueAt != nil && now.After(*settings.DueAt)
	cutOff := settings.LateCutoffAt != nil && now.After(*settings.LateCutoffAt)
	if cutOff || (late && !settings.AllowLate) {
		return late, apperr.Conflict(CodeSubmissionsClosed, "the deadline for this assignment has passed")
	}
	return late, nil
}

// mayReplace refuses to overwrite graded work. previous is nil for a first
// submission.
func mayReplace(previous *Submission) error {
	if previous != nil && previous.Status == StatusGraded {
		return apperr.Conflict(CodeSubmissionGraded, "a graded submission cannot be changed")
	}
	return nil
}

// checkWork matches a submission against what the assignment accepts. Text of
// white space only counts as no text.
func checkWork(settings Settings, work Work) error {
	hasText := strings.TrimSpace(work.Text) != ""
	hasFile := work.File != nil
	switch {
	case settings.SubmissionType == TypeText && hasFile:
		return apperr.Invalid("file", "this assignment accepts text only")
	case settings.SubmissionType == TypeText && !hasText:
		return apperr.Invalid("text_content", "is required")
	case settings.SubmissionType == TypeFile && hasText:
		return apperr.Invalid("text_content", "this assignment accepts a file only")
	case settings.SubmissionType == TypeFile && !hasFile:
		return apperr.Invalid("file", "is required")
	case !hasText && !hasFile:
		return apperr.Invalid("text_content", "write a text or attach a file")
	}
	if hasFile {
		if work.File.Size <= 0 {
			return apperr.Invalid("file", "is empty")
		}
		if work.File.Size > settings.MaxFileSizeBytes {
			return apperr.Invalid("file", "is larger than this assignment allows")
		}
	}
	return prose("text_content", work.Text, maxTextLen)
}

// hundredths reports whether v has at most two decimals, as the database keeps
// them. Storing more would round a value past a limit it was checked against.
func hundredths(v float64) bool {
	scaled := v * 100
	return math.Abs(scaled-math.Round(scaled)) < 1e-6
}

// checkScore requires 0 <= score <= maxScore.
func checkScore(score, maxScore float64) error {
	switch {
	case math.IsNaN(score) || score < 0 || score > maxScore:
		return apperr.Invalid("score", "must be between 0 and the maximum score")
	case !hundredths(score):
		return apperr.Invalid("score", "must not have more than two decimals")
	}
	return nil
}

// normalizeSettings checks the settings an author chose. Times are kept in UTC
// at the precision of the database.
func normalizeSettings(settings Settings) (Settings, error) {
	if err := prose("instructions", settings.Instructions, maxInstructionsLen); err != nil {
		return Settings{}, err
	}
	switch settings.SubmissionType {
	case TypeText, TypeFile, TypeBoth:
	default:
		return Settings{}, apperr.Invalid("submission_type", "must be text, file or both")
	}
	if math.IsNaN(settings.MaxScore) || settings.MaxScore <= 0 || settings.MaxScore > maxScoreLimit ||
		!hundredths(settings.MaxScore) {
		return Settings{}, apperr.Invalid("max_score", "must be above 0, at most 9999.99, with two decimals")
	}
	if settings.MaxFileSizeBytes <= 0 || settings.MaxFileSizeBytes > MaxFileSizeLimit {
		return Settings{}, apperr.Invalid("max_file_size_bytes", "must be between 1 byte and 25 MiB")
	}
	settings.DueAt = storedTime(settings.DueAt)
	settings.LateCutoffAt = storedTime(settings.LateCutoffAt)
	if settings.DueAt != nil && settings.LateCutoffAt != nil && settings.LateCutoffAt.Before(*settings.DueAt) {
		return Settings{}, apperr.Invalid("late_cutoff_at", "must not be before due_at")
	}
	return settings, nil
}

func storedTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	stored := t.UTC().Truncate(time.Microsecond)
	return &stored
}

// prose checks a free text value, which may span lines. PostgreSQL cannot store
// NUL bytes or invalid UTF-8.
func prose(field, value string, maxLen int) error {
	if !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
		return apperr.Invalid(field, "contains invalid characters")
	}
	if utf8.RuneCountInString(value) > maxLen {
		return apperr.Invalid(field, "is too long")
	}
	return nil
}
