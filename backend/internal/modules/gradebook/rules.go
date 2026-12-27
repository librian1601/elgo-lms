package gradebook

import (
	"errors"
	"math"
	"unicode/utf8"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// hundredths reports whether v has at most two decimals, as the database keeps
// them. Storing more would round a value past a limit it was checked against.
func hundredths(v float64) bool {
	scaled := v * 100
	return math.Abs(scaled-math.Round(scaled)) < 1e-6
}

func finite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func checkName(field, value string) error {
	switch {
	case value == "":
		return apperr.Invalid(field, "is required")
	case !utf8.ValidString(value):
		return apperr.Invalid(field, "must be valid UTF-8")
	case utf8.RuneCountInString(value) > maxNameLen:
		return apperr.Invalid(field, "must be at most 200 characters")
	}
	return nil
}

func checkCategory(category Category) error {
	if err := checkName("name", category.Name); err != nil {
		return err
	}
	if !finite(category.Weight) || category.Weight < 0 || category.Weight > MaxCategoryWeight ||
		!hundredths(category.Weight) {
		return apperr.Invalid("weight", "must be between 0 and 100, with two decimals")
	}
	return nil
}

func checkItem(item Item) error {
	if err := checkName("title", item.Title); err != nil {
		return err
	}
	if !finite(item.MaxScore) || item.MaxScore <= 0 || item.MaxScore > MaxScoreLimit ||
		!hundredths(item.MaxScore) {
		return apperr.Invalid("max_score", "must be above 0, at most 9999.99, with two decimals")
	}
	if !finite(item.Weight) || item.Weight < 0 || item.Weight > MaxItemWeight || !hundredths(item.Weight) {
		return apperr.Invalid("weight", "must be between 0 and 999.99, with two decimals")
	}
	return nil
}

// checkOverride checks what can be checked without the item; SetEntry compares
// the score with the item's maximum.
func checkOverride(override Override) error {
	if score := override.Score; score != nil {
		if !finite(*score) || *score < 0 || *score > MaxScoreLimit || !hundredths(*score) {
			return apperr.Invalid("override_score", "must be between 0 and the maximum score, with two decimals")
		}
	}
	switch {
	case !utf8.ValidString(override.Feedback):
		return apperr.Invalid("feedback", "must be valid UTF-8")
	case utf8.RuneCountInString(override.Feedback) > maxFeedbackLen:
		return apperr.Invalid("feedback", "must be at most 20000 characters")
	}
	return nil
}

// checkGrade refuses a grade the tables cannot hold, which no retry would fix.
func checkGrade(grade Grade) error {
	switch {
	case grade.SourceType != SourceAssignment &&
		grade.SourceType != SourceQuiz &&
		grade.SourceType != SourceLesson &&
		grade.SourceType != SourceWorkshopSubmission &&
		grade.SourceType != SourceWorkshopAssessment &&
		grade.SourceType != SourceScorm:
		return errors.New("unknown source type " + grade.SourceType)
	case !finite(grade.MaxScore) || grade.MaxScore <= 0 || grade.MaxScore > MaxScoreLimit:
		return errors.New("max score out of range")
	case !finite(grade.Score) || grade.Score < 0 || grade.Score > MaxScoreLimit:
		return errors.New("score out of range")
	case grade.GradedAt.IsZero():
		return errors.New("graded_at is missing")
	}
	return nil
}
