package theme

import (
	"bytes"
	"encoding/binary"
	"image"
	_ "image/jpeg" // register JPEG header decoding
	_ "image/png"  // register PNG header decoding
	"math"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	maxInstitutionNameLen    = 80
	maxInstitutionTaglineLen = 160
	maxLogoURLLen            = 2048
	maxLogoDimension         = 4096

	// Paper & Ink ink foregrounds used to validate surface/background legibility.
	lightInkHex  = "#1C1B18"
	lightTextHex = "#FAF9F6"
	darkInkHex   = "#F1EFEA"
	darkTextHex  = "#151513"

	minTextContrastRatio = 4.5
	minUIContrastRatio   = 3.0
)

var (
	hexColorPattern = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	// Strict UUID + raster extension only: blocks traversal, SVG, and arbitrary files.
	logoFilenamePattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(png|jpg|webp)$`)
)

func validText(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

func containsControlOrNewline(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsControl(r)
	})
}

// NormalizeAndValidate checks every field of cfg against strict anti-CSS-injection,
// URL safety, and WCAG 2.1 contrast rules.
func NormalizeAndValidate(cfg Config) (Config, error) {
	fields := map[string]string{}

	name := strings.TrimSpace(cfg.InstitutionName)
	switch {
	case name == "":
		fields["institution_name"] = "is required"
	case !validText(name) || containsControlOrNewline(name):
		fields["institution_name"] = "contains invalid characters"
	case utf8.RuneCountInString(name) > maxInstitutionNameLen:
		fields["institution_name"] = "must be at most 80 characters"
	}
	cfg.InstitutionName = name

	tagline := strings.TrimSpace(cfg.InstitutionTagline)
	switch {
	case !validText(tagline) || containsControlOrNewline(tagline):
		fields["institution_tagline"] = "contains invalid characters"
	case utf8.RuneCountInString(tagline) > maxInstitutionTaglineLen:
		fields["institution_tagline"] = "must be at most 160 characters"
	}
	cfg.InstitutionTagline = tagline

	logoURL, logoErr := validateLogoURL(cfg.LogoURL)
	if logoErr != "" {
		fields["logo_url"] = logoErr
	}
	cfg.LogoURL = logoURL

	switch cfg.RadiusPreset {
	case RadiusSharp, RadiusBalanced, RadiusSoft:
	default:
		fields["radius_preset"] = "must be sharp, balanced, or soft"
	}

	switch cfg.FontPreset {
	case FontEditorialSerif, FontModernSans, FontClassicAcademic:
	default:
		fields["font_preset"] = "must be editorial_serif, modern_sans, or classic_academic"
	}

	cfg.Light = validatePalette("light", cfg.Light, true, fields)
	cfg.Dark = validatePalette("dark", cfg.Dark, false, fields)

	if len(fields) > 0 {
		return Config{}, &apperr.ValidationError{Fields: fields}
	}
	return cfg, nil
}

// validateLogoURL accepts an empty URL, a local logo path returned by
// POST /api/v1/theme/logo, or a safe https:// URL. It blocks javascript:, data:,
// http:, embedded credentials, and raw SVG/HTML/JS URLs.
func validateLogoURL(raw string) (string, string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ""
	}
	if len(trimmed) > maxLogoURLLen || !validText(trimmed) || containsControlOrNewline(trimmed) || strings.ContainsAny(trimmed, " \t\r\n") {
		return "", "must be a valid https URL or uploaded logo path"
	}
	if strings.HasPrefix(trimmed, LogoURLPrefix) {
		filename := strings.TrimPrefix(trimmed, LogoURLPrefix)
		if !logoFilenamePattern.MatchString(filename) {
			return "", "must reference a valid uploaded logo asset"
		}
		return trimmed, ""
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", "must be a valid https URL or uploaded logo path"
	}
	if !strings.EqualFold(parsed.Scheme, "https") || parsed.Hostname() == "" || parsed.User != nil {
		return "", "must use https:// or an uploaded logo path"
	}
	ext := strings.ToLower(path.Ext(parsed.Path))
	switch ext {
	case ".svg", ".svgz", ".html", ".htm", ".xhtml", ".js", ".mjs", ".xml":
		return "", "raw SVG, HTML, and script URLs are not allowed"
	}
	return trimmed, ""
}

// ExtractLocalLogoKey returns the platform/storage object key when logoURL
// points at a locally uploaded logo asset.
func ExtractLocalLogoKey(logoURL string) (string, bool) {
	if !strings.HasPrefix(logoURL, LogoURLPrefix) {
		return "", false
	}
	filename := strings.TrimPrefix(logoURL, LogoURLPrefix)
	if !logoFilenamePattern.MatchString(filename) {
		return "", false
	}
	return LogoStoragePrefix + filename, true
}

// ValidateLogoFilename validates the {filename} path parameter for GET /api/v1/theme/logo/{filename}.
func ValidateLogoFilename(filename string) (storageKey string, contentType string, err error) {
	if !logoFilenamePattern.MatchString(filename) {
		return "", "", apperr.Invalid("filename", "is not a valid logo asset")
	}
	switch strings.ToLower(path.Ext(filename)) {
	case ".png":
		return LogoStoragePrefix + filename, "image/png", nil
	case ".jpg":
		return LogoStoragePrefix + filename, "image/jpeg", nil
	case ".webp":
		return LogoStoragePrefix + filename, "image/webp", nil
	default:
		return "", "", apperr.Invalid("filename", "is not a supported image format")
	}
}

// ValidateLogoImage inspects raw uploaded bytes and guarantees a real PNG, JPEG,
// or WebP image within size and dimension limits (never SVG or HTML/JS).
func ValidateLogoImage(data []byte) (ext string, contentType string, err error) {
	if len(data) == 0 {
		return "", "", apperr.Invalid("file", "must not be empty")
	}
	if len(data) > MaxLogoSize {
		return "", "", apperr.Invalid("file", "must not be larger than 2 MiB")
	}

	detected := http.DetectContentType(data)
	switch detected {
	case "image/png":
		cfg, format, decodeErr := image.DecodeConfig(bytes.NewReader(data))
		if decodeErr != nil || format != "png" || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxLogoDimension || cfg.Height > maxLogoDimension {
			return "", "", apperr.Invalid("file", "is not a valid PNG image")
		}
		return "png", "image/png", nil
	case "image/jpeg":
		cfg, format, decodeErr := image.DecodeConfig(bytes.NewReader(data))
		if decodeErr != nil || format != "jpeg" || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxLogoDimension || cfg.Height > maxLogoDimension {
			return "", "", apperr.Invalid("file", "is not a valid JPEG image")
		}
		return "jpg", "image/jpeg", nil
	case "image/webp":
		if !validWebPHeader(data) {
			return "", "", apperr.Invalid("file", "is not a valid WebP image")
		}
		return "webp", "image/webp", nil
	default:
		return "", "", apperr.Invalid("file", "must be a PNG, JPEG, or WebP image")
	}
}

// validWebPHeader verifies RIFF/WEBP container bounds and VP8/VP8L/VP8X chunk
// dimensions without needing external codecs.
func validWebPHeader(data []byte) bool {
	if len(data) < 20 {
		return false
	}
	if string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return false
	}
	riffSize := binary.LittleEndian.Uint32(data[4:8])
	if uint64(riffSize)+8 > uint64(len(data)) {
		return false
	}
	chunk := string(data[12:16])
	switch chunk {
	case "VP8 ":
		// Lossy WebP bitstream starts with 3-byte frame tag + 0x9D 0x01 0x2A sync code.
		if len(data) < 30 || data[23] != 0x9d || data[24] != 0x01 || data[25] != 0x2a {
			return false
		}
		w := int(binary.LittleEndian.Uint16(data[26:28]) & 0x3fff)
		h := int(binary.LittleEndian.Uint16(data[28:30]) & 0x3fff)
		return w > 0 && h > 0 && w <= maxLogoDimension && h <= maxLogoDimension
	case "VP8L":
		// Lossless WebP starts with 0x2f signature followed by packed 14-bit w-1, h-1.
		if len(data) < 25 || data[20] != 0x2f {
			return false
		}
		bits := binary.LittleEndian.Uint32(data[21:25])
		w := int(bits&0x3fff) + 1
		h := int((bits>>14)&0x3fff) + 1
		return w > 0 && h > 0 && w <= maxLogoDimension && h <= maxLogoDimension
	case "VP8X":
		// Extended WebP stores 24-bit canvas width-1 and height-1 at offsets 24..29.
		if len(data) < 30 {
			return false
		}
		w := (int(data[24]) | int(data[25])<<8 | int(data[26])<<16) + 1
		h := (int(data[27]) | int(data[28])<<8 | int(data[29])<<16) + 1
		return w > 0 && h > 0 && w <= maxLogoDimension && h <= maxLogoDimension
	default:
		return false
	}
}

func validatePalette(prefix string, p Palette, isLight bool, fields map[string]string) Palette {
	checkHex := func(name, value string) (string, bool) {
		trimmed := strings.TrimSpace(value)
		if !hexColorPattern.MatchString(trimmed) {
			fields[prefix+"."+name] = "must be a 6-digit hex color such as #1F4E46"
			return trimmed, false
		}
		return strings.ToUpper(trimmed), true
	}

	var okPrimary, okPrimaryHover, okAccent, okBg, okSurface bool
	p.Primary, okPrimary = checkHex("primary", p.Primary)
	p.PrimaryHover, okPrimaryHover = checkHex("primary_hover", p.PrimaryHover)
	p.Accent, okAccent = checkHex("accent", p.Accent)
	p.Bg, okBg = checkHex("bg", p.Bg)
	p.Surface, okSurface = checkHex("surface", p.Surface)

	inkHex := darkInkHex
	if isLight {
		inkHex = lightInkHex
	}

	if okBg && ContrastRatio(p.Bg, inkHex) < minTextContrastRatio {
		if isLight {
			fields[prefix+".bg"] = "must stay light enough for >= 4.5:1 text contrast"
		} else {
			fields[prefix+".bg"] = "must stay dark enough for >= 4.5:1 text contrast"
		}
	}
	if okSurface && ContrastRatio(p.Surface, inkHex) < minTextContrastRatio {
		if isLight {
			fields[prefix+".surface"] = "must stay light enough for >= 4.5:1 text contrast"
		} else {
			fields[prefix+".surface"] = "must stay dark enough for >= 4.5:1 text contrast"
		}
	}

	if okPrimary {
		bestFg := max(ContrastRatio(p.Primary, lightTextHex), ContrastRatio(p.Primary, darkTextHex))
		if bestFg < minTextContrastRatio {
			fields[prefix+".primary"] = "must reach >= 4.5:1 button label contrast"
		} else if okSurface && ContrastRatio(p.Primary, p.Surface) < minUIContrastRatio {
			fields[prefix+".primary"] = "must have at least 3.0:1 contrast against surface"
		}
	}
	if okPrimaryHover {
		bestFg := max(ContrastRatio(p.PrimaryHover, lightTextHex), ContrastRatio(p.PrimaryHover, darkTextHex))
		if bestFg < minTextContrastRatio {
			fields[prefix+".primary_hover"] = "must reach >= 4.5:1 button label contrast"
		} else if okSurface && ContrastRatio(p.PrimaryHover, p.Surface) < minUIContrastRatio {
			fields[prefix+".primary_hover"] = "must have at least 3.0:1 contrast against surface"
		}
	}
	if okAccent && okSurface && ContrastRatio(p.Accent, p.Surface) < minUIContrastRatio {
		fields[prefix+".accent"] = "must have at least 3.0:1 contrast against surface"
	}

	return p
}

// ContrastRatio returns the WCAG 2.1 contrast ratio between two #RRGGBB colors
// in the range [1.0, 21.0].
func ContrastRatio(hexA, hexB string) float64 {
	lumA := relativeLuminance(hexA)
	lumB := relativeLuminance(hexB)
	hi := max(lumA, lumB)
	lo := min(lumA, lumB)
	return (hi + 0.05) / (lo + 0.05)
}

func relativeLuminance(hexColor string) float64 {
	r, g, b := parseHexRGB(hexColor)
	return 0.2126*linearizeChannel(r) + 0.7152*linearizeChannel(g) + 0.0722*linearizeChannel(b)
}

func parseHexRGB(hexColor string) (r, g, b uint8) {
	if len(hexColor) != 7 || hexColor[0] != '#' {
		return 0, 0, 0
	}
	return hexByte(hexColor[1], hexColor[2]),
		hexByte(hexColor[3], hexColor[4]),
		hexByte(hexColor[5], hexColor[6])
}

func hexByte(hi, lo byte) uint8 {
	return hexNibble(hi)<<4 | hexNibble(lo)
}

func hexNibble(b byte) uint8 {
	switch {
	case b >= '0' && b <= '9':
		return b - '0'
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10
	default:
		return 0
	}
}

func linearizeChannel(channel uint8) float64 {
	sRGB := float64(channel) / 255.0
	if sRGB <= 0.04045 {
		return sRGB / 12.92
	}
	return math.Pow((sRGB+0.055)/1.055, 2.4)
}
