package quiz

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
)

func sampleExportReportData(participantCount int) ReportData {
	quizID := uuid.New()
	courseID := uuid.New()
	sec1ID := uuid.New()
	sec2ID := uuid.New()
	cat1ID := uuid.New()
	q1ID := uuid.New()
	q2ID := uuid.New()
	now := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)

	questions := map[uuid.UUID]Question{
		q1ID: {
			ID: q1ID, CourseID: courseID, CategoryID: &cat1ID, Kind: KindMCQ,
			Prompt:        "<p>=CMD|' /C calc'!A0 What is the capital of Indonesia?</p>",
			DefaultPoints: 10,
			Payload: Payload{
				Options:         []Option{{ID: "a", Text: "Jakarta"}, {ID: "b", Text: "Surabaya"}},
				CorrectOptionID: sptr("a"),
			},
		},
		q2ID: {
			ID: q2ID, CourseID: courseID, CategoryID: &cat1ID, Kind: KindWeightedMCQ,
			Prompt:        "<p>+1+1 Choose the strongest professional response — café 🚀</p>",
			DefaultPoints: 10,
			Payload: Payload{
				Options: []Option{{ID: "w1", Text: "Lead calmly", Weight: f64(5)}, {ID: "w2", Text: "Wait", Weight: f64(2)}},
			},
		},
	}

	sections := []Section{
		{ID: sec1ID, QuizID: quizID, Title: "Section One", Position: 0, MaxScore: f64(10), PassingScore: f64(6)},
		{ID: sec2ID, QuizID: quizID, Title: "Section Two", Position: 1, MaxScore: f64(10), PassingScore: f64(5)},
	}
	quizSlots := []QuizQuestion{
		{SlotType: SlotFixed, QuestionID: q1ID, Position: 0, PageNumber: 1, Points: 10, SectionID: &sec1ID},
		{SlotType: SlotFixed, QuestionID: q2ID, Position: 1, PageNumber: 1, Points: 10, SectionID: &sec2ID},
	}
	slots := []Slot{
		{QuestionID: q1ID, Points: 10, SectionID: &sec1ID},
		{QuestionID: q2ID, Points: 10, SectionID: &sec2ID},
	}
	snapSecs := snapshotSections(sections, slots)

	hostileNames := []string{"=CMD|calc", "+1+1", "-2+3", "@SUM(A1:A9)"}
	summaries := make([]AttemptSummary, participantCount)
	respMap := make(map[uuid.UUID][]Response, participantCount)
	for i := 0; i < participantCount; i++ {
		uid := uuid.New()
		aid := uuid.New()
		name := fmt.Sprintf("Student %02d — Üñîçödé 🎓", i+1)
		if i < len(hostileNames) {
			name = hostileNames[i]
		}
		q1Pts := 10.0
		q1Opt := "a"
		q1Right := true
		if i%2 == 1 {
			q1Pts = 0
			q1Opt = "b"
			q1Right = false
		}
		q2Pts := 10.0
		q2Opt := "w1"
		q2Right := true
		if i%3 == 0 {
			q2Pts = 4.0
			q2Opt = "w2"
			q2Right = false
		}
		subAt := now.Add(time.Duration(5+i) * time.Minute)
		resps := []Response{
			{QuestionID: q1ID, Seq: 1, Answer: Answer{OptionID: sptr(q1Opt)}, PointsAwarded: f64(q1Pts), IsCorrect: bptr(q1Right), GradedAt: &subAt},
			{QuestionID: q2ID, Seq: 1, Answer: Answer{OptionID: sptr(q2Opt)}, PointsAwarded: f64(q2Pts), IsCorrect: bptr(q2Right), GradedAt: &subAt},
		}
		a := Attempt{
			ID: aid, QuizID: quizID, UserID: uid, Number: 1, Status: StatusGraded,
			StartedAt: now, SubmittedAt: &subAt, GradedAt: &subAt, Slots: slots, Sections: snapSecs, MaxScore: 20,
		}
		sc, secScores := scoreAttempt(a, map[uuid.UUID]float64{q1ID: q1Pts, q2ID: q2Pts})
		a.Score = &sc
		a.SectionScores = secScores
		summaries[i] = AttemptSummary{
			Attempt: a,
			User:    &Participant{ID: uid, Username: fmt.Sprintf("user%02d", i+1), FullName: name, Email: fmt.Sprintf("u%02d@example.test", i+1)},
		}
		respMap[aid] = resps
	}

	return computeAnalysisReport(analysisInput{
		Quiz: Quiz{
			Activity: Activity{ID: quizID, CourseID: courseID, Title: "Final Assessment — Semester 1"},
			Settings: Settings{ActivityID: quizID, MaxScore: 20, GradingMethod: GradingMethodHighest},
		},
		InstitutionName: "Open University — Kampus Merdeka",
		CourseTitle:     "Algorithms & Reasoning",
		Scope:           ScopeEffective,
		GeneratedAt:     now.Add(time.Hour),
		Sections:        sections,
		QuizQuestions:   quizSlots,
		Attempts:        summaries,
		Responses:       respMap,
		Questions:       questions,
		CategoryNames:   map[uuid.UUID]string{cat1ID: "Core Reasoning"},
	})
}

func TestWriteReportCSVFormulaInjectionSafety(t *testing.T) {
	t.Parallel()

	data := sampleExportReportData(4)
	var buf bytes.Buffer
	if err := WriteReportCSV(&buf, data); err != nil {
		t.Fatalf("WriteReportCSV: %v", err)
	}
	raw := buf.String()
	if !strings.HasPrefix(raw, utf8BOM) {
		t.Fatalf("expected UTF-8 BOM prefix")
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(raw, utf8BOM))).ReadAll()
	if err != nil {
		t.Fatalf("parse CSV: %v", err)
	}
	if len(rows) != 5 { // 1 header + 4 participants
		t.Fatalf("rows = %d, want 5", len(rows))
	}
	expectedEscaped := map[string]bool{
		"'=CMD|calc":   false,
		"'+1+1":        false,
		"'-2+3":        false,
		"'@SUM(A1:A9)": false,
	}
	for _, r := range rows[1:] {
		name := r[1]
		if _, ok := expectedEscaped[name]; ok {
			expectedEscaped[name] = true
		}
		if name != "" && strings.ContainsRune(formulaPrefixes, rune(name[0])) {
			t.Errorf("unescaped formula cell in CSV: %q", name)
		}
	}
	for k, seen := range expectedEscaped {
		if !seen {
			t.Errorf("expected formula-escaped participant %q in CSV", k)
		}
	}
}

func TestBuildReportXLSXSheetsAndFormulaSafety(t *testing.T) {
	t.Parallel()

	data := sampleExportReportData(4)
	raw, err := BuildReportXLSX(data)
	if err != nil {
		t.Fatalf("BuildReportXLSX: %v", err)
	}

	wb, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("open XLSX: %v", err)
	}
	defer func() {
		if closeErr := wb.Close(); closeErr != nil {
			t.Errorf("close workbook: %v", closeErr)
		}
	}()

	sheets := wb.GetSheetList()
	wantSheets := []string{XLSXSheetSummary, XLSXSheetParticipants, XLSXSheetItemAnalysis}
	if len(sheets) != len(wantSheets) {
		t.Fatalf("sheets = %v, want %v", sheets, wantSheets)
	}
	for i, w := range wantSheets {
		if sheets[i] != w {
			t.Errorf("sheet[%d] = %q, want %q", i, sheets[i], w)
		}
	}

	// Verify formula injection neutralization on Hasil Peserta and Analisis Butir.
	pRows, err := wb.GetRows(XLSXSheetParticipants)
	if err != nil {
		t.Fatalf("GetRows(%s): %v", XLSXSheetParticipants, err)
	}
	if len(pRows) != 5 {
		t.Fatalf("participant rows = %d, want 5", len(pRows))
	}
	foundEscapedParticipant := false
	for _, r := range pRows[1:] {
		if len(r) < 2 {
			continue
		}
		if r[1] == "'=CMD|calc" {
			foundEscapedParticipant = true
		}
		if r[1] != "" && strings.ContainsRune(formulaPrefixes, rune(r[1][0])) {
			t.Errorf("unescaped formula in XLSX participant cell: %q", r[1])
		}
	}
	if !foundEscapedParticipant {
		t.Errorf("expected formula-escaped participant '=CMD|calc in XLSX")
	}

	iRows, err := wb.GetRows(XLSXSheetItemAnalysis)
	if err != nil {
		t.Fatalf("GetRows(%s): %v", XLSXSheetItemAnalysis, err)
	}
	if len(iRows) != 3 { // header + 2 questions
		t.Fatalf("item analysis rows = %d, want 3", len(iRows))
	}
	if !strings.HasPrefix(iRows[1][4], "'=CMD|") {
		t.Errorf("expected formula-escaped prompt in XLSX Analisis Butir, got %q", iRows[1][4])
	}
	if !strings.HasPrefix(iRows[2][4], "'+1+1") {
		t.Errorf("expected formula-escaped prompt '+1+1 in XLSX Analisis Butir, got %q", iRows[2][4])
	}
}

func TestBuildReportPDFValidAndUnicodeSafe(t *testing.T) {
	t.Parallel()

	// 45 participants forces multi-page breaks + repeating headers + astral emoji/Unicode safety.
	data := sampleExportReportData(45)
	raw, err := BuildReportPDF(data)
	if err != nil {
		t.Fatalf("BuildReportPDF: %v", err)
	}
	if len(raw) < 1024 {
		t.Fatalf("PDF suspiciously small: %d bytes", len(raw))
	}
	if !bytes.HasPrefix(raw, []byte("%PDF-")) {
		t.Fatalf("PDF missing %%PDF- header, got %q", string(raw[:min(16, len(raw))]))
	}
	if !bytes.Contains(raw, []byte("%%EOF")) {
		t.Fatalf("PDF missing %%EOF trailer")
	}
}
