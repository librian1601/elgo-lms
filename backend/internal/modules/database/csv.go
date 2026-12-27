package database

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

// SafeCell neutralizes spreadsheet formula injection (OWASP CSV Injection).
func SafeCell(raw string) string {
	if raw == "" {
		return ""
	}
	switch raw[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + raw
	default:
		return raw
	}
}

// ExportEntriesCSV renders all database entries with dynamic columns matching
// the ordered field schema, prefixed with a UTF-8 BOM and OWASP-safe cells.
func ExportEntriesCSV(fields []Field, entries []Entry) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("\xef\xbb\xbf")

	w := csv.NewWriter(&buf)
	header := make([]string, 0, 6+len(fields))
	header = append(header,
		SafeCell("Entry ID"),
		SafeCell("Author"),
		SafeCell("Email"),
		SafeCell("Status"),
		SafeCell("Created At"),
		SafeCell("Updated At"),
	)
	for _, f := range fields {
		header = append(header, SafeCell(f.Name))
	}
	if err := w.Write(header); err != nil {
		return nil, fmt.Errorf("database.ExportEntriesCSV header: %w", err)
	}

	for _, e := range entries {
		byField := make(map[uuid.UUID]EntryValue, len(e.Values))
		for _, v := range e.Values {
			byField[v.FieldID] = v
		}
		row := make([]string, 0, 6+len(fields))
		row = append(row,
			SafeCell(e.ID.String()),
			SafeCell(e.Author.FullName),
			SafeCell(e.Author.Email),
			SafeCell(e.Status),
			SafeCell(e.CreatedAt.UTC().Format(time.RFC3339)),
			SafeCell(e.UpdatedAt.UTC().Format(time.RFC3339)),
		)
		for _, f := range fields {
			row = append(row, SafeCell(formatCSVValue(f.FieldType, byField[f.ID])))
		}
		if err := w.Write(row); err != nil {
			return nil, fmt.Errorf("database.ExportEntriesCSV row: %w", err)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("database.ExportEntriesCSV flush: %w", err)
	}
	return buf.Bytes(), nil
}

func formatCSVValue(fieldType string, v EntryValue) string {
	switch fieldType {
	case FieldText, FieldURL, FieldSelect:
		if v.ValueText != nil {
			return *v.ValueText
		}
		return ""
	case FieldTextarea:
		if v.ValueText != nil {
			return sanitize.Text(*v.ValueText)
		}
		return ""
	case FieldNumber:
		if v.ValueNumber != nil {
			return strconv.FormatFloat(*v.ValueNumber, 'f', -1, 64)
		}
		return ""
	case FieldDate:
		if v.ValueDate != nil {
			return *v.ValueDate
		}
		return ""
	case FieldMultiselect:
		return strings.Join(v.ValueOptions, "; ")
	case FieldCheckbox:
		if v.ValueBool != nil && *v.ValueBool {
			return "true"
		}
		return "false"
	case FieldFile, FieldImage:
		if v.File != nil {
			return v.File.FileName
		}
		return ""
	default:
		return ""
	}
}
