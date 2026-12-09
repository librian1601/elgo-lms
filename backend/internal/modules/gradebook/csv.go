package gradebook

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// utf8BOM makes spreadsheet programs read the file as UTF-8.
const utf8BOM = "\xef\xbb\xbf"

// formulaPrefixes start the cells that spreadsheet programs run as formulas
// (OWASP CSV injection). Tab and carriage return are among them because some
// programs strip them before looking.
const formulaPrefixes = "=+-@\t\r"

// SafeCell neutralizes a cell that a spreadsheet would run as a formula by
// prefixing it with an apostrophe, which shows the text as it was written.
func SafeCell(value string) string {
	if value != "" && strings.ContainsRune(formulaPrefixes, rune(value[0])) {
		return "'" + value
	}
	return value
}

// formatNumber writes a score or percentage with at most two decimals.
func formatNumber(v float64) string {
	return strconv.FormatFloat(round2(v), 'f', -1, 64)
}

// WriteCSV writes the matrix: a header, then one row per student with the
// effective score of every item, the percentage of every category, the final
// percentage and its letter. Empty cells have no grade. Every cell goes
// through SafeCell.
func WriteCSV(w io.Writer, matrix Matrix) error {
	if _, err := io.WriteString(w, utf8BOM); err != nil {
		return fmt.Errorf("gradebook.WriteCSV: %w", err)
	}
	out := csv.NewWriter(w)

	header := []string{"Username", "Full name", "Email"}
	for _, item := range matrix.Items {
		title := fmt.Sprintf("%s (max %s)", item.Title, formatNumber(item.MaxScore))
		if item.IsHidden {
			title += " [hidden]"
		}
		header = append(header, title)
	}
	for _, category := range matrix.Categories {
		header = append(header, category.Name+" (%)")
	}
	header = append(header, "Final (%)", "Letter")
	if err := out.Write(safeRow(header)); err != nil {
		return fmt.Errorf("gradebook.WriteCSV: %w", err)
	}

	for _, student := range matrix.Students {
		row := []string{student.User.Username, student.User.FullName, student.User.Email}
		for _, item := range matrix.Items {
			cell := ""
			if score := student.Entries[item.ID].Score(); score != nil {
				cell = formatNumber(*score)
			}
			row = append(row, cell)
		}
		for _, category := range matrix.Categories {
			cell := ""
			if percent := student.Result.Categories[category.ID].Percent; percent != nil {
				cell = formatNumber(*percent)
			}
			row = append(row, cell)
		}
		final := ""
		if student.Result.FinalPercentage != nil {
			final = formatNumber(*student.Result.FinalPercentage)
		}
		row = append(row, final, student.Result.Letter)
		if err := out.Write(safeRow(row)); err != nil {
			return fmt.Errorf("gradebook.WriteCSV: %w", err)
		}
	}

	out.Flush()
	if err := out.Error(); err != nil {
		return fmt.Errorf("gradebook.WriteCSV: %w", err)
	}
	return nil
}

func safeRow(cells []string) []string {
	for i, cell := range cells {
		cells[i] = SafeCell(cell)
	}
	return cells
}

// csvBytes renders the matrix in memory.
func csvBytes(matrix Matrix) ([]byte, error) {
	var buf bytes.Buffer
	if err := WriteCSV(&buf, matrix); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
