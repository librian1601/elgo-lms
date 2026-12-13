package attendance

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/google/uuid"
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

// WriteCSV writes the attendance summary matrix: Username, Full name, Email,
// one column per session (ordered by starts_at), status counts, and attendance
// percentage. Every cell goes through SafeCell.
func WriteCSV(w io.Writer, sessions []Session, students []StudentSummary, records []Record) error {
	if _, err := io.WriteString(w, utf8BOM); err != nil {
		return fmt.Errorf("attendance.WriteCSV: %w", err)
	}
	out := csv.NewWriter(w)

	header := []string{"Username", "Full name", "Email"}
	for i, s := range sessions {
		label := s.Title
		if label == "" {
			label = fmt.Sprintf("Session %d", i+1)
		}
		header = append(header, fmt.Sprintf("%s (%s)", label, s.StartsAt.UTC().Format("2006-01-02 15:04 UTC")))
	}
	header = append(header, "Present", "Late", "Excused", "Absent", "Unmarked", "Attendance rate (%)")
	if err := out.Write(safeRow(header)); err != nil {
		return fmt.Errorf("attendance.WriteCSV: %w", err)
	}

	type cellKey struct {
		userID    uuid.UUID
		sessionID uuid.UUID
	}
	statusByKey := make(map[cellKey]string, len(records))
	for _, r := range records {
		statusByKey[cellKey{userID: r.UserID, sessionID: r.SessionID}] = r.Status
	}

	for _, st := range students {
		row := []string{st.Username, st.FullName, st.Email}
		for _, s := range sessions {
			row = append(row, statusByKey[cellKey{userID: st.UserID, sessionID: s.ID}])
		}
		row = append(row,
			strconv.Itoa(st.PresentCount),
			strconv.Itoa(st.LateCount),
			strconv.Itoa(st.ExcusedCount),
			strconv.Itoa(st.AbsentCount),
			strconv.Itoa(st.UnmarkedCount),
			strconv.FormatFloat(st.AttendanceRate, 'f', 1, 64),
		)
		if err := out.Write(safeRow(row)); err != nil {
			return fmt.Errorf("attendance.WriteCSV: %w", err)
		}
	}

	out.Flush()
	if err := out.Error(); err != nil {
		return fmt.Errorf("attendance.WriteCSV: %w", err)
	}
	return nil
}

func csvBytes(sessions []Session, students []StudentSummary, records []Record) ([]byte, error) {
	var buf bytes.Buffer
	if err := WriteCSV(&buf, sessions, students, records); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
