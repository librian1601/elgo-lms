package quiz

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"codeberg.org/go-pdf/fpdf"
	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// Worksheet names for native XLSX exam reports.
const (
	XLSXSheetSummary      = "Ringkasan"
	XLSXSheetParticipants = "Hasil Peserta"
	XLSXSheetItemAnalysis = "Analisis Butir"
)

// ReportExport holds a rendered CSV, XLSX, or PDF report ready for HTTP delivery.
type ReportExport struct {
	Format      string
	ContentType string
	Filename    string
	Content     []byte
}

// ExportReport renders the exam results and item analysis in CSV, XLSX, or PDF
// format for staff holding quiz:grade or quiz:manage.
func (s *Service) ExportReport(ctx context.Context, actorID, quizID uuid.UUID, format, scope string, groupID *uuid.UUID) (ReportExport, error) {
	switch format {
	case FormatCSV, FormatXLSX, FormatPDF:
	default:
		return ReportExport{}, apperr.Invalid("format", "must be csv, xlsx, or pdf")
	}
	data, err := s.buildReportData(ctx, actorID, quizID, scope, groupID)
	if err != nil {
		return ReportExport{}, fmt.Errorf("quiz.ExportReport: %w", err)
	}
	slug := safeReportSlug(data.Report.QuizTitle)

	switch format {
	case FormatCSV:
		var buf bytes.Buffer
		if err = WriteReportCSV(&buf, data); err != nil {
			return ReportExport{}, fmt.Errorf("quiz.ExportReport: %w", err)
		}
		return ReportExport{
			Format:      FormatCSV,
			ContentType: "text/csv; charset=utf-8",
			Filename:    slug + "-report.csv",
			Content:     buf.Bytes(),
		}, nil

	case FormatXLSX:
		raw, xlsxErr := BuildReportXLSX(data)
		if xlsxErr != nil {
			return ReportExport{}, fmt.Errorf("quiz.ExportReport: %w", xlsxErr)
		}
		return ReportExport{
			Format:      FormatXLSX,
			ContentType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
			Filename:    slug + "-report.xlsx",
			Content:     raw,
		}, nil

	default: // FormatPDF
		raw, pdfErr := BuildReportPDF(data)
		if pdfErr != nil {
			return ReportExport{}, fmt.Errorf("quiz.ExportReport: %w", pdfErr)
		}
		return ReportExport{
			Format:      FormatPDF,
			ContentType: "application/pdf",
			Filename:    slug + "-report.pdf",
			Content:     raw,
		}, nil
	}
}

func safeReportSlug(title string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(title)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
		if b.Len() >= 60 {
			break
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		return "quiz"
	}
	return slug
}

func formatDuration(seconds *float64) string {
	if seconds == nil {
		return ""
	}
	total := int(math.Round(*seconds))
	if total < 0 {
		total = 0
	}
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	if h > 0 {
		return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

func formatOptFloat2(v *float64) string {
	if v == nil {
		return ""
	}
	return formatScore(*v)
}

func formatOptFloat3(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', 3, 64)
}

func itemQualityFlag(item ItemAnalysis) string {
	if item.GradedCount == 0 {
		return "Insufficient data"
	}
	if item.DiscriminationR != nil && *item.DiscriminationR < 0 {
		return "Review (negative discrimination)"
	}
	if item.DiscriminationR != nil && *item.DiscriminationR < 0.15 {
		return "Review (low discrimination)"
	}
	if item.FacilityIndex != nil && (*item.FacilityIndex < 20 || *item.FacilityIndex > 90) {
		return "Review (extreme difficulty)"
	}
	if item.DiscriminationR != nil && *item.DiscriminationR >= 0.40 {
		return "Excellent"
	}
	if item.DiscriminationR != nil && *item.DiscriminationR >= 0.25 {
		return "Good"
	}
	return "Acceptable"
}

func optionSummaryText(item ItemAnalysis) string {
	switch item.Kind {
	case KindMCQ, KindMultiSelect, KindWeightedMCQ, KindTrueFalse:
		parts := make([]string, 0, len(item.Options))
		for _, opt := range item.Options {
			tag := opt.Label
			if item.Kind == KindWeightedMCQ && opt.Weight != nil {
				tag = fmt.Sprintf("%s[w=%s]", opt.Label, formatScore(*opt.Weight))
			}
			if opt.IsCorrect {
				tag += "*"
			}
			parts = append(parts, fmt.Sprintf("%s: %s%% (%d)", tag, formatScore(opt.SelectedPct), opt.SelectedCount))
		}
		return strings.Join(parts, " | ")
	case KindShortAnswer:
		if item.ShortAnswerStats == nil {
			return ""
		}
		parts := make([]string, 0, len(item.ShortAnswerStats.TopAnswers))
		for _, ta := range item.ShortAnswerStats.TopAnswers {
			mark := ""
			if ta.IsCorrect {
				mark = "*"
			}
			parts = append(parts, fmt.Sprintf("%s%s (%d)", ta.Text, mark, ta.Count))
		}
		return strings.Join(parts, " | ")
	case KindEssay:
		if item.EssayStats == nil {
			return ""
		}
		return fmt.Sprintf("Graded %d/%d, mean %s", item.EssayStats.GradedCount, item.ShownCount, formatOptFloat2(item.EssayStats.MeanScore))
	default:
		return ""
	}
}

func participantDisplayName(u Participant) string {
	if strings.TrimSpace(u.FullName) != "" {
		return u.FullName
	}
	if strings.TrimSpace(u.Username) != "" {
		return u.Username
	}
	if u.ID != uuid.Nil {
		return u.ID.String()
	}
	return "-"
}

// ---- Formula-Safe CSV Export ----

// WriteReportCSV writes a formula-safe UTF-8 CSV (with BOM) containing ranked
// participant exam results, dynamic per-subtest columns, and combined pass status.
func WriteReportCSV(w io.Writer, data ReportData) error {
	if _, err := io.WriteString(w, utf8BOM); err != nil {
		return fmt.Errorf("quiz.WriteReportCSV: %w", err)
	}
	out := csv.NewWriter(w)

	header := []string{
		"Peringkat", "Nama Peserta", "Username", "Email",
		"Status Percobaan", "Waktu Mulai (UTC)", "Waktu Selesai (UTC)", "Durasi",
		"Skor Total", "Skor Maksimal", "Persentase (%)",
	}
	for _, col := range data.SectionCols {
		header = append(header, fmt.Sprintf("%s (Maks %s)", col.Title, formatScore(col.MaxScore)))
		if col.Judged {
			header = append(header, col.Title+" (Status)")
		}
	}
	header = append(header, "Status Kelulusan Gabungan")
	if err := out.Write(safeRow(header)); err != nil {
		return fmt.Errorf("quiz.WriteReportCSV: %w", err)
	}

	maxScoreStr := formatScore(data.Report.Summary.MaxScore)
	for _, row := range data.Participants {
		rankStr := ""
		if row.Rank > 0 {
			rankStr = strconv.Itoa(row.Rank)
		}
		cells := []string{
			rankStr,
			participantDisplayName(row.User),
			row.User.Username,
			row.User.Email,
			row.Attempt.Status,
			formatTime(&row.Attempt.StartedAt),
			formatTime(row.Attempt.SubmittedAt),
			formatDuration(row.DurationSeconds),
			formatOptFloat2(row.NormalizedScore),
			maxScoreStr,
			formatOptFloat2(row.Percent),
		}
		for _, col := range data.SectionCols {
			scoreStr, statusStr := "", ""
			if idx := slices.IndexFunc(row.Attempt.SectionScores, col.holds); idx >= 0 {
				scoreStr = formatScore(row.Attempt.SectionScores[idx].Score)
				statusStr = formatPassed(row.Attempt.SectionScores[idx].Passed)
			}
			cells = append(cells, scoreStr)
			if col.Judged {
				cells = append(cells, statusStr)
			}
		}
		cells = append(cells, formatPassed(row.PassedAll))
		if err := out.Write(safeRow(cells)); err != nil {
			return fmt.Errorf("quiz.WriteReportCSV: %w", err)
		}
	}

	out.Flush()
	if err := out.Error(); err != nil {
		return fmt.Errorf("quiz.WriteReportCSV: %w", err)
	}
	return nil
}

// ---- Formula-Safe Native XLSX Export (3 Worksheets) ----

// BuildReportXLSX generates a 3-sheet formula-safe XLSX workbook (Ringkasan,
// Hasil Peserta, Analisis Butir) purely in Go via excelize.
func BuildReportXLSX(data ReportData) (outBytes []byte, retErr error) {
	f := excelize.NewFile()
	defer func() {
		if closeErr := f.Close(); closeErr != nil && retErr == nil {
			retErr = fmt.Errorf("quiz.BuildReportXLSX: close: %w", closeErr)
		}
	}()

	if err := f.SetSheetName("Sheet1", XLSXSheetSummary); err != nil {
		return nil, fmt.Errorf("quiz.BuildReportXLSX: rename sheet: %w", err)
	}
	if _, err := f.NewSheet(XLSXSheetParticipants); err != nil {
		return nil, fmt.Errorf("quiz.BuildReportXLSX: participants sheet: %w", err)
	}
	if _, err := f.NewSheet(XLSXSheetItemAnalysis); err != nil {
		return nil, fmt.Errorf("quiz.BuildReportXLSX: items sheet: %w", err)
	}

	headerStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "1C1B18"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"ECE9E1"}, Pattern: 1},
		Alignment: &excelize.Alignment{Vertical: "center", WrapText: true},
	})
	if err != nil {
		return nil, fmt.Errorf("quiz.BuildReportXLSX: header style: %w", err)
	}
	sectionTitleStyle, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 12, Color: "1F4E46"},
	})
	if err != nil {
		return nil, fmt.Errorf("quiz.BuildReportXLSX: title style: %w", err)
	}
	numStyle2, err := f.NewStyle(&excelize.Style{NumFmt: 2}) // 0.00
	if err != nil {
		return nil, fmt.Errorf("quiz.BuildReportXLSX: num2 style: %w", err)
	}
	numFmt3 := "0.000"
	numStyle3, err := f.NewStyle(&excelize.Style{CustomNumFmt: &numFmt3})
	if err != nil {
		return nil, fmt.Errorf("quiz.BuildReportXLSX: num3 style: %w", err)
	}

	// Helpers that enforce formula-safe values on every written string cell.
	setText := func(sheet string, col, row int, val string) error {
		cell, err := excelize.CoordinatesToCellName(col, row)
		if err != nil {
			return err
		}
		return f.SetCellStr(sheet, cell, safeCell(val))
	}
	setNum := func(sheet string, col, row int, val float64, style int) error {
		cell, err := excelize.CoordinatesToCellName(col, row)
		if err != nil {
			return err
		}
		if err := f.SetCellFloat(sheet, cell, val, -1, 64); err != nil {
			return err
		}
		if style != 0 {
			return f.SetCellStyle(sheet, cell, cell, style)
		}
		return nil
	}
	setOptNum := func(sheet string, col, row int, val *float64, style int) error {
		if val == nil {
			return setText(sheet, col, row, "-")
		}
		return setNum(sheet, col, row, *val, style)
	}
	setInt := func(sheet string, col, row int, val int) error {
		cell, err := excelize.CoordinatesToCellName(col, row)
		if err != nil {
			return err
		}
		return f.SetCellInt(sheet, cell, int64(val))
	}
	setOptInt := func(sheet string, col, row int, val *int) error {
		if val == nil {
			return setText(sheet, col, row, "-")
		}
		return setInt(sheet, col, row, *val)
	}
	styleHeaderRow := func(sheet string, row, colCount int) error {
		start, err := excelize.CoordinatesToCellName(1, row)
		if err != nil {
			return err
		}
		end, err := excelize.CoordinatesToCellName(colCount, row)
		if err != nil {
			return err
		}
		return f.SetCellStyle(sheet, start, end, headerStyle)
	}

	rep := data.Report

	// ---- Sheet 1: Ringkasan ----
	r := 1
	if err := setText(XLSXSheetSummary, 1, r, "Laporan Analisis & Hasil Ujian"); err != nil {
		return nil, err
	}
	if err := f.SetCellStyle(XLSXSheetSummary, "A1", "A1", sectionTitleStyle); err != nil {
		return nil, err
	}
	r += 2

	metaRows := [][2]string{
		{"Institusi", rep.InstitutionName},
		{"Kelas", rep.CourseTitle},
		{"Judul Kuis", rep.QuizTitle},
		{"Metode Penilaian", rep.GradingMethod},
		{"Cakupan Percobaan", rep.AttemptScope},
		{"Catatan Cakupan", rep.EffectiveRuleNote},
		{"Waktu Cetak (UTC)", rep.GeneratedAt.UTC().Format("2006-01-02 15:04:05 UTC")},
	}
	for _, mr := range metaRows {
		if err := setText(XLSXSheetSummary, 1, r, mr[0]); err != nil {
			return nil, err
		}
		if err := setText(XLSXSheetSummary, 2, r, mr[1]); err != nil {
			return nil, err
		}
		r++
	}
	r++

	if err := setText(XLSXSheetSummary, 1, r, "Statistik Ringkasan"); err != nil {
		return nil, err
	}
	if err := f.SetCellStyle(XLSXSheetSummary, fmt.Sprintf("A%d", r), fmt.Sprintf("A%d", r), sectionTitleStyle); err != nil {
		return nil, err
	}
	r++
	if err := setText(XLSXSheetSummary, 1, r, "Metrik"); err != nil {
		return nil, err
	}
	if err := setText(XLSXSheetSummary, 2, r, "Nilai"); err != nil {
		return nil, err
	}
	if err := styleHeaderRow(XLSXSheetSummary, r, 2); err != nil {
		return nil, err
	}
	r++

	type statRow struct {
		label string
		write func(row int) error
	}
	statRows := []statRow{
		{"Peserta Unik", func(row int) error { return setInt(XLSXSheetSummary, 2, row, rep.Summary.UniqueParticipants) }},
		{"Percobaan Teranalisis", func(row int) error { return setInt(XLSXSheetSummary, 2, row, rep.Summary.AnalyzedAttempts) }},
		{"Percobaan Sudah Dinilai", func(row int) error { return setInt(XLSXSheetSummary, 2, row, rep.Summary.GradedAttempts) }},
		{"Menunggu Penilaian Esai", func(row int) error { return setInt(XLSXSheetSummary, 2, row, rep.Summary.PendingGradingAttempts) }},
		{"Skor Maksimal", func(row int) error { return setNum(XLSXSheetSummary, 2, row, rep.Summary.MaxScore, numStyle2) }},
		{"Ambang Batas Gabungan", func(row int) error { return setOptNum(XLSXSheetSummary, 2, row, rep.Summary.PassingScore, numStyle2) }},
		{"Rata-rata (Mean)", func(row int) error { return setOptNum(XLSXSheetSummary, 2, row, rep.Summary.Mean, numStyle2) }},
		{"Median", func(row int) error { return setOptNum(XLSXSheetSummary, 2, row, rep.Summary.Median, numStyle2) }},
		{"Simpangan Baku (Std Dev)", func(row int) error { return setOptNum(XLSXSheetSummary, 2, row, rep.Summary.StdDev, numStyle2) }},
		{"Skor Minimum", func(row int) error { return setOptNum(XLSXSheetSummary, 2, row, rep.Summary.MinScore, numStyle2) }},
		{"Skor Maksimum", func(row int) error {
			return setOptNum(XLSXSheetSummary, 2, row, rep.Summary.MaxAchievedScore, numStyle2)
		}},
		{"Kuartil Bawah (P25)", func(row int) error { return setOptNum(XLSXSheetSummary, 2, row, rep.Summary.P25, numStyle2) }},
		{"Kuartil Atas (P75)", func(row int) error { return setOptNum(XLSXSheetSummary, 2, row, rep.Summary.P75, numStyle2) }},
		{"Rata-rata Durasi", func(row int) error {
			return setText(XLSXSheetSummary, 2, row, formatDuration(rep.Summary.AvgDurationSeconds))
		}},
		{"Lulus Semua Sub-tes", func(row int) error { return setOptInt(XLSXSheetSummary, 2, row, rep.Summary.AllSectionsPassedCount) }},
		{"Tingkat Kelulusan Gabungan (%)", func(row int) error {
			return setOptNum(XLSXSheetSummary, 2, row, rep.Summary.AllSectionsPassRate, numStyle2)
		}},
	}
	for _, sr := range statRows {
		if err := setText(XLSXSheetSummary, 1, r, sr.label); err != nil {
			return nil, err
		}
		if err := sr.write(r); err != nil {
			return nil, err
		}
		r++
	}

	if len(rep.Sections) > 0 {
		r++
		if err := setText(XLSXSheetSummary, 1, r, "Rekap Per Sub-tes"); err != nil {
			return nil, err
		}
		if err := f.SetCellStyle(XLSXSheetSummary, fmt.Sprintf("A%d", r), fmt.Sprintf("A%d", r), sectionTitleStyle); err != nil {
			return nil, err
		}
		r++
		secHeaders := []string{"Sub-tes", "Jumlah Soal", "Skor Maks", "Ambang Batas", "Peserta", "Rata-rata", "Median", "Min", "Maks", "Capaian (%)", "Lulus", "Tingkat Lulus (%)"}
		for ci, h := range secHeaders {
			if err := setText(XLSXSheetSummary, ci+1, r, h); err != nil {
				return nil, err
			}
		}
		if err := styleHeaderRow(XLSXSheetSummary, r, len(secHeaders)); err != nil {
			return nil, err
		}
		r++
		for _, sec := range rep.Sections {
			if err := setText(XLSXSheetSummary, 1, r, sec.Title); err != nil {
				return nil, err
			}
			if err := setInt(XLSXSheetSummary, 2, r, sec.QuestionCount); err != nil {
				return nil, err
			}
			if err := setNum(XLSXSheetSummary, 3, r, sec.MaxPoints, numStyle2); err != nil {
				return nil, err
			}
			if err := setOptNum(XLSXSheetSummary, 4, r, sec.PassingScore, numStyle2); err != nil {
				return nil, err
			}
			if err := setInt(XLSXSheetSummary, 5, r, sec.ParticipantCount); err != nil {
				return nil, err
			}
			if err := setOptNum(XLSXSheetSummary, 6, r, sec.MeanScore, numStyle2); err != nil {
				return nil, err
			}
			if err := setOptNum(XLSXSheetSummary, 7, r, sec.MedianScore, numStyle2); err != nil {
				return nil, err
			}
			if err := setOptNum(XLSXSheetSummary, 8, r, sec.MinScore, numStyle2); err != nil {
				return nil, err
			}
			if err := setOptNum(XLSXSheetSummary, 9, r, sec.MaxScore, numStyle2); err != nil {
				return nil, err
			}
			if err := setOptNum(XLSXSheetSummary, 10, r, sec.MeanPct, numStyle2); err != nil {
				return nil, err
			}
			if err := setOptInt(XLSXSheetSummary, 11, r, sec.PassedCount); err != nil {
				return nil, err
			}
			if err := setOptNum(XLSXSheetSummary, 12, r, sec.PassRate, numStyle2); err != nil {
				return nil, err
			}
			r++
		}
	}

	if len(rep.Categories) > 0 {
		r++
		if err := setText(XLSXSheetSummary, 1, r, "Rekap Per Kategori Bank Soal"); err != nil {
			return nil, err
		}
		if err := f.SetCellStyle(XLSXSheetSummary, fmt.Sprintf("A%d", r), fmt.Sprintf("A%d", r), sectionTitleStyle); err != nil {
			return nil, err
		}
		r++
		catHeaders := []string{"Kategori", "Jumlah Soal", "Respons Dinilai", "Rata-rata Capaian (%)"}
		for ci, h := range catHeaders {
			if err := setText(XLSXSheetSummary, ci+1, r, h); err != nil {
				return nil, err
			}
		}
		if err := styleHeaderRow(XLSXSheetSummary, r, len(catHeaders)); err != nil {
			return nil, err
		}
		r++
		for _, cat := range rep.Categories {
			name := cat.Name
			if strings.TrimSpace(name) == "" {
				name = "Tanpa kategori"
			}
			if err := setText(XLSXSheetSummary, 1, r, name); err != nil {
				return nil, err
			}
			if err := setInt(XLSXSheetSummary, 2, r, cat.QuestionCount); err != nil {
				return nil, err
			}
			if err := setInt(XLSXSheetSummary, 3, r, cat.ResponseCount); err != nil {
				return nil, err
			}
			if err := setOptNum(XLSXSheetSummary, 4, r, cat.MeanPct, numStyle2); err != nil {
				return nil, err
			}
			r++
		}
	}
	if err := setSummaryColWidths(f); err != nil {
		return nil, err
	}

	// ---- Sheet 2: Hasil Peserta ----
	pHeaders := []string{
		"Peringkat", "Nama Peserta", "Username", "Email",
		"Status", "Waktu Mulai (UTC)", "Waktu Selesai (UTC)", "Durasi",
		"Skor Total", "Skor Maksimal", "Persentase (%)",
	}
	for _, col := range data.SectionCols {
		pHeaders = append(pHeaders, fmt.Sprintf("%s (Maks %s)", col.Title, formatScore(col.MaxScore)))
		if col.Judged {
			pHeaders = append(pHeaders, col.Title+" (Status)")
		}
	}
	pHeaders = append(pHeaders, "Kelulusan Gabungan")
	for ci, h := range pHeaders {
		if err := setText(XLSXSheetParticipants, ci+1, 1, h); err != nil {
			return nil, err
		}
	}
	if err := styleHeaderRow(XLSXSheetParticipants, 1, len(pHeaders)); err != nil {
		return nil, err
	}

	for idx, row := range data.Participants {
		rr := idx + 2
		if row.Rank > 0 {
			if err := setInt(XLSXSheetParticipants, 1, rr, row.Rank); err != nil {
				return nil, err
			}
		} else {
			if err := setText(XLSXSheetParticipants, 1, rr, "-"); err != nil {
				return nil, err
			}
		}
		if err := setText(XLSXSheetParticipants, 2, rr, participantDisplayName(row.User)); err != nil {
			return nil, err
		}
		if err := setText(XLSXSheetParticipants, 3, rr, row.User.Username); err != nil {
			return nil, err
		}
		if err := setText(XLSXSheetParticipants, 4, rr, row.User.Email); err != nil {
			return nil, err
		}
		if err := setText(XLSXSheetParticipants, 5, rr, row.Attempt.Status); err != nil {
			return nil, err
		}
		if err := setText(XLSXSheetParticipants, 6, rr, formatTime(&row.Attempt.StartedAt)); err != nil {
			return nil, err
		}
		if err := setText(XLSXSheetParticipants, 7, rr, formatTime(row.Attempt.SubmittedAt)); err != nil {
			return nil, err
		}
		if err := setText(XLSXSheetParticipants, 8, rr, formatDuration(row.DurationSeconds)); err != nil {
			return nil, err
		}
		if err := setOptNum(XLSXSheetParticipants, 9, rr, row.NormalizedScore, numStyle2); err != nil {
			return nil, err
		}
		if err := setNum(XLSXSheetParticipants, 10, rr, rep.Summary.MaxScore, numStyle2); err != nil {
			return nil, err
		}
		if err := setOptNum(XLSXSheetParticipants, 11, rr, row.Percent, numStyle2); err != nil {
			return nil, err
		}
		colIdx := 12
		for _, col := range data.SectionCols {
			if si := slices.IndexFunc(row.Attempt.SectionScores, col.holds); si >= 0 {
				if err := setNum(XLSXSheetParticipants, colIdx, rr, row.Attempt.SectionScores[si].Score, numStyle2); err != nil {
					return nil, err
				}
				colIdx++
				if col.Judged {
					if err := setText(XLSXSheetParticipants, colIdx, rr, formatPassed(row.Attempt.SectionScores[si].Passed)); err != nil {
						return nil, err
					}
					colIdx++
				}
			} else {
				if err := setText(XLSXSheetParticipants, colIdx, rr, ""); err != nil {
					return nil, err
				}
				colIdx++
				if col.Judged {
					if err := setText(XLSXSheetParticipants, colIdx, rr, ""); err != nil {
						return nil, err
					}
					colIdx++
				}
			}
		}
		if err := setText(XLSXSheetParticipants, colIdx, rr, formatPassed(row.PassedAll)); err != nil {
			return nil, err
		}
	}
	if err := setParticipantColWidths(f, len(pHeaders)); err != nil {
		return nil, err
	}

	// ---- Sheet 3: Analisis Butir ----
	iHeaders := []string{
		"No", "Tipe Soal", "Sub-tes", "Kategori", "Cuplikan Soal", "Poin Maks",
		"Tampil", "Dijawab", "Kosong", "Dinilai", "Benar / Skor Penuh",
		"Kesulitan (%)", "Daya Pembeda (r_it)", "Daya Pembeda (D27)", "Kualitas Butir",
		"Ringkasan Distribusi Opsi / Respons",
	}
	for ci, h := range iHeaders {
		if err := setText(XLSXSheetItemAnalysis, ci+1, 1, h); err != nil {
			return nil, err
		}
	}
	if err := styleHeaderRow(XLSXSheetItemAnalysis, 1, len(iHeaders)); err != nil {
		return nil, err
	}

	for idx, item := range rep.Items {
		rr := idx + 2
		secTitle := "-"
		if item.SectionTitle != nil && *item.SectionTitle != "" {
			secTitle = *item.SectionTitle
		}
		catName := item.CategoryName
		if strings.TrimSpace(catName) == "" {
			catName = "Tanpa kategori"
		}
		if err := setInt(XLSXSheetItemAnalysis, 1, rr, item.Position); err != nil {
			return nil, err
		}
		if err := setText(XLSXSheetItemAnalysis, 2, rr, item.Kind); err != nil {
			return nil, err
		}
		if err := setText(XLSXSheetItemAnalysis, 3, rr, secTitle); err != nil {
			return nil, err
		}
		if err := setText(XLSXSheetItemAnalysis, 4, rr, catName); err != nil {
			return nil, err
		}
		if err := setText(XLSXSheetItemAnalysis, 5, rr, item.PromptPreview); err != nil {
			return nil, err
		}
		if err := setNum(XLSXSheetItemAnalysis, 6, rr, item.MaxPoints, numStyle2); err != nil {
			return nil, err
		}
		if err := setInt(XLSXSheetItemAnalysis, 7, rr, item.ShownCount); err != nil {
			return nil, err
		}
		if err := setInt(XLSXSheetItemAnalysis, 8, rr, item.AnsweredCount); err != nil {
			return nil, err
		}
		if err := setInt(XLSXSheetItemAnalysis, 9, rr, item.UnansweredCount); err != nil {
			return nil, err
		}
		if err := setInt(XLSXSheetItemAnalysis, 10, rr, item.GradedCount); err != nil {
			return nil, err
		}
		if err := setInt(XLSXSheetItemAnalysis, 11, rr, item.CorrectCount); err != nil {
			return nil, err
		}
		if err := setOptNum(XLSXSheetItemAnalysis, 12, rr, item.FacilityIndex, numStyle2); err != nil {
			return nil, err
		}
		if err := setOptNum(XLSXSheetItemAnalysis, 13, rr, item.DiscriminationR, numStyle3); err != nil {
			return nil, err
		}
		if err := setOptNum(XLSXSheetItemAnalysis, 14, rr, item.DiscriminationD27, numStyle3); err != nil {
			return nil, err
		}
		if err := setText(XLSXSheetItemAnalysis, 15, rr, itemQualityFlag(item)); err != nil {
			return nil, err
		}
		if err := setText(XLSXSheetItemAnalysis, 16, rr, optionSummaryText(item)); err != nil {
			return nil, err
		}
	}
	if err := setItemColWidths(f); err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, fmt.Errorf("quiz.BuildReportXLSX: write: %w", err)
	}
	return buf.Bytes(), nil
}

func setSummaryColWidths(f *excelize.File) error {
	widths := map[string]float64{
		"A": 30, "B": 36, "C": 14, "D": 14, "E": 12, "F": 12, "G": 12, "H": 10, "I": 10, "J": 14, "K": 10, "L": 16,
	}
	for col, w := range widths {
		if err := f.SetColWidth(XLSXSheetSummary, col, col, w); err != nil {
			return err
		}
	}
	return nil
}

func setParticipantColWidths(f *excelize.File, totalCols int) error {
	base := []float64{10, 26, 18, 28, 14, 22, 22, 12, 12, 14, 14}
	for i := 1; i <= totalCols; i++ {
		name, err := excelize.ColumnNumberToName(i)
		if err != nil {
			return err
		}
		w := 16.0
		if i-1 < len(base) {
			w = base[i-1]
		}
		if err := f.SetColWidth(XLSXSheetParticipants, name, name, w); err != nil {
			return err
		}
	}
	return nil
}

func setItemColWidths(f *excelize.File) error {
	widths := []float64{6, 15, 20, 20, 44, 11, 9, 9, 9, 9, 16, 14, 16, 16, 26, 46}
	for i, w := range widths {
		name, err := excelize.ColumnNumberToName(i + 1)
		if err != nil {
			return err
		}
		if err := f.SetColWidth(XLSXSheetItemAnalysis, name, name, w); err != nil {
			return err
		}
	}
	return nil
}

// ---- Clean Pure-Go PDF Report (fpdf + Go Fonts, Zero External Binary) ----

const (
	pdfFontFamily = "GoSans"
	pdfMarginMM   = 12.0
)

// BuildReportPDF renders a clean, printable A4 PDF exam report purely in Go
// using embedded BSD-licensed Go TrueType fonts (zero Chrome/LibreOffice).
func BuildReportPDF(data ReportData) ([]byte, error) {
	rep := data.Report
	orientation := "P"
	if len(data.SectionCols) > 3 {
		orientation = "L"
	}

	pdf := fpdf.New(orientation, "mm", "A4", "")
	pdf.SetMargins(pdfMarginMM, pdfMarginMM, pdfMarginMM)
	pdf.SetAutoPageBreak(true, 14.0)
	pdf.AddUTF8FontFromBytes(pdfFontFamily, "", goregular.TTF)
	pdf.AddUTF8FontFromBytes(pdfFontFamily, "B", gobold.TTF)
	pdf.AliasNbPages("{nb}")

	pdf.SetFooterFunc(func() {
		pdf.SetY(-11)
		pdf.SetFont(pdfFontFamily, "", 8)
		pdf.SetTextColor(98, 96, 91)
		pdf.CellFormat(0, 6, pdfSafeText(fmt.Sprintf("%s  |  %s  |  Halaman %d / {nb}", rep.InstitutionName, rep.QuizTitle, pdf.PageNo())), "", 0, "C", false, 0, "")
	})

	pdf.AddPage()
	pageW, _ := pdf.GetPageSize()
	usableW := pageW - 2*pdfMarginMM

	// ---- Header Banner ----
	pdf.SetTextColor(31, 78, 70) // deep forest accent
	pdf.SetFont(pdfFontFamily, "B", 10)
	pdf.CellFormat(usableW, 5.5, pdfSafeText(rep.InstitutionName), "", 1, "L", false, 0, "")

	pdf.SetTextColor(28, 27, 24)
	pdf.SetFont(pdfFontFamily, "B", 15)
	pdf.MultiCell(usableW, 7, pdfSafeText(rep.QuizTitle), "", "L", false)

	pdf.SetFont(pdfFontFamily, "", 9)
	pdf.SetTextColor(98, 96, 91)
	subtitleParts := make([]string, 0, 3)
	if rep.CourseTitle != "" {
		subtitleParts = append(subtitleParts, "Kelas: "+rep.CourseTitle)
	}
	subtitleParts = append(subtitleParts, "Cakupan: "+rep.AttemptScope)
	subtitleParts = append(subtitleParts, "Dicetak: "+rep.GeneratedAt.UTC().Format("2006-01-02 15:04 UTC"))
	pdf.MultiCell(usableW, 5, pdfSafeText(strings.Join(subtitleParts, "   •   ")), "", "L", false)
	pdf.Ln(2)

	// Hairline divider.
	pdf.SetDrawColor(226, 223, 215)
	pdf.Line(pdfMarginMM, pdf.GetY(), pdfMarginMM+usableW, pdf.GetY())
	pdf.Ln(4)

	// ---- Summary Statistics Block ----
	pdfSectionHeading(pdf, usableW, "Ringkasan Statistik Ujian")
	meanText := "-"
	if rep.Summary.Mean != nil {
		meanText = fmt.Sprintf("%s / %s", formatScore(*rep.Summary.Mean), formatScore(rep.Summary.MaxScore))
	}
	rangeText := "-"
	if rep.Summary.MinScore != nil && rep.Summary.MaxAchievedScore != nil {
		rangeText = fmt.Sprintf("%s – %s", formatScore(*rep.Summary.MinScore), formatScore(*rep.Summary.MaxAchievedScore))
	}
	passText := "-"
	if rep.Summary.AllSectionsPassRate != nil && rep.Summary.AllSectionsPassedCount != nil {
		passText = fmt.Sprintf("%s%% (%d)", formatScore(*rep.Summary.AllSectionsPassRate), *rep.Summary.AllSectionsPassedCount)
	}
	summaryCells := [][2]string{
		{"Peserta / Percobaan", fmt.Sprintf("%d / %d", rep.Summary.UniqueParticipants, rep.Summary.AnalyzedAttempts)},
		{"Rata-rata", meanText},
		{"Median", optOrDash(rep.Summary.Median)},
		{"Simpangan Baku", optOrDash(rep.Summary.StdDev)},
		{"Rentang Min–Maks", rangeText},
		{"Tingkat Kelulusan", passText},
	}
	colsPerRow := 3
	cellW := usableW / float64(colsPerRow)
	for i := 0; i < len(summaryCells); i += colsPerRow {
		yStart := pdf.GetY()
		for j := 0; j < colsPerRow && i+j < len(summaryCells); j++ {
			x := pdfMarginMM + float64(j)*cellW
			pdf.SetFillColor(245, 243, 238)
			pdf.SetDrawColor(226, 223, 215)
			pdf.Rect(x, yStart, cellW-1.5, 13, "FD")
			pdf.SetXY(x+2.5, yStart+1.8)
			pdf.SetFont(pdfFontFamily, "", 7.5)
			pdf.SetTextColor(98, 96, 91)
			pdf.CellFormat(cellW-6, 4, pdfSafeText(summaryCells[i+j][0]), "", 0, "L", false, 0, "")
			pdf.SetXY(x+2.5, yStart+6.2)
			pdf.SetFont(pdfFontFamily, "B", 10)
			pdf.SetTextColor(28, 27, 24)
			pdf.CellFormat(cellW-6, 5, pdfSafeText(summaryCells[i+j][1]), "", 0, "L", false, 0, "")
		}
		pdf.SetY(yStart + 15)
	}
	pdf.Ln(2)

	// ---- Sub-test Breakdown ----
	if len(rep.Sections) > 0 {
		pdfSectionHeading(pdf, usableW, "Rekap Per Sub-tes")
		headers := []string{"Sub-tes", "Soal", "Maks", "Ambang", "Rata-rata", "Min–Maks", "Lulus"}
		widths := scaleWidths(usableW, []float64{34, 8, 10, 10, 12, 14, 12})
		aligns := []string{"L", "R", "R", "R", "R", "R", "R"}
		rows := make([][]string, len(rep.Sections))
		for i, sec := range rep.Sections {
			mm := "-"
			if sec.MinScore != nil && sec.MaxScore != nil {
				mm = fmt.Sprintf("%s–%s", formatScore(*sec.MinScore), formatScore(*sec.MaxScore))
			}
			passStr := "-"
			if sec.PassRate != nil && sec.PassedCount != nil {
				passStr = fmt.Sprintf("%s%% (%d)", formatScore(*sec.PassRate), *sec.PassedCount)
			}
			rows[i] = []string{
				truncateRunes(sec.Title, 44),
				strconv.Itoa(sec.QuestionCount),
				formatScore(sec.MaxPoints),
				optOrDash(sec.PassingScore),
				optOrDash(sec.MeanScore),
				mm,
				passStr,
			}
		}
		pdfTable(pdf, headers, widths, aligns, rows)
		pdf.Ln(3)
	}

	// ---- Category Breakdown ----
	if len(rep.Categories) > 0 {
		pdfSectionHeading(pdf, usableW, "Rekap Per Kategori Bank Soal")
		headers := []string{"Kategori", "Jumlah Soal", "Respons Dinilai", "Rata-rata Capaian (%)"}
		widths := scaleWidths(usableW, []float64{50, 14, 16, 20})
		aligns := []string{"L", "R", "R", "R"}
		rows := make([][]string, len(rep.Categories))
		for i, cat := range rep.Categories {
			name := cat.Name
			if strings.TrimSpace(name) == "" {
				name = "Tanpa kategori"
			}
			pctStr := "-"
			if cat.MeanPct != nil {
				pctStr = formatScore(*cat.MeanPct) + "%"
			}
			rows[i] = []string{truncateRunes(name, 60), strconv.Itoa(cat.QuestionCount), strconv.Itoa(cat.ResponseCount), pctStr}
		}
		pdfTable(pdf, headers, widths, aligns, rows)
		pdf.Ln(3)
	}

	// ---- Participant Results Table ----
	pdfSectionHeading(pdf, usableW, "Hasil Peserta")
	// Limit inline PDF sub-test columns cleanly to prevent unreadable micro-columns.
	maxPDFSecCols := 5
	if orientation == "P" {
		maxPDFSecCols = 3
	}
	pdfSecCols := data.SectionCols
	if len(pdfSecCols) > maxPDFSecCols {
		pdfSecCols = pdfSecCols[:maxPDFSecCols]
	}

	pHeaders := []string{"#", "Peserta"}
	pWeights := []float64{7, 30}
	pAligns := []string{"R", "L"}
	for _, col := range pdfSecCols {
		pHeaders = append(pHeaders, truncateRunes(col.Title, 14))
		pWeights = append(pWeights, 11)
		pAligns = append(pAligns, "R")
	}
	pHeaders = append(pHeaders, "Skor", "%", "Status")
	pWeights = append(pWeights, 12, 9, 13)
	pAligns = append(pAligns, "R", "R", "L")
	pWidths := scaleWidths(usableW, pWeights)

	pRows := make([][]string, len(data.Participants))
	for i, p := range data.Participants {
		rank := "-"
		if p.Rank > 0 {
			rank = strconv.Itoa(p.Rank)
		}
		rCells := []string{rank, truncateRunes(participantDisplayName(p.User), 34)}
		for _, col := range pdfSecCols {
			val := "-"
			if idx := slices.IndexFunc(p.Attempt.SectionScores, col.holds); idx >= 0 {
				val = formatScore(p.Attempt.SectionScores[idx].Score)
			}
			rCells = append(rCells, val)
		}
		pct := "-"
		if p.Percent != nil {
			pct = formatScore(*p.Percent) + "%"
		}
		status := formatPassed(p.PassedAll)
		if status == "" {
			status = p.Attempt.Status
		}
		rCells = append(rCells, optOrDash(p.NormalizedScore), pct, status)
		pRows[i] = rCells
	}
	if len(pRows) == 0 {
		pRows = [][]string{emptySpanRow(len(pHeaders), "Belum ada percobaan selesai.")}
	}
	pdfTable(pdf, pHeaders, pWidths, pAligns, pRows)
	pdf.Ln(3)

	// ---- Item Analysis Summary Table ----
	pdfSectionHeading(pdf, usableW, "Ringkasan Analisis Butir Soal")
	iHeaders := []string{"No", "Tipe", "Cuplikan Soal", "Kesulitan", "r_it", "D27", "Status Butir"}
	iWidths := scaleWidths(usableW, []float64{6, 13, 39, 10, 8, 8, 16})
	iAligns := []string{"R", "L", "L", "R", "R", "R", "L"}
	iRows := make([][]string, len(rep.Items))
	for i, item := range rep.Items {
		fac := "-"
		if item.FacilityIndex != nil {
			fac = formatScore(*item.FacilityIndex) + "%"
		}
		rit := "-"
		if item.DiscriminationR != nil {
			rit = formatOptFloat3(item.DiscriminationR)
		}
		d27 := "-"
		if item.DiscriminationD27 != nil {
			d27 = formatOptFloat3(item.DiscriminationD27)
		}
		iRows[i] = []string{
			strconv.Itoa(item.Position),
			item.Kind,
			truncateRunes(item.PromptPreview, 58),
			fac,
			rit,
			d27,
			truncateRunes(itemQualityFlag(item), 24),
		}
	}
	if len(iRows) == 0 {
		iRows = [][]string{emptySpanRow(len(iHeaders), "Belum ada soal pada kuis ini.")}
	}
	pdfTable(pdf, iHeaders, iWidths, iAligns, iRows)

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("quiz.BuildReportPDF: output: %w", err)
	}
	if err := pdf.Error(); err != nil {
		return nil, fmt.Errorf("quiz.BuildReportPDF: render: %w", err)
	}
	return buf.Bytes(), nil
}

func pdfSectionHeading(pdf *fpdf.Fpdf, usableW float64, title string) {
	_, pageH := pdf.GetPageSize()
	if pdf.GetY() > pageH-34 {
		pdf.AddPage()
	}
	pdf.SetFont(pdfFontFamily, "B", 11)
	pdf.SetTextColor(31, 78, 70)
	pdf.CellFormat(usableW, 6.5, pdfSafeText(title), "", 1, "L", false, 0, "")
	pdf.SetTextColor(28, 27, 24)
}

func pdfTable(pdf *fpdf.Fpdf, headers []string, widths []float64, aligns []string, rows [][]string) {
	_, pageH := pdf.GetPageSize()
	const rowH = 6.0

	drawHeader := func() {
		pdf.SetFont(pdfFontFamily, "B", 8)
		pdf.SetFillColor(236, 233, 225)
		pdf.SetDrawColor(210, 206, 196)
		pdf.SetTextColor(28, 27, 24)
		for i, h := range headers {
			pdf.CellFormat(widths[i], 6.5, pdfSafeText(h), "1", 0, aligns[i], true, 0, "")
		}
		pdf.Ln(-1)
	}

	if pdf.GetY()+14 > pageH-16 {
		pdf.AddPage()
	}
	drawHeader()

	pdf.SetFont(pdfFontFamily, "", 8)
	pdf.SetDrawColor(226, 223, 215)
	for rowIdx, row := range rows {
		if pdf.GetY()+rowH > pageH-16 {
			pdf.AddPage()
			drawHeader()
			pdf.SetFont(pdfFontFamily, "", 8)
			pdf.SetDrawColor(226, 223, 215)
		}
		fill := rowIdx%2 == 1
		if fill {
			pdf.SetFillColor(250, 249, 246)
		}
		for i := range headers {
			val := ""
			if i < len(row) {
				val = row[i]
			}
			pdf.CellFormat(widths[i], rowH, pdfSafeText(val), "1", 0, aligns[i], fill, 0, "")
		}
		pdf.Ln(-1)
	}
}

func scaleWidths(total float64, weights []float64) []float64 {
	sum := 0.0
	for _, w := range weights {
		sum += w
	}
	out := make([]float64, len(weights))
	if sum <= 0 {
		return out
	}
	for i, w := range weights {
		out[i] = total * w / sum
	}
	return out
}

func emptySpanRow(cols int, msg string) []string {
	row := make([]string, cols)
	if cols > 0 {
		row[0] = msg
	}
	return row
}

func optOrDash(v *float64) string {
	if v == nil {
		return "-"
	}
	return formatScore(*v)
}

func truncateRunes(s string, maxRunes int) string {
	clean := squash(s)
	if maxRunes <= 0 || utf8.RuneCountInString(clean) <= maxRunes {
		return clean
	}
	runes := []rune(clean)
	return strings.TrimSpace(string(runes[:maxRunes-1])) + "…"
}

// pdfSafeText strips control runes and non-BMP runes (> U+FFFF) that fpdf's
// TTF subsetter cannot encode, guaranteeing zero panics on arbitrary user input.
func pdfSafeText(s string) string {
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			b.WriteByte(' ')
		case unicode.IsControl(r):
			continue
		case r > 0xFFFF:
			// Replace astral symbols (e.g. emoji) cleanly so fpdf never fails.
			b.WriteByte('?')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
