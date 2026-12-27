package workshop

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// utf8BOM makes spreadsheet programs decode UTF-8 reliably.
const utf8BOM = "\xef\xbb\xbf"

// formulaPrefixes start cells that spreadsheet apps evaluate as formulas
// (OWASP CSV injection).
const formulaPrefixes = "=+-@\t\r"

// SafeCell neutralizes spreadsheet formula injection by prefixing an apostrophe
// to cells beginning with =, +, -, @, tab, or carriage return (including after
// leading spaces).
func SafeCell(value string) string {
	if value == "" {
		return ""
	}
	if strings.ContainsRune(formulaPrefixes, rune(value[0])) {
		return "'" + value
	}
	trimmed := strings.TrimLeft(value, " ")
	if trimmed != "" && strings.ContainsRune(formulaPrefixes, rune(trimmed[0])) {
		return "'" + value
	}
	return value
}

func renderGradesCSV(report GradeReport) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString(utf8BOM)
	out := csv.NewWriter(&buf)
	header := []string{
		"Full name",
		"Email",
		"Submission title",
		"Submitted at (UTC)",
		"Reviews received",
		"Computed submission grade",
		"Override submission grade",
		"Effective submission grade",
		"Submission max score",
		"Allocations completed",
		"Allocations total",
		"Computed assessment grade",
		"Override assessment grade",
		"Effective assessment grade",
		"Assessment max score",
		"Teacher feedback",
	}
	if err := out.Write(header); err != nil {
		return nil, fmt.Errorf("workshop.renderGradesCSV: %w", err)
	}

	subMax := formatNumber(report.SubmissionMaxScore)
	assMax := formatNumber(report.AssessmentMaxScore)

	for _, row := range report.Rows {
		submittedAt := ""
		if row.SubmittedAt != nil {
			submittedAt = row.SubmittedAt.UTC().Format(time.RFC3339)
		}
		cells := []string{
			row.User.FullName,
			row.User.Email,
			row.SubmissionTitle,
			submittedAt,
			strconv.Itoa(row.ReviewsReceivedCount),
			formatOptNumber(row.ComputedSubmissionGrade),
			formatOptNumber(row.OverrideSubmissionGrade),
			formatOptNumber(row.EffectiveSubmissionGrade),
			subMax,
			strconv.Itoa(row.AllocationsCompleted),
			strconv.Itoa(row.AllocationsTotal),
			formatOptNumber(row.ComputedAssessmentGrade),
			formatOptNumber(row.OverrideAssessmentGrade),
			formatOptNumber(row.EffectiveAssessmentGrade),
			assMax,
			row.TeacherFeedback,
		}
		for i, c := range cells {
			cells[i] = SafeCell(c)
		}
		if err := out.Write(cells); err != nil {
			return nil, fmt.Errorf("workshop.renderGradesCSV: %w", err)
		}
	}
	out.Flush()
	if err := out.Error(); err != nil {
		return nil, fmt.Errorf("workshop.renderGradesCSV: %w", err)
	}
	return buf.Bytes(), nil
}

func formatNumber(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func formatOptNumber(v *float64) string {
	if v == nil {
		return ""
	}
	return formatNumber(*v)
}
