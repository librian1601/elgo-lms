package certificate

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imagecheck"
)

func validElement() Element {
	return Element{
		ID: "name", Key: KeyStudentName, XPct: 10, YPct: 20, WidthPct: 80, HeightPct: 10,
		Font: FontSans, FontSize: 24, Color: "#1f2933", Align: AlignCenter, Visible: true,
	}
}

func validSettings() TemplateSettings {
	return TemplateSettings{
		Orientation: Landscape, CodePrefix: "elgo", Elements: []Element{validElement()}, Transcript: defaultTranscript(),
	}
}

func TestNormalizeSettings(t *testing.T) {
	t.Parallel()
	withElement := func(change func(*Element)) func(*TemplateSettings) {
		return func(s *TemplateSettings) { change(&s.Elements[0]) }
	}
	tests := []struct {
		name   string
		change func(*TemplateSettings)
		field  string // empty when the settings are valid
	}{
		{"valid", func(*TemplateSettings) {}, ""},
		{"no elements", func(s *TemplateSettings) { s.Elements = nil }, ""},
		{"final letter", withElement(func(e *Element) { e.Key = KeyFinalLetter }), ""},
		{"final predicate", withElement(func(e *Element) { e.Key = KeyFinalPredicate }), ""},
		{"unknown transcript mode", func(s *TemplateSettings) { s.Transcript.Mode = "" }, "transcript_config.mode"},
		{"edges of the page", withElement(func(e *Element) { e.XPct, e.YPct, e.WidthPct = 0, 100, 100 }), ""},
		{"custom text on two lines", withElement(func(e *Element) { e.Key, e.StaticText = KeyCustomText, "Rector\r\nUniversity" }), ""},
		{"unknown orientation", func(s *TemplateSettings) { s.Orientation = "square" }, "orientation"},
		{"empty prefix", func(s *TemplateSettings) { s.CodePrefix = " " }, "code_prefix"},
		{"long prefix", func(s *TemplateSettings) { s.CodePrefix = strings.Repeat("A", 17) }, "code_prefix"},
		{"prefix with a hyphen", func(s *TemplateSettings) { s.CodePrefix = "EL-GO" }, "code_prefix"},
		{"long title", func(s *TemplateSettings) { s.Title = strings.Repeat("a", MaxTitleRunes+1) }, "title"},
		{"unknown placeholder", withElement(func(e *Element) { e.Key = "{{email}}" }), "elements[0].key"},
		{"empty id", withElement(func(e *Element) { e.ID = "" }), "elements[0].id"},
		{"id with markup", withElement(func(e *Element) { e.ID = "<b>" }), "elements[0].id"},
		{"x below the page", withElement(func(e *Element) { e.XPct = -0.1 }), "elements[0].x_pct"},
		{"y past the page", withElement(func(e *Element) { e.YPct = 100.5 }), "elements[0].y_pct"},
		{"x is not a number", withElement(func(e *Element) { e.XPct = math.NaN() }), "elements[0].x_pct"},
		{"too narrow", withElement(func(e *Element) { e.WidthPct = 4 }), "elements[0].width_pct"},
		{"past the right edge", withElement(func(e *Element) { e.XPct, e.WidthPct = 50, 60 }), "elements[0].width_pct"},
		{"too low", withElement(func(e *Element) { e.HeightPct = 101 }), "elements[0].height_pct"},
		{"tiny font", withElement(func(e *Element) { e.FontSize = 7 }), "elements[0].font_size"},
		{"huge font", withElement(func(e *Element) { e.FontSize = 73 }), "elements[0].font_size"},
		{"unknown font", withElement(func(e *Element) { e.Font = "comic" }), "elements[0].font_family"},
		{"unknown alignment", withElement(func(e *Element) { e.Align = "justify" }), "elements[0].align"},
		{"named color", withElement(func(e *Element) { e.Color = "red" }), "elements[0].color"},
		{"short color", withElement(func(e *Element) { e.Color = "#FFF" }), "elements[0].color"},
		{"color with a tail", withElement(func(e *Element) { e.Color = "#1F2933;" }), "elements[0].color"},
		{"blank custom text", withElement(func(e *Element) { e.Key, e.StaticText = KeyCustomText, " \n" }), "elements[0].static_text"},
		{"long custom text", withElement(func(e *Element) { e.Key, e.StaticText = KeyCustomText, strings.Repeat("é", 201) }), "elements[0].static_text"},
		{"control character", withElement(func(e *Element) { e.StaticText = "a\x00b" }), "elements[0].static_text"},
		{"text on a QR code", withElement(func(e *Element) { e.Key, e.StaticText = KeyQRCode, "scan" }), "elements[0].static_text"},
		{"repeated id", func(s *TemplateSettings) { s.Elements = append(s.Elements, s.Elements[0]) }, "elements[1].id"},
		{"too many elements", func(s *TemplateSettings) { s.Elements = make([]Element, MaxElements+1) }, "elements"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			in := validSettings()
			tc.change(&in)
			out, err := normalizeSettings(in)
			if tc.field == "" {
				if err != nil {
					t.Fatalf("normalizeSettings: %v", err)
				}
				if out.CodePrefix != "ELGO" {
					t.Errorf("prefix = %q, want upper case", out.CodePrefix)
				}
				if len(out.Elements) > 0 && out.Elements[0].Color != "#1F2933" {
					t.Errorf("color = %q, want upper case", out.Elements[0].Color)
				}
				return
			}
			var invalid *apperr.ValidationError
			if !errors.As(err, &invalid) {
				t.Fatalf("error = %v, want a validation error", err)
			}
			if _, named := invalid.Fields[tc.field]; !named {
				t.Errorf("fields = %v, want %s", invalid.Fields, tc.field)
			}
		})
	}
}

func TestDefaultLayoutsAreValid(t *testing.T) {
	t.Parallel()
	for _, locale := range []string{LocaleID, LocaleEN} {
		layouts := defaultLayouts(locale)
		for _, orientation := range []Orientation{Landscape, Portrait} {
			elements := layouts.For(orientation)
			normalized, err := normalizeElements(elements)
			if err != nil {
				t.Fatalf("%s %s: %v", locale, orientation, err)
			}
			visible := map[Key]bool{}
			for i, element := range normalized {
				if element != elements[i] {
					t.Errorf("%s %s: %s changes when it is stored", locale, orientation, element.ID)
				}
				if element.Label == "" {
					t.Errorf("%s %s: %s has no label", locale, orientation, element.ID)
				}
				visible[element.Key] = visible[element.Key] || element.Visible
			}
			for _, key := range []Key{KeyStudentName, KeyCourseTitle, KeyCompletionDate, KeyFinalGrade, KeyCertificateCode, KeyQRCode} {
				if !visible[key] {
					t.Errorf("%s %s: %s is missing", locale, orientation, key)
				}
			}
		}
	}
}

func TestNewCode(t *testing.T) {
	t.Parallel()
	const count = 5000
	seen := make(map[string]bool, count)
	for range count {
		code, err := newCode("ELGO", 2026)
		if err != nil {
			t.Fatalf("newCode: %v", err)
		}
		if !strings.HasPrefix(code, "ELGO-2026-") || len(code) != len("ELGO-2026-")+codeRandomLength {
			t.Fatalf("code = %q", code)
		}
		if strings.ContainsAny(code[len("ELGO-2026-"):], "0O1I") {
			t.Fatalf("code %q has a character that is easy to confuse", code)
		}
		if seen[code] {
			t.Fatalf("code %q was generated twice", code)
		}
		seen[code] = true
		if normalized, ok := normalizeCode("  " + strings.ToLower(code) + "\n"); !ok || normalized != code {
			t.Fatalf("normalizeCode(%q) = %q, %v", code, normalized, ok)
		}
	}
}

func TestNormalizeCodeRefusesOtherText(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{
		"", "ELGO", SampleCode, "ELGO-2026-ABCDEFG", "ELGO-2026-ABCDEFG0", "ELGO-26-ABCDEFGH",
		"ELGO-2026-ABCDEFGHJ", "EL GO-2026-ABCDEFGH", "' OR 1=1 --",
	} {
		if code, ok := normalizeCode(raw); ok {
			t.Errorf("normalizeCode(%q) accepted %q", raw, code)
		}
	}
}

// ---- images and PDF ----

func pngImage(t *testing.T, fill color.Color, width, height int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.Set(x, y, fill)
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatalf("encode: %v", err)
	}
	return out.Bytes()
}

func jpegImage(t *testing.T, width, height int) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := jpeg.Encode(&out, image.NewRGBA(image.Rect(0, 0, width, height)), nil); err != nil {
		t.Fatalf("encode: %v", err)
	}
	return out.Bytes()
}

func deepPNG(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, image.NewRGBA64(image.Rect(0, 0, 20, 10))); err != nil {
		t.Fatalf("encode: %v", err)
	}
	return out.Bytes()
}

func TestCheckBackground(t *testing.T) {
	t.Parallel()
	opaque := pngImage(t, color.NRGBA{R: 200, G: 220, B: 240, A: 255}, 40, 20)
	damaged := bytes.Clone(opaque)
	for i := pngHeaderLength + 8; i < len(damaged)-16; i++ {
		damaged[i] ^= 0x5A // the header stays valid, the pixels do not
	}
	tests := []struct {
		name string
		raw  []byte
		mime string // empty when it must be refused
	}{
		{"png", opaque, mimePNG},
		{"jpeg", jpegImage(t, 40, 20), mimeJPEG},
		{"transparent png", pngImage(t, color.NRGBA{R: 10, A: 90}, 40, 20), mimePNG},
		{"16 bit png", deepPNG(t), mimePNG},
		{"empty", nil, ""},
		{"svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), ""},
		{"svgz", []byte("\x1f\x8b\x08\x00\x00\x00\x00\x00"), ""},
		{"webp", []byte("RIFF\x24\x00\x00\x00WEBPVP8 \x18\x00\x00\x000\x01\x00\x9d\x01\x2a\x01\x00\x01\x00"), ""},
		{"gif", []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00"), ""},
		{"damaged png", damaged, ""},
		{"truncated png", opaque[:len(opaque)/2], ""},
		{"truncated jpeg", jpegImage(t, 40, 20)[:120], ""},
		{"too wide", pngImage(t, color.White, maxBackgroundDimension+1, 1), ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			img, err := checkBackground(tc.raw)
			if tc.mime == "" {
				var invalid *apperr.ValidationError
				if !errors.As(err, &invalid) || invalid.Fields[imagecheck.Field] == "" {
					t.Fatalf("error = %v, want a validation error on %s", err, imagecheck.Field)
				}
				return
			}
			if err != nil {
				t.Fatalf("checkBackground: %v", err)
			}
			if img.ContentType != tc.mime || img.Width == 0 || img.Height == 0 {
				t.Errorf("image = %s %dx%d", img.ContentType, img.Width, img.Height)
			}
			// Whatever is accepted must be embeddable.
			p := samplePage(Landscape)
			p.Background, p.BackgroundMime = img.Data, img.ContentType
			assertPDF(t, p)
		})
	}
}

func samplePage(orientation Orientation) page {
	return page{
		Title: "Sertifikat", Orientation: orientation, Elements: defaultLayouts(LocaleID).For(orientation),
		RecipientName: "Siti Nurhaliza Putri", CourseTitle: "Pengantar Ilmu Perpustakaan", InstitutionName: "Universitas Contoh",
		CompletionDay: time.Date(2026, time.December, 29, 0, 0, 0, 0, time.UTC), FinalGrade: "92.50%",
		FinalLetter: "A", FinalPredicate: "Sangat Baik",
		Code: "ELGO-2026-7KQ2MX9D", VerifyURL: "https://lms.example.ac.id/certificates/verify/ELGO-2026-7KQ2MX9D",
		IssuedAt: time.Date(2026, time.December, 29, 3, 0, 0, 0, time.UTC), Locale: LocaleID,
	}
}

func assertPDF(t *testing.T, p page) []byte {
	t.Helper()
	content, err := renderPDF(p)
	if err != nil {
		t.Fatalf("renderPDF: %v", err)
	}
	if !bytes.HasPrefix(content, []byte("%PDF-")) || !bytes.Contains(content[len(content)-32:], []byte("%%EOF")) {
		t.Fatalf("not a complete PDF: %d bytes, starts with %q", len(content), content[:min(len(content), 8)])
	}
	if pages := bytes.Count(content, []byte("/Type /Page\n")); pages != 1 {
		t.Errorf("pages = %d, want 1", pages)
	}
	return content
}

func TestRenderPDF(t *testing.T) {
	t.Parallel()
	backgrounds := map[string]struct {
		raw  []byte
		mime string
	}{
		"frame": {}, "png": {pngImage(t, color.NRGBA{R: 240, G: 240, B: 230, A: 255}, 60, 40), mimePNG},
		"jpeg": {jpegImage(t, 60, 40), mimeJPEG},
	}
	for _, orientation := range []Orientation{Landscape, Portrait} {
		for name, background := range backgrounds {
			t.Run(string(orientation)+" "+name, func(t *testing.T) {
				t.Parallel()
				p := samplePage(orientation)
				p.Background, p.BackgroundMime = background.raw, background.mime
				content := assertPDF(t, p)
				box := "/MediaBox [0 0 841.89 595.28]"
				if orientation == Portrait {
					box = "/MediaBox [0 0 595.28 841.89]"
				}
				if !bytes.Contains(content, []byte(box)) {
					t.Errorf("page size is not %s", box)
				}
				again := assertPDF(t, p)
				if !bytes.Equal(content, again) {
					t.Error("the same certificate rendered differently")
				}
				p.Revoked = true
				if bytes.Equal(content, assertPDF(t, p)) {
					t.Error("a revoked certificate looks like a valid one")
				}
			})
		}
	}
}

func TestRenderPDFWithUnusualText(t *testing.T) {
	t.Parallel()
	names := map[string]string{
		"long":           strings.Repeat("Raden Mas Aryo Kusumonegoro ", 12),
		"one long word":  strings.Repeat("Wolfeschlegelsteinhausenbergerdorff", 8),
		"accents":        "Łukasz Żółć Ñandú Øystein Çağrı Đặng",
		"cyrillic greek": "Дмитрий Шостакович Ελευθερία",
		"other scripts":  "محمد 王小明 สมชาย ꦧꦱꦗꦮ",
		"emoji":          "Budi 🎓👩‍🎓",
		"invalid utf-8":  "Budi \xff\xfe Santoso",
		"controls":       "Budi\x00\x07\tSantoso\u202e",
		"blank":          "",
	}
	for name, text := range names {
		for _, orientation := range []Orientation{Landscape, Portrait} {
			t.Run(name+" "+string(orientation), func(t *testing.T) {
				t.Parallel()
				p := samplePage(orientation)
				p.RecipientName, p.CourseTitle, p.InstitutionName, p.Title = text, text, text, text
				assertPDF(t, p)
			})
		}
	}
}

func TestRenderPDFKeepsQRCodeOnThePage(t *testing.T) {
	t.Parallel()
	for _, orientation := range []Orientation{Landscape, Portrait} {
		p := samplePage(orientation)
		p.Elements = []Element{
			{ID: "corner", Key: KeyQRCode, XPct: 95, YPct: 100, WidthPct: 5, HeightPct: 5, Visible: true},
			{ID: "huge", Key: KeyQRCode, XPct: 0, YPct: 90, WidthPct: 100, HeightPct: 5, Visible: true},
		}
		assertPDF(t, p)
	}
}

func TestWrapText(t *testing.T) {
	t.Parallel()
	perRune := func(s string) float64 { return float64(len([]rune(s))) }
	tests := []struct {
		name, text string
		width      float64
		want       []string
	}{
		{"fits", "Budi Santoso", 12, []string{"Budi Santoso"}},
		{"breaks at a space", "Budi Santoso", 11, []string{"Budi", "Santoso"}},
		{"keeps line breaks", "Rektor\nUniversitas", 20, []string{"Rektor", "Universitas"}},
		{"collapses spaces", "Budi   Santoso", 20, []string{"Budi Santoso"}},
		{"breaks a long word", "abcdefgh ij", 3, []string{"abc", "def", "gh", "ij"}},
		{"never loses a rune", "é", 0.5, []string{"é"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := wrapText(tc.text, tc.width, perRune)
			if strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Errorf("wrapText = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestElementText(t *testing.T) {
	t.Parallel()
	p := samplePage(Landscape)
	english := p
	english.Locale = LocaleEN
	ungraded := p
	ungraded.FinalGrade, ungraded.FinalLetter = "", ""
	tests := []struct {
		name    string
		page    page
		element Element
		want    string
	}{
		{"date in Indonesian", p, Element{Key: KeyCompletionDate, StaticText: "Selesai "}, "Selesai 29 Desember 2026"},
		{"date in English", english, Element{Key: KeyCompletionDate}, "29 December 2026"},
		{"grade", p, Element{Key: KeyFinalGrade, StaticText: "Nilai: "}, "Nilai: 92.50%"},
		{"no text without a grade", ungraded, Element{Key: KeyFinalGrade, StaticText: "Nilai: "}, ""},
		{"letter", p, Element{Key: KeyFinalLetter, StaticText: "Huruf: "}, "Huruf: A"},
		{"predicate", p, Element{Key: KeyFinalPredicate}, "Sangat Baik"},
		{"no letter without a grade", ungraded, Element{Key: KeyFinalLetter, StaticText: "Huruf: "}, ""},
		{"custom text", p, Element{Key: KeyCustomText, StaticText: "Rektor"}, "Rektor"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := elementText(tc.page, tc.element); got != tc.want {
				t.Errorf("elementText = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCompletionDayUsesTheRecipientsTimeZone(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, time.December, 31, 18, 30, 0, 0, time.UTC)
	for zone, want := range map[string]string{"Asia/Jakarta": "2027-01-01", "UTC": "2026-12-31", "Not/AZone": "2026-12-31"} {
		c := Certificate{CompletionDate: at, Print: PrintSettings{TimeZone: zone}}
		if got := c.CompletionDay().Format(time.DateOnly); got != want {
			t.Errorf("%s: day = %s, want %s", zone, got, want)
		}
	}
}
