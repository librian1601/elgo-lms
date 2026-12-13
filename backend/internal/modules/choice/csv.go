package choice

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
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

func safeRow(cells []string) []string {
	for i, cell := range cells {
		cells[i] = SafeCell(cell)
	}
	return cells
}

// WriteCSV writes the choice responses as a UTF-8 BOM CSV with formula-safe
// cells. Each row is one participant selection ordered by option position and
// response time.
func WriteCSV(w io.Writer, options []OptionView) error {
	if _, err := io.WriteString(w, utf8BOM); err != nil {
		return fmt.Errorf("choice.WriteCSV: %w", err)
	}
	out := csv.NewWriter(w)
	if err := out.Write(safeRow([]string{"Option", "Full name", "Email", "Responded at (UTC)"})); err != nil {
		return fmt.Errorf("choice.WriteCSV: %w", err)
	}
	for _, opt := range options {
		for _, r := range opt.Respondents {
			row := []string{
				opt.Label,
				r.FullName,
				r.Email,
				r.RespondedAt.UTC().Format(time.RFC3339),
			}
			if err := out.Write(safeRow(row)); err != nil {
				return fmt.Errorf("choice.WriteCSV: %w", err)
			}
		}
	}
	out.Flush()
	if err := out.Error(); err != nil {
		return fmt.Errorf("choice.WriteCSV: %w", err)
	}
	return nil
}

func csvBytes(options []OptionView) ([]byte, error) {
	var buf bytes.Buffer
	if err := WriteCSV(&buf, options); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
