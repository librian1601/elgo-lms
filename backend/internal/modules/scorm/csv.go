package scorm

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// utf8BOM makes spreadsheet programs read the file as UTF-8.
const utf8BOM = "\xef\xbb\xbf"

// formulaPrefixes start cells that spreadsheet programs run as formulas
// (OWASP CSV injection).
const formulaPrefixes = "=+-@\t\r"

// SafeCell neutralizes a cell that a spreadsheet would interpret as a formula
// by prefixing an apostrophe.
func SafeCell(value string) string {
	if value != "" && strings.ContainsRune(formulaPrefixes, rune(value[0])) {
		return "'" + value
	}
	return value
}

// renderCSV writes one row per attempt as a UTF-8 BOM CSV with formula-safe
// cells.
func renderCSV(settings Settings, rows []AttemptRow) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString(utf8BOM)
	out := csv.NewWriter(&buf)
	if err := out.Write([]string{
		"Full name", "Email", "Attempt", "Status", "Completion", "Success", "Score", "Maximum score",
		"Raw score", "Lowest raw score", "Highest raw score", "Scaled score", "Study time", "Study time (seconds)",
		"Started at (UTC)", "Last accessed at (UTC)", "Completed at (UTC)", "Final grade (" + settings.GradingMethod + ")",
	}); err != nil {
		return nil, fmt.Errorf("scorm.renderCSV: %w", err)
	}
	for _, row := range rows {
		attempt := row.Attempt
		cells := []string{
			row.Participant.FullName, row.Participant.Email, strconv.Itoa(int(attempt.Number)), attempt.Status,
			attempt.Completion, settings.success(attempt), number(attempt.Score), number(&settings.MaxScore),
			number(attempt.Raw), number(attempt.Min), number(attempt.Max), number(attempt.Scaled),
			formatClock(attempt.TotalTimeSeconds), strconv.Itoa(int(attempt.TotalTimeSeconds)),
			moment(&attempt.StartedAt), moment(&attempt.LastAccessedAt), moment(attempt.CompletedAt), number(row.FinalScore),
		}
		for i, cell := range cells {
			cells[i] = SafeCell(cell)
		}
		if err := out.Write(cells); err != nil {
			return nil, fmt.Errorf("scorm.renderCSV: %w", err)
		}
	}
	out.Flush()
	if err := out.Error(); err != nil {
		return nil, fmt.Errorf("scorm.renderCSV: %w", err)
	}
	return buf.Bytes(), nil
}

func number(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}

func moment(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
