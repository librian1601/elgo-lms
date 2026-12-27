package scorm

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imsmanifest"
)

// Limits on the data model, in bytes and elements. runtime.js applies the same,
// so that the content learns of a refused value from its own call.
const (
	maxSuspendData = 64 << 10
	maxValueBytes  = 4 << 10
	maxKeyBytes    = 255
	maxCommitKeys  = 1000
	// maxEntries bounds what one SCO keeps in an attempt.
	maxEntries = 5000

	// maxTotalSeconds is the longest time SCORM 1.2 can write, 9999 hours.
	maxTotalSeconds = 9999 * 3600
	maxScoreValue   = 1e9
)

// model names the elements that the application itself works with, in the
// spelling of one version. What a version does not have is empty.
type model struct {
	// status is the only status of SCORM 1.2.
	status      string
	completion  string
	success     string
	progress    string
	raw         string
	min         string
	max         string
	scaled      string
	sessionTime string
	totalTime   string
	exit        string
	suspend     string
	// writable elements and prefixes of elements an SCO may set.
	writable []string
	prefixes []string
}

var model12 = model{
	status: "cmi.core.lesson_status", raw: "cmi.core.score.raw", min: "cmi.core.score.min", max: "cmi.core.score.max",
	sessionTime: "cmi.core.session_time", totalTime: "cmi.core.total_time", exit: "cmi.core.exit", suspend: "cmi.suspend_data",
	writable: []string{
		"cmi.core.lesson_location", "cmi.core.lesson_status", "cmi.core.exit", "cmi.core.session_time",
		"cmi.core.score.raw", "cmi.core.score.min", "cmi.core.score.max", "cmi.suspend_data", "cmi.comments",
	},
	prefixes: []string{"cmi.objectives.", "cmi.interactions.", "cmi.student_preference."},
}

var model2004 = model{
	completion: "cmi.completion_status", success: "cmi.success_status", progress: "cmi.progress_measure",
	raw: "cmi.score.raw", min: "cmi.score.min", max: "cmi.score.max", scaled: "cmi.score.scaled",
	sessionTime: "cmi.session_time", totalTime: "cmi.total_time", exit: "cmi.exit", suspend: "cmi.suspend_data",
	writable: []string{
		"cmi.completion_status", "cmi.success_status", "cmi.progress_measure", "cmi.score.raw", "cmi.score.min",
		"cmi.score.max", "cmi.score.scaled", "cmi.session_time", "cmi.location", "cmi.exit", "cmi.suspend_data",
	},
	prefixes: []string{"cmi.objectives.", "cmi.interactions.", "cmi.comments_from_learner.", "cmi.learner_preference."},
}

func modelOf(version string) model {
	if version == Version12 {
		return model12
	}
	return model2004
}

// stateKeys are the elements that readState and settle need.
func (m model) stateKeys() []string {
	keys := []string{m.status, m.completion, m.success, m.progress, m.raw, m.min, m.max, m.scaled, m.sessionTime, m.totalTime, m.exit}
	return slices.DeleteFunc(keys, func(key string) bool { return key == "" })
}

var (
	cmiKey     = regexp.MustCompile(`^cmi(\.[a-z][a-z_]*|\.(0|[1-9][0-9]{0,4}))+$`)
	decimal    = regexp.MustCompile(`^-?([0-9]+(\.[0-9]*)?|\.[0-9]+)$`)
	timespan12 = regexp.MustCompile(`^([0-9]{1,4}):([0-9]{1,2}):([0-9]{1,2}(?:\.[0-9]{1,9})?)$`)
	duration   = regexp.MustCompile(`^P(?:([0-9]{1,9})Y)?(?:([0-9]{1,9})M)?(?:([0-9]{1,9})D)?` +
		`(T(?:([0-9]{1,9})H)?(?:([0-9]{1,9})M)?(?:([0-9]{1,9}(?:\.[0-9]{1,9})?)S)?)?$`)
)

// checkValues validates what an SCO wants to save. The keys come from the
// content, so a message only repeats one that has the form of an element.
func checkValues(version string, values map[string]string) error {
	if len(values) > maxCommitKeys {
		return apperr.Invalid("values", fmt.Sprintf("must not have more than %d elements", maxCommitKeys))
	}
	m := modelOf(version)
	for key, value := range values {
		if len(key) > maxKeyBytes || !cmiKey.MatchString(key) {
			return apperr.Invalid("values", "has an element that is not part of the data model")
		}
		if !slices.Contains(m.writable, key) &&
			!slices.ContainsFunc(m.prefixes, func(prefix string) bool { return strings.HasPrefix(key, prefix) }) {
			return apperr.Invalid("values", key+" cannot be set in SCORM "+version)
		}
		limit := maxValueBytes
		if key == m.suspend {
			limit = maxSuspendData
		}
		switch {
		case len(value) > limit:
			return apperr.Invalid("values", fmt.Sprintf("%s must not be longer than %d bytes", key, limit))
		case !utf8.ValidString(value) || strings.ContainsRune(value, 0):
			return apperr.Invalid("values", key+" contains invalid characters")
		case !m.accepts(key, value):
			return apperr.Invalid("values", key+" has an invalid value")
		}
	}
	return nil
}

// accepts checks the elements that decide about statuses, grades and times. The
// others are only handed back to the content.
func (m model) accepts(key, value string) bool {
	switch key {
	case m.status:
		return oneOf(value, "passed", "completed", "failed", "incomplete", "browsed", "not attempted")
	case m.completion:
		return oneOf(value, CompletionCompleted, CompletionIncomplete, CompletionNotAttempted, CompletionUnknown)
	case m.success:
		return oneOf(value, SuccessPassed, SuccessFailed, SuccessUnknown)
	case m.exit:
		return oneOf(value, "", "time-out", "suspend", "logout") || value == "normal" && m.status == ""
	case m.scaled:
		return between(value, -1, 1)
	case m.progress:
		return between(value, 0, 1)
	case m.raw, m.min, m.max:
		// SCORM 1.2 allows a blank score.
		return between(value, -maxScoreValue, maxScoreValue) || value == "" && m.status != ""
	case m.sessionTime:
		_, ok := m.parseTime(value)
		return ok
	}
	return true
}

func oneOf(value string, allowed ...string) bool { return slices.Contains(allowed, value) }

func between(value string, lowest, highest float64) bool {
	n := parseNumber(value)
	return n != nil && *n >= lowest && *n <= highest
}

func parseNumber(value string) *float64 {
	if len(value) > 40 || !decimal.MatchString(value) {
		return nil
	}
	n, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return nil
	}
	return &n
}

// parseTime reads a session or total time in seconds. A year counts as 365 days
// and a month as 30.
func (m model) parseTime(value string) (seconds float64, ok bool) {
	var parts []string
	var weights []float64
	if m.status != "" {
		if parts = timespan12.FindStringSubmatch(value); parts == nil {
			return 0, false
		}
		parts, weights = parts[1:], []float64{3600, 60, 1}
	} else {
		if parts = duration.FindStringSubmatch(value); parts == nil || strings.HasSuffix(value, "P") || strings.HasSuffix(value, "T") {
			return 0, false
		}
		parts, weights = parts[1:], []float64{365 * 86400, 30 * 86400, 86400, 0, 3600, 60, 1}
	}
	for i, part := range parts {
		if part == "" || weights[i] == 0 {
			continue
		}
		n, err := strconv.ParseFloat(part, 64)
		if err != nil {
			return 0, false
		}
		seconds += n * weights[i]
	}
	return math.Min(seconds, maxTotalSeconds), true
}

func (m model) formatTime(seconds int32) string {
	hours, minutes, rest := seconds/3600, seconds/60%60, seconds%60
	if m.status != "" {
		return fmt.Sprintf("%02d:%02d:%02d", hours, minutes, rest)
	}
	return fmt.Sprintf("PT%dH%dM%dS", hours, minutes, rest)
}

// addTime moves the reported session time of an SCO to its total, and returns
// the seconds. Without a session time there is nothing to do.
func (m model) addTime(entries map[string]string) int32 {
	session, reported := m.parseTime(entries[m.sessionTime])
	if !reported {
		return 0
	}
	total, _ := m.parseTime(entries[m.totalTime])
	added := int32(math.Round(session))
	entries[m.totalTime] = m.formatTime(int32(math.Min(math.Round(total)+float64(added), maxTotalSeconds)))
	delete(entries, m.sessionTime)
	return added
}

// settle decides the status that an SCO left open when its session ended. An
// SCO that ends its session without ever reporting a status is completed, by
// the definition of SCORM, unless it wants to be resumed.
func (m model) settle(sco imsmanifest.SCO, entries map[string]string, bySCO bool) {
	open := CompletionIncomplete
	if bySCO && entries[m.exit] != "suspend" {
		open = CompletionCompleted
	}
	if m.status == "" {
		if status := entries[m.completion]; oneOf(status, "", CompletionUnknown, CompletionNotAttempted) {
			entries[m.completion] = open
		}
		return
	}
	if oneOf(entries[m.status], "", "not attempted") {
		entries[m.status] = open
	}
	// SCORM 1.2 leaves the comparison with the mastery score to the LMS.
	raw := parseNumber(entries[m.raw])
	if entries[m.status] == "completed" && sco.MasteryScore != nil && raw != nil {
		entries[m.status] = SuccessFailed
		if *raw >= *sco.MasteryScore {
			entries[m.status] = SuccessPassed
		}
	}
}

// readState turns the entries of an SCO into its state, with the score on the
// scale of maxScore.
func (m model) readState(item imsmanifest.SCORMItem, entries map[string]string, maxScore float64) SCOState {
	state := SCOState{
		SCOID: item.ID, Completion: CompletionNotAttempted, Success: SuccessUnknown,
		Raw: parseNumber(entries[m.raw]), Min: parseNumber(entries[m.min]), Max: parseNumber(entries[m.max]),
	}
	if m.status != "" {
		switch entries[m.status] {
		case "passed":
			state.Completion, state.Success = CompletionCompleted, SuccessPassed
		case "completed":
			state.Completion = CompletionCompleted
		case "failed":
			// Neither passed nor completed, but over: see SCOState.finished.
			state.Completion, state.Success = CompletionIncomplete, SuccessFailed
		case "incomplete", "browsed":
			state.Completion = CompletionIncomplete
		}
		state.Score = normalize(state, maxScore)
		return state
	}

	state.Scaled = parseNumber(entries[m.scaled])
	if completion := entries[m.completion]; completion != "" {
		state.Completion = completion
	}
	if success := entries[m.success]; success != "" {
		state.Success = success
	}
	// With a threshold in the manifest the LMS decides, not the SCO.
	if item.SCO != nil {
		if progress := parseNumber(entries[m.progress]); item.SCO.CompletionThreshold != nil && progress != nil {
			state.Completion = CompletionIncomplete
			if *progress >= *item.SCO.CompletionThreshold {
				state.Completion = CompletionCompleted
			}
		}
		if item.SCO.PassingScore != nil && state.Scaled != nil {
			switch {
			case *state.Scaled >= *item.SCO.PassingScore:
				state.Success = SuccessPassed
			case state.Completion == CompletionCompleted || state.Success == SuccessFailed:
				state.Success = SuccessFailed
			default:
				// A score that is still growing has not failed yet.
				state.Success = SuccessUnknown
			}
		}
	}
	state.Score = normalize(state, maxScore)
	return state
}

// normalize puts a reported score on the scale from 0 to maxScore: by the
// scaled score if there is one, else by the range from min (or 0) to max, else
// the raw score as it is.
func normalize(state SCOState, maxScore float64) *float64 {
	var score float64
	lowest := 0.0
	if state.Min != nil {
		lowest = *state.Min
	}
	switch {
	case state.Scaled != nil:
		score = *state.Scaled * maxScore
	case state.Raw == nil:
		return nil
	case state.Max != nil && *state.Max > lowest:
		score = (*state.Raw - lowest) / (*state.Max - lowest) * maxScore
	default:
		score = *state.Raw
	}
	score = math.Round(min(max(score, 0), maxScore)*10000) / 10000
	return &score
}

// initialValues is the data model that an SCO finds when it is launched.
func initialValues(version string, item imsmanifest.SCORMItem, learner Person, mode string, entries map[string]string) map[string]string {
	m := modelOf(version)
	credit := "credit"
	if mode == ModeBrowse {
		credit = "no-credit"
	}
	// A session that was cut off is taken up again like a suspended one.
	entry := ""
	if exit, ended := entries[m.exit]; len(entries) == 0 {
		entry = "ab-initio"
	} else if !ended || exit == "suspend" {
		entry = "resume"
	}
	total := entries[m.totalTime]
	if total == "" {
		total = m.formatTime(0)
	}

	values := make(map[string]string, len(entries)+12)
	for key, value := range entries {
		values[key] = value
	}
	delete(values, m.sessionTime)
	delete(values, m.exit)
	values[m.totalTime] = total
	sco := imsmanifest.SCO{}
	if item.SCO != nil {
		sco = *item.SCO
	}
	setNumber := func(key string, value *float64) {
		if value != nil {
			values[key] = strconv.FormatFloat(*value, 'f', -1, 64)
		}
	}
	setText := func(key, value string) {
		if value != "" {
			values[key] = value
		}
	}
	setText("cmi.launch_data", sco.LaunchData)
	if version == Version12 {
		values["cmi.core.student_id"] = learner.ID.String()
		values["cmi.core.student_name"] = learner.FullName
		values["cmi.core.credit"] = credit
		values["cmi.core.entry"] = entry
		values["cmi.core.lesson_mode"] = mode
		setNumber("cmi.student_data.mastery_score", sco.MasteryScore)
		setText("cmi.student_data.max_time_allowed", sco.MaxTimeAllowed)
		setText("cmi.student_data.time_limit_action", sco.TimeLimitAction)
		return values
	}
	values["cmi.learner_id"] = learner.ID.String()
	values["cmi.learner_name"] = learner.FullName
	values["cmi.credit"] = credit
	values["cmi.entry"] = entry
	values["cmi.mode"] = mode
	values["cmi.time_limit_action"] = "continue,no message"
	setNumber("cmi.scaled_passing_score", sco.PassingScore)
	setNumber("cmi.completion_threshold", sco.CompletionThreshold)
	setText("cmi.max_time_allowed", sco.MaxTimeAllowed)
	setText("cmi.time_limit_action", sco.TimeLimitAction)
	return values
}

// formatClock writes a study time for people, as in 1:05:09.
func formatClock(seconds int32) string {
	d := time.Duration(seconds) * time.Second
	return fmt.Sprintf("%d:%02d:%02d", int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60)
}
