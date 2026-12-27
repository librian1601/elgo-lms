package scorm

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imsmanifest"
)

func validateTitle(value string) (string, error) {
	title := strings.TrimSpace(value)
	switch {
	case title == "":
		return "", apperr.Invalid("title", "is required")
	case !utf8.ValidString(title):
		return "", apperr.Invalid("title", "must be valid UTF-8")
	case strings.ContainsFunc(title, unicode.IsControl):
		return "", apperr.Invalid("title", "must not contain control characters")
	case utf8.RuneCountInString(title) > maxTitleLen:
		return "", apperr.Invalid("title", fmt.Sprintf("must be at most %d characters", maxTitleLen))
	}
	return title, nil
}

// normalizeTime keeps what timestamptz stores: UTC with microseconds.
func normalizeTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	utc := t.UTC().Truncate(time.Microsecond)
	return &utc
}

func hundredths(v float64) bool {
	return math.Abs(v*100-math.Round(v*100)) < 1e-6
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// apply returns the settings with the changes, checked.
func (s Settings) apply(changes Changes) (Settings, error) {
	if changes.MaxScore != nil {
		s.MaxScore = *changes.MaxScore
	}
	if changes.MaxAttempts.Set {
		s.MaxAttempts = changes.MaxAttempts.Value
	}
	if changes.GradingMethod != nil {
		s.GradingMethod = *changes.GradingMethod
	}
	if changes.PassingScore.Set {
		s.PassingScore = changes.PassingScore.Value
	}
	if changes.OpenAt.Set {
		s.OpenAt = normalizeTime(changes.OpenAt.Value)
	}
	if changes.CloseAt.Set {
		s.CloseAt = normalizeTime(changes.CloseAt.Value)
	}
	switch {
	case math.IsNaN(s.MaxScore) || s.MaxScore <= 0 || s.MaxScore > maxMaxScore || !hundredths(s.MaxScore):
		return s, apperr.Invalid("max_score", "must be above 0, at most 9999.99, with two decimals")
	case s.MaxAttempts != nil && (*s.MaxAttempts < 1 || *s.MaxAttempts > maxMaxAttempts):
		return s, apperr.Invalid("max_attempts", fmt.Sprintf("must be between 1 and %d", maxMaxAttempts))
	case !slices.Contains([]string{GradingHighest, GradingLatest, GradingAverage}, s.GradingMethod):
		return s, apperr.Invalid("grading_method", "is not a grading method")
	case s.PassingScore != nil && (math.IsNaN(*s.PassingScore) || *s.PassingScore < 0 || *s.PassingScore > s.MaxScore || !hundredths(*s.PassingScore)):
		return s, apperr.Invalid("passing_score", "must be between 0 and the maximum score, with two decimals")
	case s.OpenAt != nil && s.CloseAt != nil && !s.CloseAt.After(*s.OpenAt):
		return s, apperr.Invalid("close_at", "must be after open_at")
	}
	return s, nil
}

// checkOpen refuses work outside the window [open_at, close_at), which grace
// extends.
func (s Settings) checkOpen(now time.Time, grace time.Duration) error {
	if s.OpenAt != nil && now.Before(*s.OpenAt) {
		return apperr.Conflict(CodeNotOpen, "this package is not open yet")
	}
	if s.CloseAt != nil && !now.Before(s.CloseAt.Add(grace)) {
		return apperr.Conflict(CodeClosed, "this package is closed")
	}
	return nil
}

// attemptsLeft is nil when attempts are not limited.
func (s Settings) attemptsLeft(used int) *int {
	if s.MaxAttempts == nil {
		return nil
	}
	left := max(int(*s.MaxAttempts)-used, 0)
	return &left
}

// finished means that the content came to a result, good or bad.
func (a Attempt) finished() bool {
	return a.Completion == CompletionCompleted || a.Success != SuccessUnknown
}

// counts reports whether the attempt has a score that counts towards the grade.
// The score of content that is still being worked on does not.
func (a Attempt) counts() bool {
	return a.Score != nil && (a.Status == StatusCompleted || a.finished())
}

// success is whether an attempt passed: by the passing score of the activity if
// it has one, else as the content reported.
func (s Settings) success(a Attempt) string {
	if s.PassingScore == nil || !a.counts() {
		return a.Success
	}
	if round2(*a.Score) >= *s.PassingScore {
		return SuccessPassed
	}
	return SuccessFailed
}

// achieved reports whether an attempt completes the activity: the content was
// completed or passed, or the passing score was reached if there is one.
func (s Settings) achieved(a Attempt) bool {
	if s.PassingScore != nil {
		return a.counts() && s.success(a) == SuccessPassed
	}
	return a.Completion == CompletionCompleted || a.Success == SuccessPassed
}

// finalScore is the grade that the attempts of one participant make, in the
// order of their numbers, or nil if none counts.
func (s Settings) finalScore(attempts []Attempt) *float64 {
	total, highest, latest, count := 0.0, 0.0, 0.0, 0
	for _, attempt := range attempts {
		if !attempt.counts() {
			continue
		}
		count++
		total += *attempt.Score
		highest = max(highest, *attempt.Score)
		latest = *attempt.Score
	}
	if count == 0 {
		return nil
	}
	score := highest
	switch s.GradingMethod {
	case GradingLatest:
		score = latest
	case GradingAverage:
		score = total / float64(count)
	}
	score = round2(score)
	return &score
}

// finished means that there is nothing left to do in the SCO.
func (s SCOState) finished() bool {
	return s.Completion == CompletionCompleted || s.Success != SuccessUnknown
}

// rollUp sums up the SCOs of a package in the attempt. A single SCO speaks for
// the package. Of several, all must be completed, none may fail, and the score
// is the mean of those that have one.
func (a *Attempt) rollUp(states []SCOState) (allFinished bool) {
	completed, untouched, finished, passed, failed := 0, 0, 0, 0, 0
	var scored []SCOState
	for _, state := range states {
		switch state.Completion {
		case CompletionCompleted:
			completed++
		case CompletionNotAttempted:
			untouched++
		}
		if state.finished() {
			finished++
		}
		switch state.Success {
		case SuccessPassed:
			passed++
		case SuccessFailed:
			failed++
		}
		if state.Score != nil {
			scored = append(scored, state)
		}
	}
	allFinished = len(states) > 0 && finished == len(states)

	a.Completion, a.Success = CompletionIncomplete, SuccessUnknown
	switch {
	case len(states) == 1:
		a.Completion, a.Success = states[0].Completion, states[0].Success
	case allFinished && failed > 0:
		a.Success = SuccessFailed
	case allFinished && passed > 0:
		a.Success = SuccessPassed
	}
	if len(states) > 1 && completed == len(states) {
		a.Completion = CompletionCompleted
	} else if untouched == len(states) {
		a.Completion = CompletionNotAttempted
	}

	a.Raw, a.Min, a.Max, a.Scaled, a.Score = nil, nil, nil, nil, nil
	if len(scored) == 1 {
		only := scored[0]
		a.Raw, a.Min, a.Max, a.Scaled = only.Raw, only.Min, only.Max, only.Scaled
	}
	if len(scored) > 0 {
		total := 0.0
		for _, state := range scored {
			total += *state.Score
		}
		mean := math.Round(total/float64(len(scored))*10000) / 10000
		a.Score = &mean
	}
	return allFinished
}

// findItem returns the item of the package that opens a page and has the id.
func findItem(items []imsmanifest.SCORMItem, id string) (imsmanifest.SCORMItem, bool) {
	launchable := imsmanifest.Launchable(items)
	i := slices.IndexFunc(launchable, func(item imsmanifest.SCORMItem) bool { return item.ID == id })
	if i < 0 {
		return imsmanifest.SCORMItem{}, false
	}
	return launchable[i], true
}

// nextSCO is where an attempt goes on: the first SCO that is not finished.
func nextSCO(p Package, states []SCOState) string {
	for _, state := range states {
		if !state.finished() {
			return state.SCOID
		}
	}
	return p.DefaultSCO
}

func (p Paging) normalize() (Paging, error) {
	switch {
	case p.Limit < 1 || p.Limit > MaxPageSize:
		return Paging{}, apperr.Invalid("limit", fmt.Sprintf("must be between 1 and %d", MaxPageSize))
	case p.Offset < 0 || p.Offset > 1<<30:
		return Paging{}, apperr.Invalid("offset", "is out of range")
	}
	return p, nil
}
