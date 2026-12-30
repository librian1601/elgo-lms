package certificate

import (
	"bytes"
	"compress/zlib"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func ptr[T any](v T) *T { return &v }

func TestGradeScaleBand(t *testing.T) {
	t.Parallel()
	scale := defaultGradeScale(LocaleID)
	for percent, want := range map[float64]string{
		100: "A Sangat Baik", 90: "A Sangat Baik", 89.99: "B Baik", 80: "B Baik", 79.99: "C Cukup",
		70: "C Cukup", 69.5: "D Kurang", 60: "D Kurang", 59.99: "E Sangat Kurang", 0: "E Sangat Kurang",
	} {
		if band := scale.Band(percent); band.Letter+" "+band.Predicate != want {
			t.Errorf("%v = %+v, want %s", percent, band, want)
		}
	}
	if band := (GradeScale{{MinScore: 50, Letter: "L"}}).Band(49.99); band != (GradeBand{}) {
		t.Errorf("below every band = %+v", band)
	}
	if english := defaultGradeScale(LocaleEN).Band(95); english.Letter != "A" || english.Predicate != "Excellent" {
		t.Errorf("English band = %+v", english)
	}
}

func TestNormalizeTranscript(t *testing.T) {
	t.Parallel()
	scale := func(bands ...GradeBand) func(*TranscriptConfig) {
		return func(c *TranscriptConfig) { c.GradeScale = bands }
	}
	many := make([]GradeBand, MaxGradeBands+1)
	for i := range many {
		many[i] = GradeBand{MinScore: float64(i), Letter: "A"}
	}
	tests := []struct {
		name   string
		change func(*TranscriptConfig)
		field  string // empty when the configuration is valid
	}{
		{"default", func(*TranscriptConfig) {}, ""},
		{"summary", func(c *TranscriptConfig) { c.Mode = TranscriptSummary }, ""},
		{"longest scale", scale(many[:MaxGradeBands]...), ""},
		{"only predicates", scale(GradeBand{MinScore: 0, Predicate: "Lulus"}), ""},
		{"only letters", scale(GradeBand{MinScore: 100, Letter: strings.Repeat("é", maxLetterRunes)}), ""},
		{"unknown mode", func(c *TranscriptConfig) { c.Mode = "full" }, "mode"},
		{"long title", func(c *TranscriptConfig) { c.Title = strings.Repeat("a", MaxTranscriptTitleRunes+1) }, "title"},
		{"title on two lines", func(c *TranscriptConfig) { c.Title = "a\nb" }, "title"},
		{"too many bands", scale(many...), "grade_scale"},
		{"negative minimum", scale(GradeBand{MinScore: -1, Letter: "A"}), "grade_scale[0].min_score"},
		{"minimum above 100", scale(GradeBand{Letter: "E"}, GradeBand{MinScore: 100.01, Letter: "A"}), "grade_scale[1].min_score"},
		{"minimum is not a number", scale(GradeBand{MinScore: math.NaN(), Letter: "A"}), "grade_scale[0].min_score"},
		{"repeated minimum", scale(GradeBand{MinScore: 50, Letter: "A"}, GradeBand{MinScore: 50.001, Letter: "B"}), "grade_scale[1].min_score"},
		{"long letter", scale(GradeBand{Letter: strings.Repeat("A", maxLetterRunes+1)}), "grade_scale[0].letter"},
		{"long predicate", scale(GradeBand{Letter: "A", Predicate: strings.Repeat("a", maxPredicateRunes+1)}), "grade_scale[0].predicate"},
		{"control character", scale(GradeBand{Letter: "A\x00"}), "grade_scale[0].letter"},
		{"blank band", scale(GradeBand{Letter: " ", Predicate: " "}), "grade_scale[0].letter"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			in := defaultTranscript()
			tc.change(&in)
			_, err := normalizeTranscript(in)
			if tc.field == "" {
				if err != nil {
					t.Fatalf("normalizeTranscript: %v", err)
				}
				return
			}
			var invalid *apperr.ValidationError
			if !errors.As(err, &invalid) || invalid.Fields["transcript_config."+tc.field] == "" {
				t.Fatalf("error = %v, want a validation error on %s", err, tc.field)
			}
		})
	}
}

func TestNormalizeTranscriptOrdersTheScale(t *testing.T) {
	t.Parallel()
	in := defaultTranscript()
	in.Title = "  Capaian  "
	in.GradeScale = GradeScale{{Letter: "C"}, {MinScore: 85.004, Letter: " A ", Predicate: " Istimewa "}, {MinScore: 60, Letter: "B"}}
	out, err := normalizeTranscript(in)
	if err != nil {
		t.Fatalf("normalizeTranscript: %v", err)
	}
	want := GradeScale{{MinScore: 85, Letter: "A", Predicate: "Istimewa"}, {MinScore: 60, Letter: "B"}, {Letter: "C"}}
	if out.Title != "Capaian" || fmt.Sprint(out.GradeScale) != fmt.Sprint(want) {
		t.Errorf("config = %+v, want %+v", out, want)
	}
	if in.GradeScale[0].Letter != "C" {
		t.Error("the input was changed")
	}
}

func TestDefaultTranscript(t *testing.T) {
	t.Parallel()
	for _, locale := range []string{LocaleID, LocaleEN} {
		config := defaultTranscript().withScale(locale)
		stored, err := normalizeTranscript(config)
		if err != nil || fmt.Sprint(stored) != fmt.Sprint(config) {
			t.Errorf("%s: stored = %+v, %v, want %+v", locale, stored, err, config)
		}
		if config.Enabled || config.Mode != TranscriptDetailed || !config.ShowLetterGrade || !config.ShowPredicate || !config.ShowItemWeights {
			t.Errorf("%s: config = %+v", locale, config)
		}
	}
	// What a stored object leaves out keeps its default.
	config := defaultTranscript()
	if err := json.Unmarshal([]byte(`{"enabled":true}`), &config); err != nil || !config.Enabled || !config.ShowPredicate || config.Mode != TranscriptDetailed {
		t.Errorf("config = %+v, %v", config, err)
	}
	custom := GradeScale{{Letter: "L"}}
	if kept := (TranscriptConfig{GradeScale: custom}).withScale(LocaleID); len(kept.GradeScale) != 1 {
		t.Errorf("a scale of the teacher's own was replaced: %+v", kept.GradeScale)
	}
}

func TestNewGradeSnapshot(t *testing.T) {
	t.Parallel()
	report := GradeReport{FinalPercent: ptr(79.99), Items: []GradeItem{
		{Category: "Kuis", Title: "Kuis 1", Source: "quiz", Weight: ptr(100.0), Score: ptr(9.0), MaxScore: 10, Percent: ptr(90.0)},
		{Title: "Esai", Source: "assignment", MaxScore: 50},
	}}
	snapshot := newGradeSnapshot(report, defaultGradeScale(LocaleID))
	if snapshot.Letter != "C" || snapshot.Predicate != "Cukup" || snapshot.finalGrade() != "79.99%" || !snapshot.taken() {
		t.Errorf("final = %+v", snapshot)
	}
	if snapshot.Items[0].Letter != "A" || snapshot.Items[1].Letter != "" || snapshot.Items[1].Predicate != "" {
		t.Errorf("items = %+v", snapshot.Items)
	}

	raw, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var again GradeSnapshot
	if err := json.Unmarshal(raw, &again); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if rewritten, err := json.Marshal(again); err != nil || !bytes.Equal(raw, rewritten) {
		t.Errorf("snapshot read again = %s, %v, want %s", rewritten, err, raw)
	}

	empty := newGradeSnapshot(GradeReport{}, defaultGradeScale(LocaleID))
	if empty.Letter != "" || empty.finalGrade() != "" || !empty.taken() || (GradeSnapshot{}).taken() {
		t.Errorf("snapshot without grades = %+v", empty)
	}
}

func TestSampleGradesAddUp(t *testing.T) {
	t.Parallel()
	for _, locale := range []string{LocaleID, LocaleEN} {
		sample := sampleGrades(locale)
		var weights, total float64
		for _, item := range sample.Items {
			weights += *item.Weight
			total += *item.Weight * *item.Percent / 100
		}
		if len(sample.Items) != 4 || weights != 100 || round2(total) != 92.5 || *sample.FinalPercent != 92.5 {
			t.Errorf("%s: weights %v, total %v, final %v", locale, weights, total, *sample.FinalPercent)
		}
	}
}

// ---- PDF ----

// pdfText returns the text of each page of content, one line per drawn string.
func pdfText(t *testing.T, content []byte) []string {
	t.Helper()
	var pages []string
	for _, chunk := range bytes.Split(content, []byte("stream\n"))[1:] {
		reader, err := zlib.NewReader(bytes.NewReader(chunk))
		if err != nil {
			continue // not a compressed stream, or the part after "endstream"
		}
		drawn, err := io.ReadAll(reader)
		if err != nil || !bytes.Contains(drawn, []byte(") Tj ET")) {
			continue // an image or a font
		}
		var lines []string
		for _, part := range bytes.Split(drawn, []byte(" Td ("))[1:] {
			lines = append(lines, pdfString(part))
		}
		pages = append(pages, strings.Join(lines, "\n"))
	}
	return pages
}

// pdfString decodes a PDF string of UTF-16 text up to its closing parenthesis.
func pdfString(raw []byte) string {
	var plain []byte
	for i := 0; i < len(raw) && raw[i] != ')'; i++ {
		if raw[i] == '\\' {
			i++
			if raw[i] == 'r' {
				plain = append(plain, '\r')
				continue
			}
		}
		plain = append(plain, raw[i])
	}
	units := make([]uint16, len(plain)/2)
	for i := range units {
		units[i] = uint16(plain[2*i])<<8 | uint16(plain[2*i+1])
	}
	return string(utf16.Decode(units))
}

func renderPages(t *testing.T, p page) []string {
	t.Helper()
	content, err := renderPDF(p)
	if err != nil {
		t.Fatalf("renderPDF: %v", err)
	}
	pages := pdfText(t, content)
	if count := bytes.Count(content, []byte("/Type /Page\n")); count != len(pages) {
		t.Fatalf("read %d of %d pages", len(pages), count)
	}
	return pages
}

func wantText(t *testing.T, where, text string, want ...string) {
	t.Helper()
	for _, part := range want {
		if !strings.Contains(text, part) {
			t.Errorf("%s lacks %q:\n%s", where, part, text)
		}
	}
}

func withTranscript(p page, mode TranscriptMode, report GradeReport) page {
	config := defaultTranscript().withScale(p.Locale)
	config.Enabled, config.Mode = true, mode
	p.Transcript = &transcript{Config: config, Grades: newGradeSnapshot(report, config.GradeScale)}
	return p
}

func longReport(count int) GradeReport {
	report := GradeReport{FinalPercent: ptr(80.0)}
	for i := range count {
		item := GradeItem{
			Category: "Kategori", Title: fmt.Sprintf("Komponen-%03d %s", i+1, strings.Repeat("dengan judul panjang ", i%4)), Source: "manual",
			MaxScore: 10,
		}
		if i%5 != 0 {
			item.Weight, item.Score, item.Percent = ptr(round2(100/float64(count))), ptr(8.0), ptr(80.0)
		}
		report.Items = append(report.Items, item)
	}
	return report
}

func TestRenderDecidesOnTheSecondPage(t *testing.T) {
	t.Parallel()
	service := &Service{origin: "https://lms.example.ac.id"}
	grades := newGradeSnapshot(sampleGrades(LocaleID), defaultGradeScale(LocaleID))
	issuedAt := time.Date(2026, time.December, 29, 12, 0, 0, 0, time.UTC)
	render := func(t *testing.T, enabled bool, snapshot GradeSnapshot) Document {
		t.Helper()
		template := defaultTemplate(Course{Title: "Kelas"}, LocaleID)
		template.Transcript.Enabled = enabled
		document, err := service.render(t.Context(), template, Certificate{
			Code: "ELGO-2026-7KQ2MX9D", RecipientName: "Siti", CourseTitle: "Kelas", FinalGrade: grades.finalGrade(),
			IssuedAt: issuedAt, Grades: snapshot, Print: PrintSettings{Locale: LocaleID},
		})
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		return document
	}
	off := render(t, false, grades)
	if pages := pdfText(t, off.Content); len(pages) != 1 {
		t.Errorf("pages without a transcript = %d, want 1", len(pages))
	}
	// Without the feature, the document is the same as before it existed.
	if plain := render(t, false, GradeSnapshot{}); !bytes.Equal(off.Content, plain.Content) {
		t.Error("the snapshot changes a document of one page")
	}
	if pages := pdfText(t, render(t, true, grades).Content); len(pages) != 2 {
		t.Errorf("pages with a transcript = %d, want 2", len(pages))
	}
	if pages := pdfText(t, render(t, true, GradeSnapshot{}).Content); len(pages) != 1 {
		t.Errorf("pages without a snapshot = %d, want 1", len(pages))
	}
}

func TestRenderTranscript(t *testing.T) {
	t.Parallel()
	for _, orientation := range []Orientation{Landscape, Portrait} {
		t.Run(string(orientation), func(t *testing.T) {
			t.Parallel()
			p := samplePage(orientation)
			first := renderPages(t, p)

			detailed := renderPages(t, withTranscript(p, TranscriptDetailed, sampleGrades(LocaleID)))
			if len(detailed) != 2 || detailed[0] != first[0] {
				t.Fatalf("pages = %d, or the first page changed", len(detailed))
			}
			wantText(t, "detailed", detailed[1], p.InstitutionName, "Transkrip Nilai & Capaian", p.RecipientName, p.CourseTitle, p.Code,
				"29 Desember 2026", "Bobot", "Kuis 1: Konsep Dasar", "49 / 50", "98.00%", "Ujian Akhir Semester", "85 / 100", "30%",
				"Nilai Akhir / Total", "92.50%", "Sangat Baik", "≥ 80: B (Baik)", "< 60: E (Sangat Kurang)", "Halaman 2 dari 2")

			summary := renderPages(t, withTranscript(p, TranscriptSummary, sampleGrades(LocaleID)))
			if len(summary) != 2 {
				t.Fatalf("summary pages = %d, want 2", len(summary))
			}
			wantText(t, "summary", summary[1], "Nilai Akhir / Total", "92.50%", "Huruf\n", "Predikat", "Skala nilai")
			if strings.Contains(summary[1], "Kuis 1") || strings.Contains(summary[1], "Bobot") {
				t.Errorf("the summary lists components:\n%s", summary[1])
			}
		})
	}
}

func TestRenderTranscriptOptions(t *testing.T) {
	t.Parallel()
	p := withTranscript(samplePage(Landscape), TranscriptDetailed, sampleGrades(LocaleID))
	p.Transcript.Config.Title = "Capaian Pembelajaran"
	p.Transcript.Config.ShowLetterGrade, p.Transcript.Config.ShowPredicate, p.Transcript.Config.ShowItemWeights = false, false, false
	bare := renderPages(t, p)[1]
	wantText(t, "bare transcript", bare, "Capaian Pembelajaran", "49 / 50", "92.50%")
	for _, hidden := range []string{"Transkrip", "Bobot", "Huruf", "Predikat", "Sangat Baik", "Skala nilai"} {
		if strings.Contains(bare, hidden) {
			t.Errorf("the transcript shows %q although it is off", hidden)
		}
	}

	p.Transcript.Config.ShowPredicate = true
	if text := renderPages(t, p)[1]; !strings.Contains(text, "≥ 90: Sangat Baik") || strings.Contains(text, "Huruf") {
		t.Errorf("predicates only:\n%s", text)
	}

	english := samplePage(Portrait)
	english.Locale = LocaleEN
	wantText(t, "English transcript", renderPages(t, withTranscript(english, TranscriptDetailed, sampleGrades(LocaleEN)))[1],
		"Grade Transcript", "Weight", "Midterm Exam", "Excellent", "Page 2 of 2")
}

func TestRenderTranscriptAcrossPages(t *testing.T) {
	t.Parallel()
	const count = 60
	for _, orientation := range []Orientation{Landscape, Portrait} {
		t.Run(string(orientation), func(t *testing.T) {
			t.Parallel()
			p := withTranscript(samplePage(orientation), TranscriptDetailed, longReport(count))
			p.Revoked = true
			pages := renderPages(t, p)
			if len(pages) < 4 {
				t.Fatalf("pages = %d, want the table to continue", len(pages))
			}
			for i, text := range pages {
				wantText(t, fmt.Sprintf("page %d", i+1), text, "DICABUT")
				if i > 0 {
					wantText(t, fmt.Sprintf("page %d", i+1), text, fmt.Sprintf("Halaman %d dari %d", i+1, len(pages)), p.Code)
				}
				if strings.Contains(text, "Komponen-") {
					wantText(t, fmt.Sprintf("page %d", i+1), text, "Komponen penilaian\n", "Persentase\n")
				}
			}
			all := strings.Join(pages, "\n")
			for i := range count {
				if title := fmt.Sprintf("Komponen-%03d", i+1); strings.Count(all, title) != 1 {
					t.Errorf("%s is listed %d times, want once", title, strings.Count(all, title))
				}
			}
			wantText(t, "the last page", pages[len(pages)-1], "Nilai Akhir / Total", "80.00%", "Skala nilai")
			wantText(t, "the document", all, "berarti belum dinilai", noValue+" / 10")
		})
	}
}

// Every number of rows must leave room for the total and the scale.
func TestRenderTranscriptKeepsTheTotalOnThePage(t *testing.T) {
	t.Parallel()
	for count := range 26 {
		pages := renderPages(t, withTranscript(samplePage(Landscape), TranscriptDetailed, longReport(count)))
		last := pages[len(pages)-1]
		if !strings.Contains(last, "Nilai Akhir / Total") || !strings.Contains(last, "Skala nilai") {
			t.Errorf("%d components: the last page has no total or no scale", count)
		}
	}
}

func TestRenderTranscriptWithoutGrades(t *testing.T) {
	t.Parallel()
	text := renderPages(t, withTranscript(samplePage(Portrait), TranscriptDetailed, GradeReport{}))[1]
	wantText(t, "transcript", text, "Kelas ini belum memiliki komponen penilaian.", "Nilai Akhir / Total\n"+noValue, "Skala nilai")
}

func TestRenderTranscriptWithUnusualText(t *testing.T) {
	t.Parallel()
	texts := map[string]string{
		"long":          strings.Repeat("Praktikum Metodologi Penelitian ", 16),
		"one long word": strings.Repeat("Wolfeschlegelsteinhausenbergerdorff", 12),
		"other scripts": "محمد 王小明 Дмитрий 🎓",
		"invalid utf-8": "Kuis \xff(1)\\ \x00",
		"blank":         "",
	}
	for name, text := range texts {
		for _, orientation := range []Orientation{Landscape, Portrait} {
			t.Run(name+" "+string(orientation), func(t *testing.T) {
				t.Parallel()
				report := sampleGrades(LocaleID)
				for i := range report.Items {
					report.Items[i].Title, report.Items[i].Category = text, text
				}
				p := samplePage(orientation)
				p.RecipientName, p.CourseTitle, p.InstitutionName = text, text, text
				p = withTranscript(p, TranscriptDetailed, report)
				p.Transcript.Config.Title = text
				for i := range p.Transcript.Grades.Scale {
					p.Transcript.Grades.Scale[i].Letter = strings.Repeat("W", maxLetterRunes)
					p.Transcript.Grades.Scale[i].Predicate = strings.Repeat("W", maxPredicateRunes)
				}
				p.Transcript.Grades.Letter, p.Transcript.Grades.Predicate = strings.Repeat("W", maxLetterRunes), strings.Repeat("W ", maxPredicateRunes/2)
				if pages := renderPages(t, p); len(pages) < 2 {
					t.Errorf("pages = %d", len(pages))
				}
			})
		}
	}
}
