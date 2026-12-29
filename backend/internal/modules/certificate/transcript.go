package certificate

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// TranscriptMode is how much the second page tells.
type TranscriptMode string

const (
	// TranscriptSummary prints the final grade only.
	TranscriptSummary TranscriptMode = "summary"
	// TranscriptDetailed also lists every component of the final grade.
	TranscriptDetailed TranscriptMode = "detailed"
)

// Limits of the second page.
const (
	MaxGradeBands           = 12
	MaxTranscriptTitleRunes = 120
	maxLetterRunes          = 10
	maxPredicateRunes       = 60
	maxPercent              = 100
)

// GradeBand gives a letter and a predicate to the percentages from MinScore up
// to the next higher band.
type GradeBand struct {
	MinScore  float64 `json:"min_score"`
	Letter    string  `json:"letter"`
	Predicate string  `json:"predicate"`
}

// GradeScale is ordered from the highest band to the lowest.
type GradeScale []GradeBand

// Band returns the highest band that percent reaches, and the zero GradeBand
// for a percentage below all of them.
func (s GradeScale) Band(percent float64) GradeBand {
	for _, band := range s {
		if percent >= band.MinScore {
			return band
		}
	}
	return GradeBand{}
}

// TranscriptConfig configures the second page. The JSON form is stored in
// certificate_templates.transcript_config.
type TranscriptConfig struct {
	Enabled bool           `json:"enabled"`
	Mode    TranscriptMode `json:"mode"`
	// Title is the heading of the page. Empty uses the default one.
	Title           string `json:"title"`
	ShowLetterGrade bool   `json:"show_letter_grade"`
	ShowPredicate   bool   `json:"show_predicate"`
	// ShowItemWeights applies to TranscriptDetailed.
	ShowItemWeights bool `json:"show_item_weights"`
	// GradeScale also decides the letter and the predicate on the first page,
	// even while the second page is not enabled. Empty uses the default scale.
	GradeScale GradeScale `json:"grade_scale"`
}

// defaultTranscript is the configuration of a template that stored none.
func defaultTranscript() TranscriptConfig {
	return TranscriptConfig{
		Mode: TranscriptDetailed, ShowLetterGrade: true, ShowPredicate: true, ShowItemWeights: true,
	}
}

// withScale fills in the default scale of locale where there is none.
func (c TranscriptConfig) withScale(locale string) TranscriptConfig {
	if len(c.GradeScale) == 0 {
		c.GradeScale = defaultGradeScale(locale)
	}
	return c
}

func defaultGradeScale(locale string) GradeScale {
	predicates := [...]string{"Sangat Baik", "Baik", "Cukup", "Kurang", "Sangat Kurang"}
	if locale == LocaleEN {
		predicates = [...]string{"Excellent", "Good", "Fair", "Poor", "Very Poor"}
	}
	return GradeScale{
		{MinScore: 90, Letter: "A", Predicate: predicates[0]},
		{MinScore: 80, Letter: "B", Predicate: predicates[1]},
		{MinScore: 70, Letter: "C", Predicate: predicates[2]},
		{MinScore: 60, Letter: "D", Predicate: predicates[3]},
		{MinScore: 0, Letter: "E", Predicate: predicates[4]},
	}
}

// normalizeTranscript validates in and returns the form that is stored, with
// the scale ordered. Every error is an apperr.ValidationError that names the
// offending field by its position in the input.
func normalizeTranscript(in TranscriptConfig) (TranscriptConfig, error) {
	invalid := func(field, reason string) (TranscriptConfig, error) {
		return TranscriptConfig{}, apperr.Invalid("transcript_config."+field, reason)
	}
	out := in
	if in.Mode != TranscriptSummary && in.Mode != TranscriptDetailed {
		return invalid("mode", "must be summary or detailed")
	}
	out.Title = strings.TrimSpace(in.Title)
	if utf8.RuneCountInString(out.Title) > MaxTranscriptTitleRunes || hasControl(out.Title, false) {
		return invalid("title", fmt.Sprintf("must be at most %d characters on one line", MaxTranscriptTitleRunes))
	}
	if len(in.GradeScale) > MaxGradeBands {
		return invalid("grade_scale", fmt.Sprintf("must not have more than %d bands", MaxGradeBands))
	}
	out.GradeScale = make(GradeScale, len(in.GradeScale))
	seen := make(map[float64]bool, len(in.GradeScale))
	for i, band := range in.GradeScale {
		normalized, field, reason := normalizeBand(band)
		if reason == "" && seen[normalized.MinScore] {
			field, reason = "min_score", "must be unique within the scale"
		}
		if reason != "" {
			return invalid(fmt.Sprintf("grade_scale[%d].%s", i, field), reason)
		}
		seen[normalized.MinScore] = true
		out.GradeScale[i] = normalized
	}
	slices.SortFunc(out.GradeScale, func(a, b GradeBand) int { return cmp.Compare(b.MinScore, a.MinScore) })
	return out, nil
}

// normalizeBand returns the stored form of b, or the field that is wrong and
// the reason.
func normalizeBand(b GradeBand) (normalized GradeBand, field, reason string) {
	// The negated form also refuses NaN.
	if !(b.MinScore >= 0 && b.MinScore <= maxPercent) {
		return GradeBand{}, "min_score", fmt.Sprintf("must be between 0 and %d", maxPercent)
	}
	b.MinScore = round2(b.MinScore)
	b.Letter, b.Predicate = strings.TrimSpace(b.Letter), strings.TrimSpace(b.Predicate)
	if utf8.RuneCountInString(b.Letter) > maxLetterRunes || hasControl(b.Letter, false) {
		return GradeBand{}, "letter", fmt.Sprintf("must be at most %d characters on one line", maxLetterRunes)
	}
	if utf8.RuneCountInString(b.Predicate) > maxPredicateRunes || hasControl(b.Predicate, false) {
		return GradeBand{}, "predicate", fmt.Sprintf("must be at most %d characters on one line", maxPredicateRunes)
	}
	if b.Letter == "" && b.Predicate == "" {
		return GradeBand{}, "letter", "must not be blank when the predicate is blank too"
	}
	return b, "", ""
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// ---- grades ----

// GradeItem is one component of a final grade.
type GradeItem struct {
	// Category is empty for a component without one.
	Category string `json:"category,omitempty"`
	Title    string `json:"title"`
	// Source is what was graded, such as "quiz" or "manual".
	Source string `json:"source"`
	// Weight is the share of the final grade in percent. Like Score and Percent,
	// it is nil while the component has no grade.
	Weight   *float64 `json:"weight,omitempty"`
	Score    *float64 `json:"score,omitempty"`
	MaxScore float64  `json:"max_score"`
	Percent  *float64 `json:"percent,omitempty"`
}

// GradeReport is what the gradebook knows about one student of a course.
type GradeReport struct {
	// FinalPercent is nil while there is no final grade.
	FinalPercent *float64
	Items        []GradeItem
}

// GradeSnapshot freezes the grades of a certificate at the moment it is issued,
// with the scale that they were read on. It is stored in
// certificates.grade_snapshot and printed on the document only: neither the API
// nor the public verification returns it.
type GradeSnapshot struct {
	FinalPercent *float64       `json:"final_percent,omitempty"`
	Letter       string         `json:"letter,omitempty"`
	Predicate    string         `json:"predicate,omitempty"`
	Items        []SnapshotItem `json:"items"`
	Scale        GradeScale     `json:"scale"`
}

// SnapshotItem is a GradeItem with its place on the scale.
type SnapshotItem struct {
	GradeItem
	Letter    string `json:"letter,omitempty"`
	Predicate string `json:"predicate,omitempty"`
}

// taken reports whether there is a snapshot at all.
func (g GradeSnapshot) taken() bool { return len(g.Scale) > 0 }

// newGradeSnapshot reads the grades of report on scale.
func newGradeSnapshot(report GradeReport, scale GradeScale) GradeSnapshot {
	snapshot := GradeSnapshot{
		FinalPercent: report.FinalPercent, Items: make([]SnapshotItem, len(report.Items)), Scale: scale,
	}
	if report.FinalPercent != nil {
		band := scale.Band(*report.FinalPercent)
		snapshot.Letter, snapshot.Predicate = band.Letter, band.Predicate
	}
	for i, item := range report.Items {
		snapshot.Items[i].GradeItem = item
		if item.Percent != nil {
			band := scale.Band(*item.Percent)
			snapshot.Items[i].Letter, snapshot.Items[i].Predicate = band.Letter, band.Predicate
		}
	}
	return snapshot
}

// finalGrade is the final percentage as certificates print it, or empty.
func (g GradeSnapshot) finalGrade() string {
	if g.FinalPercent == nil {
		return ""
	}
	return formatGrade(*g.FinalPercent)
}

// sampleGrades is the report of the PDF preview. Its total follows from its
// components.
func sampleGrades(locale string) GradeReport {
	type sample struct {
		category, title, source string
		weight, score, maxScore float64
	}
	samples := []sample{
		{"Kuis", "Kuis 1: Konsep Dasar", "quiz", 25, 49, 50},
		{"Tugas", "Tugas Individu: Studi Kasus", "assignment", 25, 94, 100},
		{"Ujian", "Ujian Tengah Semester", "quiz", 20, 38, 40},
		{"Ujian", "Ujian Akhir Semester", "quiz", 30, 85, 100},
	}
	if locale == LocaleEN {
		for i, names := range [][2]string{
			{"Quizzes", "Quiz 1: Core Concepts"}, {"Assignments", "Individual Assignment: Case Study"},
			{"Exams", "Midterm Exam"}, {"Exams", "Final Exam"},
		} {
			samples[i].category, samples[i].title = names[0], names[1]
		}
	}
	report := GradeReport{Items: make([]GradeItem, len(samples))}
	var final, weights float64
	for i, s := range samples {
		percent := round2(s.score / s.maxScore * maxPercent)
		report.Items[i] = GradeItem{
			Category: s.category, Title: s.title, Source: s.source,
			Weight: &s.weight, Score: &s.score, MaxScore: s.maxScore, Percent: &percent,
		}
		final += s.weight * percent
		weights += s.weight
	}
	final = round2(final / weights)
	report.FinalPercent = &final
	return report
}
