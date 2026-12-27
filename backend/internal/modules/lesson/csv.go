package lesson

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
		"Full name", "Email", "Attempt", "Status", "Started at (UTC)", "Completed at (UTC)", "Steps",
		"Points earned", "Points possible", "Score", "Maximum score", "Final grade (" + settings.GradingMethod + ")",
	}); err != nil {
		return nil, fmt.Errorf("lesson.renderCSV: %w", err)
	}
	for _, row := range rows {
		attempt := row.Attempt
		completedAt, score := "", ""
		if attempt.Status == StatusCompleted && attempt.CompletedAt != nil {
			completedAt, score = attempt.CompletedAt.UTC().Format(time.RFC3339), number(attempt.Score)
		}
		final := ""
		if row.FinalScore != nil {
			final = number(*row.FinalScore)
		}
		cells := []string{
			row.Participant.FullName, row.Participant.Email, strconv.Itoa(int(attempt.Number)), attempt.Status,
			attempt.StartedAt.UTC().Format(time.RFC3339), completedAt, strconv.Itoa(int(attempt.StepCount)),
			number(attempt.EarnedPoints), number(attempt.MaxPoints), score, number(settings.MaxScore), final,
		}
		for i, cell := range cells {
			cells[i] = SafeCell(cell)
		}
		if err := out.Write(cells); err != nil {
			return nil, fmt.Errorf("lesson.renderCSV: %w", err)
		}
	}
	out.Flush()
	if err := out.Error(); err != nil {
		return nil, fmt.Errorf("lesson.renderCSV: %w", err)
	}
	return buf.Bytes(), nil
}

func number(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}
