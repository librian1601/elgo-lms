package certificate

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"codeberg.org/go-pdf/fpdf"
	qrcode "github.com/skip2/go-qrcode"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

// Languages of the document. Any other site language prints English dates.
const (
	LocaleID = "id"
	LocaleEN = "en"
)

const (
	a4ShortMM = 210.0
	a4LongMM  = 297.0
	mmPerPt   = 25.4 / 72
	// Text metrics, in font sizes. The editor's canvas uses the same line height.
	lineHeightEm = 1.25
	baselineEm   = 0.97
	// qrModulePx is the size of one QR module in the embedded image.
	qrModulePx = 8
	maxRuneBMP = 0xFFFF
)

var indonesianMonths = [...]string{
	"Januari", "Februari", "Maret", "April", "Mei", "Juni",
	"Juli", "Agustus", "September", "Oktober", "November", "Desember",
}

// fontNames maps each Font to its family in the document.
var fontNames = map[Font]string{FontSans: "gosans", FontSansBold: "gosansbold", FontMono: "gomono"}

// page is everything the renderer needs. It holds no reference to the database.
type page struct {
	Title       string
	Orientation Orientation
	Elements    []Element
	// Background is a PNG or JPEG image, or nil for the built-in frame.
	Background     []byte
	BackgroundMime string

	RecipientName   string
	CourseTitle     string
	InstitutionName string
	CompletionDay   time.Time
	FinalGrade      string
	FinalLetter     string
	FinalPredicate  string
	Code            string
	VerifyURL       string
	IssuedAt        time.Time
	Locale          string
	Revoked         bool
	// Transcript is nil for a document of one page.
	Transcript *transcript
}

// size returns the page size in millimetres.
func (o Orientation) size() (width, height float64) {
	if o == Portrait {
		return a4ShortMM, a4LongMM
	}
	return a4LongMM, a4ShortMM
}

// renderPDF draws p on one A4 page, followed by its transcript if it has one.
func renderPDF(p page) ([]byte, error) {
	orientation := "L"
	if p.Orientation == Portrait {
		orientation = "P"
	}
	pdf := fpdf.New(orientation, "mm", "A4", "")
	pdf.SetMargins(0, 0, 0)
	pdf.SetAutoPageBreak(false, 0)
	pdf.SetTitle(printable(p.Title), true)
	pdf.SetAuthor(printable(p.InstitutionName), true)
	pdf.SetSubject(p.Code, true)
	pdf.SetCreator("elgo-lms", true)
	// Fixed dates and order: the same certificate always gives the same bytes.
	pdf.SetCreationDate(p.IssuedAt.UTC())
	pdf.SetModificationDate(p.IssuedAt.UTC())
	pdf.SetCatalogSort(true)
	pdf.AddUTF8FontFromBytes(fontNames[FontSans], "", bytes.Clone(goregular.TTF))
	pdf.AddUTF8FontFromBytes(fontNames[FontSansBold], "", bytes.Clone(gobold.TTF))
	pdf.AddUTF8FontFromBytes(fontNames[FontMono], "", bytes.Clone(gomono.TTF))
	pdf.AddPage()

	if err := drawBackground(pdf, p); err != nil {
		return nil, err
	}
	for _, element := range p.Elements {
		if !element.Visible {
			continue
		}
		if element.Key == KeyQRCode {
			if err := drawQR(pdf, p, element); err != nil {
				return nil, err
			}
			continue
		}
		if err := drawText(pdf, p, element); err != nil {
			return nil, err
		}
	}
	if p.Transcript != nil {
		if err := drawTranscript(pdf, p); err != nil {
			return nil, err
		}
	}
	if p.Revoked {
		for number := 1; number <= pdf.PageCount(); number++ {
			pdf.SetPage(number)
			drawRevoked(pdf, p)
		}
	}

	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		return nil, fmt.Errorf("certificate.renderPDF: %w", err)
	}
	return out.Bytes(), nil
}

func drawBackground(pdf *fpdf.Fpdf, p page) error {
	width, height := p.Orientation.size()
	if len(p.Background) == 0 {
		// A fine double frame.
		pdf.SetDrawColor(31, 41, 51)
		pdf.SetLineWidth(0.7)
		pdf.Rect(9, 9, width-18, height-18, "D")
		pdf.SetLineWidth(0.2)
		pdf.Rect(11.5, 11.5, width-23, height-23, "D")
		return nil
	}
	options := fpdf.ImageOptions{}
	switch p.BackgroundMime {
	case mimePNG:
		options.ImageType = "PNG"
	case mimeJPEG:
		options.ImageType = "JPG"
	default:
		return fmt.Errorf("certificate.renderPDF: unsupported background type %q", p.BackgroundMime)
	}
	pdf.RegisterImageOptionsReader("background", options, bytes.NewReader(p.Background))
	pdf.ImageOptions("background", 0, 0, width, height, false, options, 0, "")
	if err := pdf.Error(); err != nil {
		return fmt.Errorf("certificate.renderPDF: background: %w", err)
	}
	return nil
}

// drawQR draws a square whose side is the width of e, moved inside the page if
// it would reach past an edge.
func drawQR(pdf *fpdf.Fpdf, p page, e Element) error {
	code, err := qrcode.New(p.VerifyURL, qrcode.Medium)
	if err != nil {
		return fmt.Errorf("certificate.renderPDF: qr: %w", err)
	}
	// A negative size asks for a fixed number of pixels per module, which keeps
	// every module the same size. The image includes its white quiet zone.
	image, err := code.PNG(-qrModulePx)
	if err != nil {
		return fmt.Errorf("certificate.renderPDF: qr: %w", err)
	}
	width, height := p.Orientation.size()
	side := min(width*e.WidthPct/100, height)
	x := min(width*e.XPct/100, width-side)
	y := min(height*e.YPct/100, height-side)
	options := fpdf.ImageOptions{ImageType: "PNG"}
	name := "qr-" + e.ID
	pdf.RegisterImageOptionsReader(name, options, bytes.NewReader(image))
	pdf.ImageOptions(name, x, y, side, side, false, options, 0, "")
	if err := pdf.Error(); err != nil {
		return fmt.Errorf("certificate.renderPDF: qr: %w", err)
	}
	return nil
}

func drawText(pdf *fpdf.Fpdf, p page, e Element) error {
	text := printable(elementText(p, e))
	if text == "" {
		return nil
	}
	red, green, blue, err := parseColor(e.Color)
	if err != nil {
		return err
	}
	family, ok := fontNames[e.Font]
	if !ok {
		return fmt.Errorf("certificate.renderPDF: unknown font %q", e.Font)
	}
	pdf.SetFont(family, "", e.FontSize)
	pdf.SetTextColor(red, green, blue)

	pageWidth, pageHeight := p.Orientation.size()
	left, boxWidth := pageWidth*e.XPct/100, pageWidth*e.WidthPct/100
	size := e.FontSize * mmPerPt
	baseline := pageHeight*e.YPct/100 + size*baselineEm
	for _, line := range wrapText(text, boxWidth, pdf.GetStringWidth) {
		if baseline-size > pageHeight {
			break // the rest would be below the page
		}
		x := left
		switch free := boxWidth - pdf.GetStringWidth(line); e.Align {
		case AlignCenter:
			x += free / 2
		case AlignRight:
			x += free
		}
		if line != "" {
			pdf.Text(x, baseline, line)
		}
		baseline += size * lineHeightEm
	}
	if err := pdf.Error(); err != nil {
		return fmt.Errorf("certificate.renderPDF: text: %w", err)
	}
	return nil
}

// drawRevoked prints a large diagonal mark across the page.
func drawRevoked(pdf *fpdf.Fpdf, p page) {
	mark := "REVOKED"
	if p.Locale == LocaleID {
		mark = "DICABUT"
	}
	width, height := p.Orientation.size()
	pdf.SetFont(fontNames[FontSansBold], "", 110)
	pdf.SetTextColor(180, 35, 24)
	pdf.SetAlpha(0.35, "Normal")
	pdf.TransformBegin()
	pdf.TransformRotate(30, width/2, height/2)
	pdf.Text((width-pdf.GetStringWidth(mark))/2, height/2+110*mmPerPt*0.35, mark)
	pdf.TransformEnd()
	pdf.SetAlpha(1, "Normal")
}

// elementText returns what e prints for p.
func elementText(p page, e Element) string {
	var value string
	switch e.Key {
	case KeyCustomText:
		return e.StaticText
	case KeyStudentName:
		value = p.RecipientName
	case KeyCourseTitle:
		value = p.CourseTitle
	case KeyCompletionDate:
		value = formatDate(p.CompletionDay, p.Locale)
	case KeyFinalGrade:
		value = p.FinalGrade
	case KeyFinalLetter:
		value = p.FinalLetter
	case KeyFinalPredicate:
		value = p.FinalPredicate
	case KeyCertificateCode:
		value = p.Code
	}
	if value == "" {
		return ""
	}
	return e.StaticText + value
}

func formatDate(day time.Time, locale string) string {
	month := day.Month().String()
	if locale == LocaleID {
		month = indonesianMonths[day.Month()-1]
	}
	return fmt.Sprintf("%d %s %d", day.Day(), month, day.Year())
}

// printable drops control characters, line breaks excepted, and replaces what
// the PDF library cannot index: runes outside the basic multilingual plane.
func printable(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		case r > maxRuneBMP || r == unicode.ReplacementChar:
			return '?'
		default:
			return r
		}
	}, strings.ToValidUTF8(s, "?")))
}

// wrapText breaks text into lines no wider than width, at spaces where it can
// and inside a word where the word alone is too wide.
func wrapText(text string, width float64, measure func(string) float64) []string {
	var lines []string
	for paragraph := range strings.SplitSeq(text, "\n") {
		line := ""
		for _, word := range strings.Fields(paragraph) {
			candidate := word
			if line != "" {
				candidate = line + " " + word
			}
			if measure(candidate) <= width {
				line = candidate
				continue
			}
			if line != "" {
				lines = append(lines, line)
			}
			var full []string
			full, line = breakWord(word, width, measure)
			lines = append(lines, full...)
		}
		lines = append(lines, line)
	}
	return lines
}

// breakWord cuts a word into full lines and a rest that fits on one.
func breakWord(word string, width float64, measure func(string) float64) (full []string, rest string) {
	for _, r := range word {
		next := rest + string(r)
		if rest != "" && measure(next) > width {
			full = append(full, rest)
			next = string(r)
		}
		rest = next
	}
	return full, rest
}

func parseColor(hex string) (red, green, blue int, err error) {
	if !colorPattern.MatchString(hex) {
		return 0, 0, 0, errors.New("certificate.renderPDF: malformed color")
	}
	value, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("certificate.renderPDF: color: %w", err)
	}
	return int(value >> 16 & 0xFF), int(value >> 8 & 0xFF), int(value & 0xFF), nil
}
