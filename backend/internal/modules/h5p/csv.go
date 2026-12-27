package h5p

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

// renderCSV writes one row per participant as a UTF-8 BOM CSV with formula-safe
// cells.
func renderCSV(rows []ResultRow) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString(utf8BOM)
	out := csv.NewWriter(&buf)
	if err := out.Write([]string{
		"Full name", "Email", "Status", "Completed", "Success", "Raw score", "Lowest raw score", "Highest raw score",
		"Scaled score", "Study time (seconds)", "Interactions", "Last action", "First interaction at (UTC)",
		"Completed at (UTC)", "Last updated at (UTC)",
	}); err != nil {
		return nil, fmt.Errorf("h5p.renderCSV: %w", err)
	}
	for _, row := range rows {
		result := row.Result
		success := ""
		if result.Success != nil {
			success = strconv.FormatBool(*result.Success)
		}
		cells := []string{
			row.Participant.FullName, row.Participant.Email, result.Status, strconv.FormatBool(result.Completed), success,
			decimal(result.Score.Raw), decimal(result.Score.Min), decimal(result.Score.Max), decimal(result.Score.Scaled),
			strconv.Itoa(int(result.DurationSeconds)), strconv.Itoa(int(result.StatementCount)), valueOr(result.LastVerb, ""),
			moment(&result.FirstInteractedAt), moment(result.CompletedAt), moment(&result.UpdatedAt),
		}
		for i, cell := range cells {
			cells[i] = SafeCell(cell)
		}
		if err := out.Write(cells); err != nil {
			return nil, fmt.Errorf("h5p.renderCSV: %w", err)
		}
	}
	out.Flush()
	if err := out.Error(); err != nil {
		return nil, fmt.Errorf("h5p.renderCSV: %w", err)
	}
	return buf.Bytes(), nil
}

func decimal(v *float64) string {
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
