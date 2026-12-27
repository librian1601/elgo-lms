package database

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func makeTinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{R: 31, G: 78, B: 70, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func ptr[T any](v T) *T { return &v }

func TestValidateFieldInput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   FieldInput
		wantErr bool
	}{
		{
			name:  "valid text field",
			input: FieldInput{Name: "  Species  ", FieldType: FieldText, ShowInList: true},
		},
		{
			name:    "blank name rejected",
			input:   FieldInput{Name: "   ", FieldType: FieldText},
			wantErr: true,
		},
		{
			name:    "invalid field type rejected",
			input:   FieldInput{Name: "Bad", FieldType: "video"},
			wantErr: true,
		},
		{
			name:    "select without options rejected",
			input:   FieldInput{Name: "Category", FieldType: FieldSelect},
			wantErr: true,
		},
		{
			name: "select duplicate options case-insensitive rejected",
			input: FieldInput{
				Name:      "Category",
				FieldType: FieldSelect,
				Options:   []string{"Alpha", "alpha"},
			},
			wantErr: true,
		},
		{
			name: "multiselect valid unique options trimmed",
			input: FieldInput{
				Name:      "Tags",
				FieldType: FieldMultiselect,
				Options:   []string{"  Flora ", "Fauna"},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := validateFieldInput(tc.input)
			if tc.wantErr {
				if !errors.Is(err, apperr.ErrValidation) {
					t.Fatalf("got err=%v, want ErrValidation", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if got.Name != strings.TrimSpace(tc.input.Name) {
				t.Fatalf("got name=%q, want trimmed", got.Name)
			}
		})
	}
}

func TestValidateEntryValuesAllFieldTypes(t *testing.T) {
	t.Parallel()

	fText := Field{ID: uuid.New(), Name: "Title", FieldType: FieldText, Required: true}
	fArea := Field{ID: uuid.New(), Name: "Notes", FieldType: FieldTextarea, Required: true}
	fNum := Field{ID: uuid.New(), Name: "Score", FieldType: FieldNumber, Required: true}
	fDate := Field{ID: uuid.New(), Name: "Observed", FieldType: FieldDate, Required: true}
	fURL := Field{ID: uuid.New(), Name: "Source", FieldType: FieldURL, Required: true}
	fSel := Field{ID: uuid.New(), Name: "Region", FieldType: FieldSelect, Required: true, Options: []string{"North", "South"}}
	fMulti := Field{ID: uuid.New(), Name: "Traits", FieldType: FieldMultiselect, Required: true, Options: []string{"Rare", "Endemic", "Alpine"}}
	fCheck := Field{ID: uuid.New(), Name: "Verified", FieldType: FieldCheckbox, Required: true}
	fFile := Field{ID: uuid.New(), Name: "Report", FieldType: FieldFile, Required: true}
	fImg := Field{ID: uuid.New(), Name: "Photo", FieldType: FieldImage, Required: true}

	fields := []Field{fText, fArea, fNum, fDate, fURL, fSel, fMulti, fCheck, fFile, fImg}
	validPNG := makeTinyPNG(t)

	validInput := EntryInput{
		Values: []EntryValueInput{
			{FieldID: fText.ID, ValueText: ptr("Edelweiss")},
			{FieldID: fArea.ID, ValueText: ptr(`<p>Found at <strong>2900m</strong></p><script>alert(1)</script>`)},
			{FieldID: fNum.ID, ValueNumber: ptr(2900.12345)},
			{FieldID: fDate.ID, ValueDate: ptr("2026-08-17")},
			{FieldID: fURL.ID, ValueText: ptr("https://example.edu/specimens/1")},
			{FieldID: fSel.ID, ValueText: ptr("North")},
			{FieldID: fMulti.ID, ValueOptions: []string{"Rare", "Alpine", "Rare"}},
			{FieldID: fCheck.ID, ValueBool: ptr(true)},
		},
		Files: map[uuid.UUID]UploadedFile{
			fFile.ID: {FieldID: fFile.ID, FileName: "notes.pdf", ContentType: "application/pdf", Data: []byte("%PDF-1.7 test")},
			fImg.ID:  {FieldID: fImg.ID, FileName: "flower.png", ContentType: "image/png", Data: validPNG},
		},
	}

	got, err := validateEntryValues(fields, validInput, nil, 1024*1024, 1024*1024)
	if err != nil {
		t.Fatalf("valid entry failed: %v", err)
	}
	if len(got) != len(fields) {
		t.Fatalf("got %d values, want %d", len(got), len(fields))
	}
	if strings.Contains(*got[1].ValueText, "<script>") {
		t.Fatalf("textarea was not sanitized: %q", *got[1].ValueText)
	}
	if *got[2].ValueNumber != 2900.1235 {
		t.Fatalf("number rounding mismatch: got %v, want 2900.1235", *got[2].ValueNumber)
	}
	if len(got[6].ValueOptions) != 2 {
		t.Fatalf("multiselect should deduplicate options, got %v", got[6].ValueOptions)
	}
	if got[9].Upload == nil || got[9].Upload.ContentType != "image/png" {
		t.Fatalf("image upload not validated cleanly: %+v", got[9].Upload)
	}

	// Security rejections: javascript: URL, SVG as image, file over course limit, invalid option
	t.Run("rejects javascript URL", func(t *testing.T) {
		t.Parallel()
		_, uErr := validateEntryValues([]Field{fURL}, EntryInput{
			Values: []EntryValueInput{{FieldID: fURL.ID, ValueText: ptr("javascript:alert(1)")}},
		}, nil, 1024, 1024)
		if !errors.Is(uErr, apperr.ErrValidation) {
			t.Fatalf("want validation error for javascript: URL, got %v", uErr)
		}
	})

	t.Run("rejects data URL", func(t *testing.T) {
		t.Parallel()
		_, uErr := validateEntryValues([]Field{fURL}, EntryInput{
			Values: []EntryValueInput{{FieldID: fURL.ID, ValueText: ptr("data:text/html,<script>x</script>")}},
		}, nil, 1024, 1024)
		if !errors.Is(uErr, apperr.ErrValidation) {
			t.Fatalf("want validation error for data: URL, got %v", uErr)
		}
	})

	t.Run("rejects SVG upload on image field", func(t *testing.T) {
		t.Parallel()
		svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
		_, imgErr := validateEntryValues([]Field{fImg}, EntryInput{
			Files: map[uuid.UUID]UploadedFile{
				fImg.ID: {FieldID: fImg.ID, FileName: "evil.svg", ContentType: "image/svg+xml", Data: svg},
			},
		}, nil, 1024*1024, 1024*1024)
		if !errors.Is(imgErr, apperr.ErrValidation) {
			t.Fatalf("want validation error for SVG image, got %v", imgErr)
		}
	})

	t.Run("rejects file exceeding maxUploadBytes", func(t *testing.T) {
		t.Parallel()
		_, fErr := validateEntryValues([]Field{fFile}, EntryInput{
			Files: map[uuid.UUID]UploadedFile{
				fFile.ID: {FieldID: fFile.ID, FileName: "big.bin", Data: make([]byte, 512)},
			},
		}, nil, 256, 256)
		if !errors.Is(fErr, apperr.ErrValidation) {
			t.Fatalf("want validation error for oversize file, got %v", fErr)
		}
	})

	t.Run("rejects unknown select option", func(t *testing.T) {
		t.Parallel()
		_, sErr := validateEntryValues([]Field{fSel}, EntryInput{
			Values: []EntryValueInput{{FieldID: fSel.ID, ValueText: ptr("East")}},
		}, nil, 1024, 1024)
		if !errors.Is(sErr, apperr.ErrValidation) {
			t.Fatalf("want validation error for unknown select option, got %v", sErr)
		}
	})
}

func TestExportEntriesCSVFormulaSafe(t *testing.T) {
	t.Parallel()

	f1 := Field{ID: uuid.New(), Name: "=FormulaCol", FieldType: FieldText}
	f2 := Field{ID: uuid.New(), Name: "Notes", FieldType: FieldTextarea}
	f3 := Field{ID: uuid.New(), Name: "Tags", FieldType: FieldMultiselect}

	now := time.Date(2026, 12, 27, 8, 0, 0, 0, time.UTC)
	entries := []Entry{
		{
			ID:        uuid.New(),
			Author:    Person{FullName: "+cmd|'/C calc'!A0", Email: "student@example.edu"},
			Status:    StatusApproved,
			CreatedAt: now,
			UpdatedAt: now,
			Values: []EntryValue{
				{FieldID: f1.ID, FieldType: FieldText, ValueText: ptr("@SUM(A1:A2)")},
				{FieldID: f2.ID, FieldType: FieldTextarea, ValueText: ptr("<p>-2+3</p>")},
				{FieldID: f3.ID, FieldType: FieldMultiselect, ValueOptions: []string{"Alpha", "Beta"}},
			},
		},
	}

	raw, err := ExportEntriesCSV([]Field{f1, f2, f3}, entries)
	if err != nil {
		t.Fatalf("ExportEntriesCSV: %v", err)
	}
	if !bytes.HasPrefix(raw, []byte("\xef\xbb\xbf")) {
		t.Fatalf("missing UTF-8 BOM")
	}
	csvStr := string(raw[3:])
	for _, want := range []string{"'=FormulaCol", "'+cmd", "'@SUM(A1:A2)", "'-2+3", "Alpha; Beta"} {
		if !strings.Contains(csvStr, want) {
			t.Fatalf("expected %q in CSV output:\n%s", want, csvStr)
		}
	}
}
