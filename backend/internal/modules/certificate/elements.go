package certificate

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// Key says what an element prints.
type Key string

const (
	KeyStudentName     Key = "{{student_name}}"
	KeyCourseTitle     Key = "{{course_title}}"
	KeyCompletionDate  Key = "{{completion_date}}"
	KeyFinalGrade      Key = "{{final_grade}}"
	KeyFinalLetter     Key = "{{final_letter}}"
	KeyFinalPredicate  Key = "{{final_predicate}}"
	KeyCertificateCode Key = "{{certificate_code}}"
	KeyQRCode          Key = "{{qr_code}}"
	KeyCustomText      Key = "custom_text"
)

// Font is one of the embedded typefaces.
type Font string

const (
	FontSans     Font = "sans"
	FontSansBold Font = "sans_bold"
	FontMono     Font = "mono"
)

// Align is the alignment of text in its box.
type Align string

const (
	AlignLeft   Align = "left"
	AlignCenter Align = "center"
	AlignRight  Align = "right"
)

// Limits of a template.
const (
	MaxElements      = 30
	MaxTitleRunes    = 200
	maxStaticRunes   = 200
	maxLabelRunes    = 80
	minBoxPct        = 5
	minFontSize      = 8
	maxFontSize      = 72
	defaultPrefix    = "ELGO"
	pctTolerance     = 1e-6
	defaultTextColor = "#1F2933"
	mutedTextColor   = "#52606D"
)

var (
	elementIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	colorPattern     = regexp.MustCompile(`^#[0-9A-F]{6}$`)
	prefixPattern    = regexp.MustCompile(`^[A-Z0-9]{1,16}$`)
)

// Element is one placed element. Positions and sizes are percentages of the
// page, from its top left corner. The JSON form is stored in
// certificate_templates.elements.
type Element struct {
	ID    string `json:"id"`
	Key   Key    `json:"key"`
	Label string `json:"label,omitempty"`
	// StaticText is the text of a KeyCustomText element. For a placeholder it is
	// printed right before the value, and left out when the value is empty.
	StaticText string  `json:"static_text,omitempty"`
	XPct       float64 `json:"x_pct"`
	YPct       float64 `json:"y_pct"`
	WidthPct   float64 `json:"width_pct"`
	HeightPct  float64 `json:"height_pct"`
	Font       Font    `json:"font_family"`
	FontSize   float64 `json:"font_size"`
	Color      string  `json:"color"`
	Align      Align   `json:"align"`
	Visible    bool    `json:"visible"`
}

// normalizeSettings validates in and returns the form that is stored. Every
// error is an apperr.ValidationError on the offending field.
func normalizeSettings(in TemplateSettings) (TemplateSettings, error) {
	out := in
	out.Title = strings.TrimSpace(in.Title)
	if utf8.RuneCountInString(out.Title) > MaxTitleRunes {
		return TemplateSettings{}, apperr.Invalid("title", fmt.Sprintf("must not be longer than %d characters", MaxTitleRunes))
	}
	if hasControl(out.Title, false) {
		return TemplateSettings{}, apperr.Invalid("title", "must not contain control characters")
	}
	if in.Orientation != Landscape && in.Orientation != Portrait {
		return TemplateSettings{}, apperr.Invalid("orientation", "must be landscape or portrait")
	}
	out.CodePrefix = strings.ToUpper(strings.TrimSpace(in.CodePrefix))
	if !prefixPattern.MatchString(out.CodePrefix) {
		return TemplateSettings{}, apperr.Invalid("code_prefix", "must be 1 to 16 letters or digits")
	}
	elements, err := normalizeElements(in.Elements)
	if err != nil {
		return TemplateSettings{}, err
	}
	out.Elements = elements
	if out.Transcript, err = normalizeTranscript(in.Transcript); err != nil {
		return TemplateSettings{}, err
	}
	return out, nil
}

func normalizeElements(in []Element) ([]Element, error) {
	if len(in) > MaxElements {
		return nil, apperr.Invalid("elements", fmt.Sprintf("must not have more than %d elements", MaxElements))
	}
	out := make([]Element, len(in))
	seen := make(map[string]bool, len(in))
	for i, element := range in {
		normalized, field, reason := normalizeElement(element)
		if reason != "" {
			return nil, apperr.Invalid(fmt.Sprintf("elements[%d].%s", i, field), reason)
		}
		if seen[normalized.ID] {
			return nil, apperr.Invalid(fmt.Sprintf("elements[%d].id", i), "must be unique within the template")
		}
		seen[normalized.ID] = true
		out[i] = normalized
	}
	return out, nil
}

// normalizeElement returns the stored form of e, or the field that is wrong and
// the reason.
func normalizeElement(e Element) (normalized Element, field, reason string) {
	if !elementIDPattern.MatchString(e.ID) {
		return Element{}, "id", "must be 1 to 64 letters, digits, hyphens or underscores"
	}
	switch e.Key {
	case KeyStudentName, KeyCourseTitle, KeyCompletionDate, KeyFinalGrade, KeyFinalLetter, KeyFinalPredicate,
		KeyCertificateCode, KeyQRCode, KeyCustomText:
	default:
		return Element{}, "key", "is not a supported placeholder"
	}

	e.Label = strings.TrimSpace(e.Label)
	if utf8.RuneCountInString(e.Label) > maxLabelRunes || hasControl(e.Label, false) {
		return Element{}, "label", fmt.Sprintf("must be at most %d characters on one line", maxLabelRunes)
	}
	e.StaticText = strings.ReplaceAll(e.StaticText, "\r\n", "\n")
	if utf8.RuneCountInString(e.StaticText) > maxStaticRunes {
		return Element{}, "static_text", fmt.Sprintf("must not be longer than %d characters", maxStaticRunes)
	}
	if hasControl(e.StaticText, true) {
		return Element{}, "static_text", "must not contain control characters"
	}
	switch {
	case e.Key == KeyCustomText && strings.TrimSpace(e.StaticText) == "":
		return Element{}, "static_text", "must not be blank"
	case e.Key == KeyQRCode && e.StaticText != "":
		return Element{}, "static_text", "is not allowed for a QR code"
	}

	for _, pct := range []struct {
		field    string
		value    *float64
		min, max float64
	}{
		{"x_pct", &e.XPct, 0, 100},
		{"y_pct", &e.YPct, 0, 100},
		{"width_pct", &e.WidthPct, minBoxPct, 100},
		{"height_pct", &e.HeightPct, minBoxPct, 100},
		{"font_size", &e.FontSize, minFontSize, maxFontSize},
	} {
		// The negated form also refuses NaN.
		if !(*pct.value >= pct.min && *pct.value <= pct.max) {
			return Element{}, pct.field, fmt.Sprintf("must be between %g and %g", pct.min, pct.max)
		}
		*pct.value = math.Round(*pct.value*100) / 100
	}
	if e.XPct+e.WidthPct > 100+pctTolerance {
		return Element{}, "width_pct", "must not reach past the right edge of the page"
	}

	switch e.Font {
	case FontSans, FontSansBold, FontMono:
	default:
		return Element{}, "font_family", "must be sans, sans_bold or mono"
	}
	switch e.Align {
	case AlignLeft, AlignCenter, AlignRight:
	default:
		return Element{}, "align", "must be left, center or right"
	}
	e.Color = strings.ToUpper(e.Color)
	if !colorPattern.MatchString(e.Color) {
		return Element{}, "color", "must be a hex color such as #1F2933"
	}
	return e, "", ""
}

func hasControl(s string, allowNewline bool) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsControl(r) && (!allowNewline || r != '\n')
	})
}

// ---- default layout ----

// Layouts holds the default elements of each orientation.
type Layouts struct {
	Landscape []Element
	Portrait  []Element
}

// For returns the default elements of o.
func (l Layouts) For(o Orientation) []Element {
	if o == Portrait {
		return l.Portrait
	}
	return l.Landscape
}

type wording struct {
	heading, awardedTo, upon, date, grade, signatory string
	names                                            map[string]string
}

func wordingFor(locale string) wording {
	if locale == LocaleEN {
		return wording{
			heading: "CERTIFICATE", awardedTo: "This certificate is awarded to", upon: "for completing the course",
			date: "Completed on ", grade: "Final grade: ", signatory: "Name of signatory\nPosition",
			names: map[string]string{
				"heading": "Heading", "awarded-to": "Introduction", "student-name": "Student name", "upon": "Description",
				"course-title": "Course title", "completion-date": "Completion date", "final-grade": "Final grade",
				"signatory": "Signatory", "qr-code": "QR code", "certificate-code": "Certificate code",
			},
		}
	}
	return wording{
		heading: "SERTIFIKAT", awardedTo: "Sertifikat ini diberikan kepada", upon: "atas penyelesaian kelas",
		date: "Diselesaikan pada ", grade: "Nilai akhir: ", signatory: "Nama penandatangan\nJabatan",
		names: map[string]string{
			"heading": "Judul", "awarded-to": "Pengantar", "student-name": "Nama peserta", "upon": "Keterangan",
			"course-title": "Judul kelas", "completion-date": "Tanggal penyelesaian", "final-grade": "Nilai akhir",
			"signatory": "Penandatangan", "qr-code": "Kode QR", "certificate-code": "Kode sertifikat",
		},
	}
}

// defaultLayouts returns the layouts a new template starts from, worded in
// locale. The signatory is hidden until an editor fills it in.
func defaultLayouts(locale string) Layouts {
	w := wordingFor(locale)
	text := func(id string, key Key, static string, x, y, width, height float64, font Font, size float64, color string) Element {
		return Element{
			ID: id, Key: key, Label: w.names[id], StaticText: static,
			XPct: x, YPct: y, WidthPct: width, HeightPct: height,
			Font: font, FontSize: size, Color: color, Align: AlignCenter, Visible: true,
		}
	}
	hidden := func(e Element) Element {
		e.Visible = false
		return e
	}
	return Layouts{
		Landscape: []Element{
			text("heading", KeyCustomText, w.heading, 10, 13, 80, 9, FontSansBold, 40, defaultTextColor),
			text("awarded-to", KeyCustomText, w.awardedTo, 10, 27, 80, 5, FontSans, 13, mutedTextColor),
			text("student-name", KeyStudentName, "", 10, 33, 80, 15, FontSansBold, 34, defaultTextColor),
			text("upon", KeyCustomText, w.upon, 10, 49, 80, 5, FontSans, 13, mutedTextColor),
			text("course-title", KeyCourseTitle, "", 15, 54.5, 70, 9, FontSansBold, 20, defaultTextColor),
			text("completion-date", KeyCompletionDate, w.date, 20, 68.5, 60, 5, FontSans, 12, mutedTextColor),
			text("final-grade", KeyFinalGrade, w.grade, 22, 73, 56, 5, FontSans, 12, mutedTextColor),
			hidden(text("signatory", KeyCustomText, w.signatory, 7, 80, 30, 7, FontSans, 12, defaultTextColor)),
			text("qr-code", KeyQRCode, "", 79, 73, 10, 14, FontSans, 12, defaultTextColor),
			text("certificate-code", KeyCertificateCode, "", 71, 87.5, 26, 5, FontMono, 9, mutedTextColor),
		},
		Portrait: []Element{
			text("heading", KeyCustomText, w.heading, 10, 12, 80, 6, FontSansBold, 34, defaultTextColor),
			text("awarded-to", KeyCustomText, w.awardedTo, 10, 23, 80, 5, FontSans, 13, mutedTextColor),
			text("student-name", KeyStudentName, "", 10, 28, 80, 10, FontSansBold, 30, defaultTextColor),
			text("upon", KeyCustomText, w.upon, 10, 40, 80, 5, FontSans, 13, mutedTextColor),
			text("course-title", KeyCourseTitle, "", 12, 45, 76, 9, FontSansBold, 18, defaultTextColor),
			text("completion-date", KeyCompletionDate, w.date, 15, 57, 70, 5, FontSans, 12, mutedTextColor),
			text("final-grade", KeyFinalGrade, w.grade, 15, 61, 70, 5, FontSans, 12, mutedTextColor),
			text("qr-code", KeyQRCode, "", 42, 68, 16, 11.3, FontSans, 12, defaultTextColor),
			text("certificate-code", KeyCertificateCode, "", 20, 80, 60, 5, FontMono, 9, mutedTextColor),
			hidden(text("signatory", KeyCustomText, w.signatory, 25, 86, 50, 5, FontSans, 12, defaultTextColor)),
		},
	}
}

// defaultTemplate is the template of a course that stored none.
func defaultTemplate(course Course, locale string) Template {
	return Template{
		CourseID: course.ID,
		TemplateSettings: TemplateSettings{
			AutoIssue: true, Orientation: Landscape, CodePrefix: defaultPrefix,
			Elements: defaultLayouts(locale).Landscape, Transcript: defaultTranscript().withScale(locale),
		},
	}
}
