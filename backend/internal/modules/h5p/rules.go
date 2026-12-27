package h5p

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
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

// apply returns the window with the changes, checked.
func (w Window) apply(changes Changes) (Window, error) {
	if changes.OpenAt.Set {
		w.OpenAt = normalizeTime(changes.OpenAt.Value)
	}
	if changes.CloseAt.Set {
		w.CloseAt = normalizeTime(changes.CloseAt.Value)
	}
	if w.OpenAt != nil && w.CloseAt != nil && !w.CloseAt.After(*w.OpenAt) {
		return w, apperr.Invalid("close_at", "must be after open_at")
	}
	return w, nil
}

// checkOpen refuses work outside the window [open_at, close_at), which grace
// extends.
func (w Window) checkOpen(now time.Time, grace time.Duration) error {
	if w.OpenAt != nil && now.Before(*w.OpenAt) {
		return apperr.Conflict(CodeNotOpen, "this activity is not open yet")
	}
	if w.CloseAt != nil && !now.Before(w.CloseAt.Add(grace)) {
		return apperr.Conflict(CodeClosed, "this activity is closed")
	}
	return nil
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

// ---- statements ----

var sessionPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

var verbs = []string{VerbAttempted, VerbAnswered, VerbProgressed, VerbCompleted, VerbPassed, VerbFailed}

// normalizeVerb accepts the identifier of a verb or its last segment.
func normalizeVerb(raw string) (string, bool) {
	verb := raw
	for _, scheme := range []string{"http", "https"} {
		if rest, found := strings.CutPrefix(raw, scheme+"://adlnet.gov/expapi/verbs/"); found {
			verb = rest
			break
		}
	}
	return verb, slices.Contains(verbs, verb)
}

// durationPattern is an ISO 8601 duration without years, months, weeks or days,
// which no H5P content reports.
var durationPattern = regexp.MustCompile(`^PT(?:(\d{1,9})H)?(?:(\d{1,9})M)?(?:(\d{1,9}(?:\.\d{1,9})?)S)?$`)

// parseDuration returns whole seconds, at most maxSessionSeconds.
func parseDuration(raw string) (int32, bool) {
	parts := durationPattern.FindStringSubmatch(raw)
	if parts == nil || raw == "PT" {
		return 0, false
	}
	total := 0.0
	for i, unit := range []float64{3600, 60, 1} {
		if parts[i+1] == "" {
			continue
		}
		value, err := strconv.ParseFloat(parts[i+1], 64)
		if err != nil {
			return 0, false
		}
		total += value * unit
	}
	return int32(math.Min(math.Round(total), maxSessionSeconds)), true
}

func (s Score) validate() string {
	for _, part := range []*float64{s.Raw, s.Min, s.Max} {
		if part != nil && !(math.Abs(*part) <= maxScore) { // also refuses NaN
			return "is out of range"
		}
	}
	switch {
	case s.Scaled != nil && !(math.Abs(*s.Scaled) <= 1):
		return "scaled must be between -1 and 1"
	case s.Min != nil && s.Max != nil && *s.Max < *s.Min:
		return "max must not be below min"
	case s.Raw != nil && s.Min != nil && *s.Raw < *s.Min:
		return "raw must not be below min"
	case s.Raw != nil && s.Max != nil && *s.Raw > *s.Max:
		return "raw must not be above max"
	}
	return ""
}

// validate returns the report with the verbs in their short form.
func (r Report) validate() (Report, error) {
	if !sessionPattern.MatchString(r.Session) {
		return Report{}, apperr.Invalid("session", "must be 8 to 64 letters, digits, hyphens or underscores")
	}
	if len(r.Statements) == 0 || len(r.Statements) > maxStatements {
		return Report{}, apperr.Invalid("statements", fmt.Sprintf("must be 1 to %d statements", maxStatements))
	}
	checked := make([]Statement, len(r.Statements))
	last := int32(0)
	for i, statement := range r.Statements {
		field := func(name string) string { return fmt.Sprintf("statements[%d].%s", i, name) }
		if statement.Sequence <= last {
			return Report{}, apperr.Invalid(field("sequence"), "must be positive and rise from one statement to the next")
		}
		last = statement.Sequence
		verb, known := normalizeVerb(statement.Verb)
		if !known {
			return Report{}, apperr.Invalid(field("verb"), "is not a verb that is recorded")
		}
		statement.Verb = verb
		if problem := statement.Score.validate(); problem != "" {
			return Report{}, apperr.Invalid(field("result.score"), problem)
		}
		if statement.Duration != "" {
			if _, valid := parseDuration(statement.Duration); !valid {
				return Report{}, apperr.Invalid(field("result.duration"), "must be an ISO 8601 duration such as PT12.5S")
			}
		}
		checked[i] = statement
	}
	return Report{Session: r.Session, Statements: checked}, nil
}

// achieved reports whether the statement says that the participant completed or
// passed the content.
func (s Statement) achieved() bool {
	return s.Root && (s.Verb == VerbCompleted || s.Verb == VerbPassed || (s.Completion != nil && *s.Completion))
}

// outcome is whether the statement says that the participant passed, or nil if
// it does not say.
func (s Statement) outcome() *bool {
	switch {
	case s.Success != nil:
		return s.Success
	case s.Verb == VerbPassed || s.Verb == VerbFailed:
		passed := s.Verb == VerbPassed
		return &passed
	default:
		return nil
	}
}

// ratio puts a score on a scale on which scores can be compared.
func (s Score) ratio() (float64, bool) {
	if s.Scaled != nil {
		return *s.Scaled, true
	}
	if s.Raw == nil || s.Max == nil {
		return 0, false
	}
	lowest := 0.0
	if s.Min != nil {
		lowest = *s.Min
	}
	if *s.Max <= lowest {
		return 0, false
	}
	return (*s.Raw - lowest) / (*s.Max - lowest), true
}

// betterThan reports whether s replaces the score there is.
func (s Score) betterThan(current Score) bool {
	if s.Raw == nil && s.Scaled == nil {
		return false
	}
	if current.Raw == nil && current.Scaled == nil {
		return true
	}
	ratio, comparable := s.ratio()
	best, known := current.ratio()
	switch {
	case comparable && known:
		return ratio > best
	case comparable != known:
		// A score on a scale says more than one without.
		return comparable
	default:
		return s.Raw != nil && current.Raw != nil && *s.Raw > *current.Raw
	}
}

// record adds the statements of a checked report that the result does not have
// yet, and returns how many those are and whether one of them says that the
// participant completed or passed the content.
func (r *Result) record(report Report, now time.Time) (added int, achieved bool) {
	session := r.session(report.Session)
	for _, statement := range report.Statements {
		if statement.Sequence <= session.Sequence {
			continue // recorded before, and sent again
		}
		session.Sequence = statement.Sequence
		added++
		r.StatementCount++
		verb := statement.Verb
		r.LastVerb = &verb
		if !statement.Root {
			continue
		}
		if statement.achieved() {
			achieved = true
			if !r.Completed {
				r.Completed, r.CompletedAt = true, &now
			}
		}
		// Who passed once has passed.
		if outcome := statement.outcome(); outcome != nil && (r.Success == nil || !*r.Success) {
			success := *outcome
			r.Success = &success
		}
		if statement.Score.betterThan(r.Score) {
			r.Score = statement.Score
		}
		// Content reports the time since it was opened, again and again.
		if seconds, valid := parseDuration(statement.Duration); valid && seconds > session.Seconds {
			r.DurationSeconds = min(r.DurationSeconds+seconds-session.Seconds, maxTotalSeconds)
			session.Seconds = seconds
		}
	}
	if added > 0 {
		r.Status = r.status()
		r.UpdatedAt = now
	}
	return added, achieved
}

// session returns what is known of a session, which becomes the latest one.
func (r *Result) session(id string) *Session {
	current := Session{ID: id}
	if at := slices.IndexFunc(r.Sessions, func(s Session) bool { return s.ID == id }); at >= 0 {
		current = r.Sessions[at]
		r.Sessions = slices.Delete(r.Sessions, at, at+1)
	}
	r.Sessions = append(r.Sessions, current)
	if extra := len(r.Sessions) - maxSessions; extra > 0 {
		r.Sessions = slices.Delete(r.Sessions, 0, extra)
	}
	return &r.Sessions[len(r.Sessions)-1]
}

func (r *Result) status() string {
	switch {
	case r.Success != nil && *r.Success:
		return StatusPassed
	case r.Success != nil:
		return StatusFailed
	case r.Completed:
		return StatusCompleted
	default:
		return StatusInProgress
	}
}
