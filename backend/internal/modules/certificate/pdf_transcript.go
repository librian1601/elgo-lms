package certificate

import (
	"fmt"
	"strconv"

	"codeberg.org/go-pdf/fpdf"
)

// transcript is the content of the pages after the first one.
type transcript struct {
	Config TranscriptConfig
	Grades GradeSnapshot
}

// rgb is an ink of the transcript.
type rgb struct{ red, green, blue int }

var (
	inkText  = rgb{31, 41, 51}
	inkMuted = rgb{82, 96, 109}
	inkLine  = rgb{203, 210, 217}
	inkFill  = rgb{243, 245, 247}
)

// Measures of the transcript in millimetres, font sizes in points.
const (
	sheetFrame      = 9.0
	sheetMarginWide = 20.0 // left and right, landscape
	sheetMargin     = 17.0 // left and right, portrait
	sheetTop        = 18.0
	sheetBottom     = 21.0
	sheetFooter     = 14.0
	cellPadding     = 2.0
	rowPadding      = 1.5
	sizeBody        = 9.5
	sizeSmall       = 8.0
	noValue         = "–"
)

type transcriptWords struct {
	title, recipient, course, code, completed              string
	number, component, weight, score, percent              string
	letter, predicate, final, noItems, scale               string
	weightNote, ungradedNote, footer, continued, pageOfFmt string
}

func transcriptWordsFor(locale string) transcriptWords {
	if locale == LocaleEN {
		return transcriptWords{
			title: "Grade Transcript", recipient: "Student", course: "Course", code: "Certificate code", completed: "Completed on",
			number: "No.", component: "Assessment component", weight: "Weight", score: "Score", percent: "Percentage",
			letter: "Letter", predicate: "Descriptor", final: "Final Grade / Total",
			noItems: "This course has no assessment components.", scale: "Grade scale",
			weightNote: "Weight is the share of the final grade.", ungradedNote: noValue + " means not graded; it does not count towards the final grade.",
			footer: "Certificate attachment", continued: "continued", pageOfFmt: "Page %d of %d",
		}
	}
	return transcriptWords{
		title: "Transkrip Nilai & Capaian", recipient: "Nama peserta", course: "Nama kelas", code: "Kode sertifikat", completed: "Tanggal selesai",
		number: "No.", component: "Komponen penilaian", weight: "Bobot", score: "Skor", percent: "Persentase",
		letter: "Huruf", predicate: "Predikat", final: "Nilai Akhir / Total",
		noItems: "Kelas ini belum memiliki komponen penilaian.", scale: "Skala nilai",
		weightNote: "Bobot adalah porsi terhadap nilai akhir.", ungradedNote: noValue + " berarti belum dinilai dan tidak dihitung dalam nilai akhir.",
		footer: "Lampiran sertifikat", continued: "lanjutan", pageOfFmt: "Halaman %d dari %d",
	}
}

// sheet draws the transcript from top to bottom, on as many pages as it needs.
type sheet struct {
	pdf    *fpdf.Fpdf
	p      page
	config TranscriptConfig
	grades GradeSnapshot
	words  transcriptWords
	title  string

	width, height float64
	left, right   float64
	bottom        float64
	y             float64
}

// drawTranscript adds the transcript of p to pdf. It draws no background image,
// so that the table stays readable in print.
func drawTranscript(pdf *fpdf.Fpdf, p page) error {
	width, height := p.Orientation.size()
	margin := sheetMarginWide
	if p.Orientation == Portrait {
		margin = sheetMargin
	}
	s := &sheet{
		pdf: pdf, p: p, config: p.Transcript.Config, grades: p.Transcript.Grades, words: transcriptWordsFor(p.Locale),
		width: width, height: height, left: margin, right: width - margin, bottom: height - sheetBottom,
	}
	s.title = s.config.Title
	if s.title == "" {
		s.title = s.words.title
	}

	s.addPage()
	s.header()
	if s.config.Mode == TranscriptDetailed {
		s.table()
	}
	s.total()
	s.footers()
	if err := pdf.Error(); err != nil {
		return fmt.Errorf("certificate.renderPDF: transcript: %w", err)
	}
	return nil
}

// ---- drawing ----

func lineHeight(size float64) float64 { return size * mmPerPt * lineHeightEm }

func (s *sheet) font(font Font, size float64, ink rgb) {
	s.pdf.SetFont(fontNames[font], "", size)
	s.pdf.SetTextColor(ink.red, ink.green, ink.blue)
}

func (s *sheet) rule(y, thickness float64, ink rgb) {
	s.pdf.SetDrawColor(ink.red, ink.green, ink.blue)
	s.pdf.SetLineWidth(thickness)
	s.pdf.Line(s.left, y, s.right, y)
}

func (s *sheet) fill(y, height float64) {
	s.pdf.SetFillColor(inkFill.red, inkFill.green, inkFill.blue)
	s.pdf.Rect(s.left, y, s.right-s.left, height, "F")
}

// wrap breaks text into lines of the font and size it will be drawn in.
func (s *sheet) wrap(text string, width float64, font Font, size float64) []string {
	text = printable(text)
	if text == "" {
		return nil
	}
	s.font(font, size, inkText)
	return wrapText(text, width, s.pdf.GetStringWidth)
}

// write draws lines from y downwards and returns the y below them.
func (s *sheet) write(lines []string, x, y, width float64, align Align, font Font, size float64, ink rgb) float64 {
	s.font(font, size, ink)
	for _, line := range lines {
		at := x
		switch free := width - s.pdf.GetStringWidth(line); align {
		case AlignCenter:
			at += free / 2
		case AlignRight:
			at += free
		}
		if line != "" {
			s.pdf.Text(at, y+size*mmPerPt*baselineEm, line)
		}
		y += lineHeight(size)
	}
	return y
}

func (s *sheet) addPage() {
	s.pdf.AddPage()
	s.pdf.SetDrawColor(inkText.red, inkText.green, inkText.blue)
	s.pdf.SetLineWidth(0.2)
	s.pdf.Rect(sheetFrame, sheetFrame, s.width-2*sheetFrame, s.height-2*sheetFrame, "D")
	s.y = sheetTop
}

// continuePage starts another page with a short heading.
func (s *sheet) continuePage() {
	s.addPage()
	heading := fmt.Sprintf("%s (%s)", s.title, s.words.continued)
	width := s.right - s.left
	s.y = s.write(s.wrap(heading, width, FontSansBold, 11), s.left, s.y, width, AlignLeft, FontSansBold, 11, inkText)
	s.y = s.write(s.wrap(s.p.RecipientName, width, FontSans, sizeBody), s.left, s.y, width, AlignLeft, FontSans, sizeBody, inkMuted) + 3
}

// ---- parts ----

// header draws the institution, the title, and whose grades these are.
func (s *sheet) header() {
	width := s.right - s.left
	if institution := s.wrap(s.p.InstitutionName, width, FontSans, 10); institution != nil {
		s.y = s.write(institution, s.left, s.y, width, AlignLeft, FontSans, 10, inkMuted) + 1
	}
	s.y = s.write(s.wrap(s.title, width, FontSansBold, 19), s.left, s.y, width, AlignLeft, FontSansBold, 19, inkText) + 3
	s.rule(s.y, 0.5, inkText)
	s.y += 4

	const gap = 8.0
	column := (width - gap) / 2
	type fact struct{ label, value string }
	for _, pair := range [][2]fact{
		{{s.words.recipient, s.p.RecipientName}, {s.words.code, s.p.Code}},
		{{s.words.course, s.p.CourseTitle}, {s.words.completed, formatDate(s.p.CompletionDay, s.p.Locale)}},
	} {
		below := s.y
		for i, f := range pair {
			x := s.left + float64(i)*(column+gap)
			y := s.write([]string{f.label}, x, s.y, column, AlignLeft, FontSans, sizeSmall, inkMuted)
			y = s.write(s.wrap(f.value, column, FontSansBold, 10.5), x, y, column, AlignLeft, FontSansBold, 10.5, inkText)
			below = max(below, y)
		}
		s.y = below + 2.5
	}
	s.y += 2.5
}

// column is one column of the table.
type column struct {
	label string
	width float64
	align Align
	value func(number int, item SnapshotItem) string
}

func (s *sheet) columns() []column {
	columns := []column{
		{s.words.number, 10, AlignRight, func(number int, _ SnapshotItem) string { return strconv.Itoa(number) }},
		{s.words.component, 0, AlignLeft, func(_ int, item SnapshotItem) string { return item.Title }},
	}
	if s.config.ShowItemWeights {
		columns = append(columns, column{s.words.weight, 19, AlignRight, func(_ int, item SnapshotItem) string {
			return orNoValue(item.Weight, func(v float64) string { return formatNumber(v) + "%" })
		}})
	}
	columns = append(
		columns,
		column{s.words.score, 27, AlignRight, func(_ int, item SnapshotItem) string {
			return orNoValue(item.Score, formatNumber) + " / " + formatNumber(item.MaxScore)
		}},
		column{s.words.percent, 24, AlignRight, func(_ int, item SnapshotItem) string { return orNoValue(item.Percent, formatGrade) }},
	)
	if s.config.ShowLetterGrade {
		columns = append(columns, column{s.words.letter, 16, AlignCenter, func(_ int, item SnapshotItem) string { return orDash(item.Letter) }})
	}
	if s.config.ShowPredicate {
		width := 48.0
		if s.p.Orientation == Portrait {
			width = 29
		}
		columns = append(columns, column{s.words.predicate, width, AlignLeft, func(_ int, item SnapshotItem) string { return orDash(item.Predicate) }})
	}
	// The component takes what the others leave.
	rest := s.right - s.left
	for _, c := range columns {
		rest -= c.width
	}
	columns[1].width = rest
	return columns
}

// table lists the components, repeating its header on every page.
func (s *sheet) table() {
	width := s.right - s.left
	if len(s.grades.Items) == 0 {
		s.fill(s.y, 14)
		s.write([]string{s.words.noItems}, s.left, s.y+7-lineHeight(10)/2, width, AlignCenter, FontSans, 10, inkMuted)
		s.y += 14 + 6
		return
	}

	columns := s.columns()
	s.tableHeader(columns)
	ungraded := false
	for i, item := range s.grades.Items {
		ungraded = ungraded || item.Percent == nil
		cells := make([][]string, len(columns))
		height := 0.0
		for j, c := range columns {
			cells[j] = s.wrap(c.value(i+1, item), c.width-2*cellPadding, FontSans, sizeBody)
			height = max(height, float64(len(cells[j]))*lineHeight(sizeBody))
		}
		// The category stands below the title.
		category := s.wrap(item.Category, columns[1].width-2*cellPadding, FontSans, sizeSmall)
		height = max(height, float64(len(cells[1]))*lineHeight(sizeBody)+float64(len(category))*lineHeight(sizeSmall)) + 2*rowPadding

		if s.y+height > s.bottom {
			s.continuePage()
			s.tableHeader(columns)
		}
		x := s.left
		for j, c := range columns {
			below := s.write(cells[j], x+cellPadding, s.y+rowPadding, c.width-2*cellPadding, c.align, FontSans, sizeBody, inkText)
			if j == 1 {
				s.write(category, x+cellPadding, below, c.width-2*cellPadding, AlignLeft, FontSans, sizeSmall, inkMuted)
			}
			x += c.width
		}
		s.y += height
		s.rule(s.y, 0.15, inkLine)
	}

	var notes []string
	if s.config.ShowItemWeights {
		notes = append(notes, s.words.weightNote)
	}
	if ungraded {
		notes = append(notes, s.words.ungradedNote)
	}
	s.y += 2
	for _, note := range notes {
		lines := s.wrap(note, width, FontSans, sizeSmall)
		if s.y+float64(len(lines))*lineHeight(sizeSmall) > s.bottom {
			s.continuePage()
		}
		s.y = s.write(lines, s.left, s.y, width, AlignLeft, FontSans, sizeSmall, inkMuted)
	}
	s.y += 4
}

func (s *sheet) tableHeader(columns []column) {
	height := lineHeight(sizeSmall) + 2*rowPadding + 1
	s.fill(s.y, height)
	x := s.left
	for _, c := range columns {
		s.write([]string{c.label}, x+cellPadding, s.y+rowPadding+0.5, c.width-2*cellPadding, c.align, FontSansBold, sizeSmall, inkText)
		x += c.width
	}
	s.y += height
	s.rule(s.y, 0.3, inkText)
}

// total draws the final grade, and the scale at the foot of the same page.
func (s *sheet) total() {
	type figure struct {
		label string
		lines []string
		size  float64
	}
	large, small := 17.0, 12.0
	if s.config.Mode == TranscriptSummary {
		large, small = 34, 20
	}
	percent, letter, predicate := orDash(s.grades.finalGrade()), orDash(s.grades.Letter), orDash(s.grades.Predicate)
	figures := []figure{{s.words.final, []string{percent}, large}}
	if s.config.ShowLetterGrade {
		figures = append(figures, figure{s.words.letter, []string{letter}, large})
	}
	if s.config.ShowPredicate {
		figures = append(figures, figure{s.words.predicate, []string{predicate}, small})
	}
	const padding = 5.0
	column := (s.right - s.left) / float64(len(figures))
	tallest := 0.0
	for i := range figures {
		f := &figures[i]
		f.lines = s.wrap(f.lines[0], column-2*padding, FontSansBold, f.size)
		tallest = max(tallest, float64(len(f.lines))*lineHeight(f.size))
	}
	block := tallest + lineHeight(sizeSmall) + 1 + 2*padding

	legend, legendHeight := s.legend()
	if s.y+block+legendHeight > s.bottom {
		s.continuePage()
	}
	s.fill(s.y, block)
	s.rule(s.y, 0.5, inkText)
	for i, f := range figures {
		x := s.left + float64(i)*column + padding
		y := s.write([]string{f.label}, x, s.y+padding, column-2*padding, AlignLeft, FontSans, sizeSmall, inkMuted) + 1
		// Smaller figures stand on the baseline of the large one.
		y += (large - f.size) * mmPerPt * baselineEm
		s.write(f.lines, x, y, column-2*padding, AlignLeft, FontSansBold, f.size, inkText)
	}
	s.y += block

	if len(legend) > 0 {
		s.y = s.bottom - float64(len(legend)+1)*lineHeight(sizeSmall)
		s.y = s.write([]string{s.words.scale}, s.left, s.y, s.right-s.left, AlignLeft, FontSansBold, sizeSmall, inkText)
		s.y = s.write(legend, s.left, s.y, s.right-s.left, AlignLeft, FontSans, sizeSmall, inkMuted)
	}
}

// legend returns the lines that explain the scale, and the height to keep free
// for them. Bands are never broken across lines.
func (s *sheet) legend() (lines []string, height float64) {
	if !s.config.ShowLetterGrade && !s.config.ShowPredicate {
		return nil, 0
	}
	const separator = "   ·   "
	s.font(FontSans, sizeSmall, inkMuted)
	line := ""
	for i := range s.grades.Scale {
		entry := bandText(s.grades.Scale, i, s.config)
		if entry == "" {
			continue
		}
		entry = printable(entry)
		switch {
		case line == "":
			line = entry
		case s.pdf.GetStringWidth(line+separator+entry) <= s.right-s.left:
			line += separator + entry
		default:
			lines = append(lines, line)
			line = entry
		}
	}
	if line == "" {
		return lines, 0
	}
	lines = append(lines, line)
	return lines, float64(len(lines)+1)*lineHeight(sizeSmall) + 5
}

// bandText describes band i of scale, such as "≥ 80: B (Baik)". It is empty for
// a band that has nothing to show.
func bandText(scale GradeScale, i int, config TranscriptConfig) string {
	band := scale[i]
	limit := "≥ " + formatNumber(band.MinScore)
	if band.MinScore == 0 && i > 0 {
		limit = "< " + formatNumber(scale[i-1].MinScore)
	}
	letter, predicate := band.Letter, band.Predicate
	if !config.ShowLetterGrade {
		letter = ""
	}
	if !config.ShowPredicate {
		predicate = ""
	}
	switch {
	case letter != "" && predicate != "":
		return fmt.Sprintf("%s: %s (%s)", limit, letter, predicate)
	case letter != "" || predicate != "":
		return fmt.Sprintf("%s: %s", limit, letter+predicate)
	default:
		return ""
	}
}

// footers names the certificate and counts the pages, once all are drawn.
func (s *sheet) footers() {
	pages := s.pdf.PageCount()
	y := s.height - sheetFooter
	for number := 2; number <= pages; number++ {
		s.pdf.SetPage(number)
		s.write([]string{s.words.footer + " " + s.p.Code}, s.left, y, s.right-s.left, AlignLeft, FontSans, 7.5, inkMuted)
		s.write([]string{fmt.Sprintf(s.words.pageOfFmt, number, pages)}, s.left, y, s.right-s.left, AlignRight, FontSans, 7.5, inkMuted)
	}
}

// ---- text ----

func orDash(text string) string {
	if text == "" {
		return noValue
	}
	return text
}

func orNoValue(value *float64, format func(float64) string) string {
	if value == nil {
		return noValue
	}
	return format(*value)
}

// formatNumber prints at most two decimals, without trailing zeros.
func formatNumber(value float64) string { return strconv.FormatFloat(round2(value), 'f', -1, 64) }
