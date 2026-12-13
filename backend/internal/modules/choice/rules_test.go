package choice

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCanSeeResultsPolicy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		policy      string
		manage      bool
		hasAnswered bool
		closed      bool
		want        bool
	}{
		{"manager always sees even never", ShowResultsNever, true, false, false, true},
		{"never hides from answered student", ShowResultsNever, false, true, true, false},
		{"after_answer hides before voting", ShowResultsAfterAnswer, false, false, false, false},
		{"after_answer reveals after voting", ShowResultsAfterAnswer, false, true, false, true},
		{"after_close hides while open", ShowResultsAfterClose, false, true, false, false},
		{"after_close reveals after closing", ShowResultsAfterClose, false, false, true, true},
		{"always reveals before voting", ShowResultsAlways, false, false, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := canSeeResults(tt.policy, tt.manage, tt.hasAnswered, tt.closed); got != tt.want {
				t.Errorf("canSeeResults(%q, manage=%v, answered=%v, closed=%v) = %v, want %v",
					tt.policy, tt.manage, tt.hasAnswered, tt.closed, got, tt.want)
			}
		})
	}
}

func TestValidateWindowAndOptions(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	later := now.Add(time.Hour)

	if err := validateWindow(&now, &later); err != nil {
		t.Errorf("valid window failed: %v", err)
	}
	if err := validateWindow(&later, &now); err == nil {
		t.Error("close_at before open_at accepted")
	}
	if err := validateWindow(&now, &now); err == nil {
		t.Error("equal open_at and close_at accepted")
	}

	if _, err := validateNewOptions([]OptionInput{{Label: "Only one"}}); err == nil {
		t.Error("single option accepted")
	}
	zero := int32(0)
	if _, err := validateNewOptions([]OptionInput{{Label: "A", MaxAnswers: &zero}, {Label: "B"}}); err == nil {
		t.Error("zero max_answers accepted")
	}
	if err := validateSelectedOptionIDs([]uuid.UUID{}); err == nil {
		t.Error("empty option_ids accepted")
	}
	dup := uuid.New()
	if err := validateSelectedOptionIDs([]uuid.UUID{dup, dup}); err == nil {
		t.Error("duplicate option_ids accepted")
	}
}

func TestSafeCellAndCSVFormulaEscaping(t *testing.T) {
	t.Parallel()

	for _, payload := range []string{"=CMD|' /C calc'!A0", "+1+1", "-2+3", "@SUM(A1:A2)", "\t=1", "\r=1"} {
		if got := SafeCell(payload); !strings.HasPrefix(got, "'") {
			t.Errorf("SafeCell(%q) = %q, want leading apostrophe", payload, got)
		}
	}
	if got := SafeCell("Normal Option"); got != "Normal Option" {
		t.Errorf("SafeCell(Normal Option) = %q", got)
	}

	var buf bytes.Buffer
	opts := []OptionView{{
		Option: Option{Label: "=HYPERLINK(\"http://evil\")"},
		Respondents: []RespondentView{{
			UserID:      uuid.New(),
			FullName:    "+Student",
			Email:       "@example.test",
			RespondedAt: time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC),
		}},
	}}
	if err := WriteCSV(&buf, opts); err != nil {
		t.Fatalf("WriteCSV: %v", err)
	}
	out := buf.String()
	if !strings.HasPrefix(out, utf8BOM) {
		t.Error("missing UTF-8 BOM")
	}
	for _, want := range []string{"'=HYPERLINK", "'+Student", "'@example.test"} {
		if !strings.Contains(out, want) {
			t.Errorf("CSV missing escaped %q:\n%s", want, out)
		}
	}
}
