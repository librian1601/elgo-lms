package audit

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

// Export writes the selected entries as CSV, batch by batch, so that a long log
// is never in memory as a whole.
type Export struct {
	indonesian bool
	first      []Entry
	next       func(after *cursor) ([]Entry, error)
}

var (
	csvHeaderID = []string{
		"Waktu (UTC)", "Nama aktor", "Email aktor", "ID aktor", "Aksi", "Jenis sumber daya", "ID sumber daya",
		"Jenis konteks", "ID konteks", "Ringkasan", "Alamat IP", "Agen pengguna", "ID permintaan", "Detail",
	}
	csvHeaderEN = []string{
		"Time (UTC)", "Actor name", "Actor email", "Actor ID", "Action", "Resource type", "Resource ID",
		"Context type", "Context ID", "Summary", "IP address", "User agent", "Request ID", "Details",
	}
)

// Write writes the CSV with a byte order mark, by which spreadsheets recognize
// UTF-8.
func (e *Export) Write(w io.Writer) error {
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return fmt.Errorf("audit.Export.Write: %w", err)
	}
	header := csvHeaderEN
	if e.indonesian {
		header = csvHeaderID
	}
	out := csv.NewWriter(w)
	if err := out.Write(header); err != nil {
		return fmt.Errorf("audit.Export.Write: %w", err)
	}
	for batch := e.first; len(batch) > 0; {
		for _, entry := range batch {
			row, err := csvRow(entry)
			if err != nil {
				return fmt.Errorf("audit.Export.Write: %w", err)
			}
			if err = out.Write(row); err != nil {
				return fmt.Errorf("audit.Export.Write: %w", err)
			}
		}
		if out.Flush(); out.Error() != nil {
			return fmt.Errorf("audit.Export.Write: %w", out.Error())
		}
		if len(batch) < exportBatch {
			break
		}
		last := cursorOf(batch[len(batch)-1])
		following, err := e.next(&last)
		if err != nil {
			return fmt.Errorf("audit.Export.Write: %w", err)
		}
		batch = following
	}
	out.Flush()
	if err := out.Error(); err != nil {
		return fmt.Errorf("audit.Export.Write: %w", err)
	}
	return nil
}

func csvRow(entry Entry) ([]string, error) {
	details, err := json.Marshal(entry.Details)
	if err != nil {
		return nil, fmt.Errorf("details of entry %s: %w", entry.ID, err)
	}
	actorID, contextID := "", ""
	if entry.ActorID != nil {
		actorID = entry.ActorID.String()
	}
	if entry.ContextID != nil {
		contextID = entry.ContextID.String()
	}
	row := []string{
		entry.CreatedAt.UTC().Format(time.RFC3339), entry.ActorName, entry.ActorEmail, actorID, entry.Action,
		entry.ResourceType, entry.ResourceID, entry.ContextType, contextID, entry.Summary, entry.IPAddress,
		entry.UserAgent, entry.RequestID, string(details),
	}
	for i, cell := range row {
		row[i] = SafeCell(cell)
	}
	return row, nil
}

// SafeCell neutralizes a cell that a spreadsheet would run as a formula by
// putting an apostrophe in front of it.
func SafeCell(value string) string {
	if value != "" && strings.ContainsRune("=+-@\t\r", rune(value[0])) {
		return "'" + value
	}
	return value
}
