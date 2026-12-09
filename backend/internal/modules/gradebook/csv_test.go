package gradebook

import (
	"encoding/csv"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestSafeCell(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in, want string
	}{
		{"", ""},
		{"Budi Santoso", "Budi Santoso"},
		{"85.5", "85.5"},
		{"=HYPERLINK(\"http://evil\")", "'=HYPERLINK(\"http://evil\")"},
		{"+1+1", "'+1+1"},
		{"-2+3", "'-2+3"},
		{"@SUM(A1:A2)", "'@SUM(A1:A2)"},
		{"\t=1+1", "'\t=1+1"},
		{"\r=1+1", "'\r=1+1"},
		// Only the first character matters.
		{"a=1", "a=1"},
		{" =1", " =1"},
	}
	for _, tt := range tests {
		if got := SafeCell(tt.in); got != tt.want {
			t.Errorf("SafeCell(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestWriteCSV(t *testing.T) {
	t.Parallel()
	first := uuid.MustParse("00000000-0000-7000-8000-0000000000c1")
	second := uuid.MustParse("00000000-0000-7000-8000-0000000000c2")
	categories := []Category{{ID: catA, Name: "=Tugas", Weight: 100}}
	items := []Item{
		{ID: item1, CategoryID: &catA, Title: "Essay, part 1", MaxScore: 50, Weight: 1, SourceType: SourceAssignment},
		{ID: item2, Title: "@risk", MaxScore: 100, Weight: 1, SourceType: SourceManual, IsHidden: true},
	}
	entries := map[uuid.UUID]Entry{
		item1: {RawScore: ptr(40.0), OverrideScore: ptr(42.5)},
		item2: {RawScore: ptr(10.0)},
	}
	matrix := Matrix{
		Categories: categories, Items: items,
		Students: []StudentRow{
			{
				User:    Participant{ID: first, Username: "budi", FullName: "-Budi \"Bud\" Santoso", Email: "budi@example.test"},
				Entries: entries,
				Result:  Calculate(categories, items, Scores(entries)),
			},
			{
				User:    Participant{ID: second, Username: "+sari", FullName: "Sari", Email: "sari@example.test"},
				Entries: map[uuid.UUID]Entry{},
				Result:  Calculate(categories, items, nil),
			},
		},
	}

	content, err := csvBytes(matrix)
	if err != nil {
		t.Fatalf("csvBytes: %v", err)
	}
	text := string(content)
	if !strings.HasPrefix(text, utf8BOM) {
		t.Fatalf("no byte order mark: %q", text[:min(len(text), 8)])
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(text, utf8BOM))).ReadAll()
	if err != nil {
		t.Fatalf("read back: %v\n%s", err, text)
	}
	want := [][]string{
		{"Username", "Full name", "Email", "Essay, part 1 (max 50)", "'@risk (max 100) [hidden]", "'=Tugas (%)", "Final (%)", "Letter"},
		{"budi", "'-Budi \"Bud\" Santoso", "budi@example.test", "42.5", "10", "85", "85", "A"},
		{"'+sari", "Sari", "sari@example.test", "", "", "", "", ""},
	}
	if len(rows) != len(want) {
		t.Fatalf("rows = %q, want %q", rows, want)
	}
	for i := range want {
		if strings.Join(rows[i], "|") != strings.Join(want[i], "|") {
			t.Errorf("row %d = %q, want %q", i, rows[i], want[i])
		}
	}
}
