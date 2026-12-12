package theme

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func TestDefaultPassesValidationAndHasDeterministicETag(t *testing.T) {
	t.Parallel()

	def := Default()
	got, err := NormalizeAndValidate(def)
	if err != nil {
		t.Fatalf("Default() should be valid, got: %v", err)
	}
	if got.InstitutionName != "elgo-lms" {
		t.Errorf("institution_name = %q, want elgo-lms", got.InstitutionName)
	}
	if def.ETag() != Default().ETag() {
		t.Errorf("ETag not deterministic: %q vs %q", def.ETag(), Default().ETag())
	}
}

func TestCuratedAcademicPresetsPassValidation(t *testing.T) {
	t.Parallel()

	presets := []struct {
		name  string
		light Palette
		dark  Palette
		font  FontPreset
		rad   RadiusPreset
	}{
		{
			name:  "paper-and-ink",
			light: Palette{Primary: "#1F4E46", PrimaryHover: "#183D37", Accent: "#D97736", Bg: "#FAF9F6", Surface: "#FFFFFF"},
			dark:  Palette{Primary: "#4F9A8B", PrimaryHover: "#5EAB9C", Accent: "#E5945A", Bg: "#151513", Surface: "#1D1D1A"},
			font:  FontEditorialSerif,
			rad:   RadiusBalanced,
		},
		{
			name:  "oxford-navy",
			light: Palette{Primary: "#1E3A5F", PrimaryHover: "#162C49", Accent: "#B47B2B", Bg: "#F9F9F7", Surface: "#FFFFFF"},
			dark:  Palette{Primary: "#6FA0D8", PrimaryHover: "#83B0E2", Accent: "#DFAA55", Bg: "#141618", Surface: "#1C1F22"},
			font:  FontClassicAcademic,
			rad:   RadiusSharp,
		},
		{
			name:  "botanical-sage",
			light: Palette{Primary: "#3A5A40", PrimaryHover: "#2E4833", Accent: "#C06C3E", Bg: "#F7F8F4", Surface: "#FFFFFF"},
			dark:  Palette{Primary: "#7EAD84", PrimaryHover: "#90BC96", Accent: "#E29264", Bg: "#141614", Surface: "#1C1F1C"},
			font:  FontEditorialSerif,
			rad:   RadiusSoft,
		},
		{
			name:  "terracotta-library",
			light: Palette{Primary: "#8C3B2B", PrimaryHover: "#702E21", Accent: "#B87324", Bg: "#FBF8F5", Surface: "#FFFFFF"},
			dark:  Palette{Primary: "#DF8673", PrimaryHover: "#E79988", Accent: "#E2A354", Bg: "#181413", Surface: "#211C1A"},
			font:  FontModernSans,
			rad:   RadiusBalanced,
		},
	}

	for _, preset := range presets {
		t.Run(preset.name, func(t *testing.T) {
			t.Parallel()
			cfg := Default()
			cfg.Light = preset.light
			cfg.Dark = preset.dark
			cfg.FontPreset = preset.font
			cfg.RadiusPreset = preset.rad
			if _, err := NormalizeAndValidate(cfg); err != nil {
				t.Fatalf("preset %s failed validation: %v", preset.name, err)
			}
		})
	}
}

func TestNormalizeAndValidateRejectsUnsafeInputs(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		mutate    func(*Config)
		wantField string
	}{
		{
			name:      "empty institution name",
			mutate:    func(c *Config) { c.InstitutionName = "   " },
			wantField: "institution_name",
		},
		{
			name:      "institution name too long",
			mutate:    func(c *Config) { c.InstitutionName = strings.Repeat("A", 81) },
			wantField: "institution_name",
		},
		{
			name:      "institution tagline with newline",
			mutate:    func(c *Config) { c.InstitutionTagline = "line1\nline2" },
			wantField: "institution_tagline",
		},
		{
			name:      "javascript logo url",
			mutate:    func(c *Config) { c.LogoURL = "javascript:alert(1)" },
			wantField: "logo_url",
		},
		{
			name:      "data html logo url",
			mutate:    func(c *Config) { c.LogoURL = "data:text/html,<script>alert(1)</script>" },
			wantField: "logo_url",
		},
		{
			name:      "data svg logo url",
			mutate:    func(c *Config) { c.LogoURL = "data:image/svg+xml,<svg onload=alert(1)/>" },
			wantField: "logo_url",
		},
		{
			name:      "https svg logo url",
			mutate:    func(c *Config) { c.LogoURL = "https://cdn.example.edu/brand/logo.svg" },
			wantField: "logo_url",
		},
		{
			name:      "insecure http logo url",
			mutate:    func(c *Config) { c.LogoURL = "http://cdn.example.edu/logo.png" },
			wantField: "logo_url",
		},
		{
			name:      "traversal local logo url",
			mutate:    func(c *Config) { c.LogoURL = "/api/v1/theme/logo/../../etc/passwd.png" },
			wantField: "logo_url",
		},
		{
			name:      "css injection in primary hex",
			mutate:    func(c *Config) { c.Light.Primary = "#1F4E46; background: url(https://evil.test)" },
			wantField: "light.primary",
		},
		{
			name:      "3-digit hex rejected",
			mutate:    func(c *Config) { c.Light.Accent = "#f60" },
			wantField: "light.accent",
		},
		{
			name:      "rgb css function rejected",
			mutate:    func(c *Config) { c.Dark.Bg = "rgb(21,21,19)" },
			wantField: "dark.bg",
		},
		{
			name:      "raw font css rejected",
			mutate:    func(c *Config) { c.FontPreset = FontPreset("Comic Sans MS; background:red") },
			wantField: "font_preset",
		},
		{
			name:      "invalid radius preset",
			mutate:    func(c *Config) { c.RadiusPreset = RadiusPreset("999px") },
			wantField: "radius_preset",
		},
		{
			name:      "dark bg in light mode fails contrast",
			mutate:    func(c *Config) { c.Light.Bg = "#111111" },
			wantField: "light.bg",
		},
		{
			name:      "light surface in dark mode fails contrast",
			mutate:    func(c *Config) { c.Dark.Surface = "#F8F8F8" },
			wantField: "dark.surface",
		},
		{
			name:      "white primary on white surface fails UI contrast",
			mutate:    func(c *Config) { c.Light.Primary = "#F7F7F7" },
			wantField: "light.primary",
		},
		{
			name:      "low contrast accent against light surface",
			mutate:    func(c *Config) { c.Light.Accent = "#EFEFEF" },
			wantField: "light.accent",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := Default()
			tc.mutate(&cfg)
			_, err := NormalizeAndValidate(cfg)
			if !errors.Is(err, apperr.ErrValidation) {
				t.Fatalf("expected ErrValidation, got %v", err)
			}
			var valErr *apperr.ValidationError
			if !errors.As(err, &valErr) {
				t.Fatalf("expected *apperr.ValidationError, got %T", err)
			}
			if _, ok := valErr.Fields[tc.wantField]; !ok {
				t.Errorf("expected error on field %q, got fields: %v", tc.wantField, valErr.Fields)
			}
		})
	}
}

func TestNormalizeAndValidateAcceptsValidLogoURLs(t *testing.T) {
	t.Parallel()

	validURLs := []string{
		"",
		"https://cdn.kampus.ac.id/assets/crest.png",
		"https://cdn.kampus.ac.id/assets/crest.webp?v=2",
		"/api/v1/theme/logo/01900000-0000-7000-8000-000000000001.png",
		"/api/v1/theme/logo/01900000-0000-7000-8000-000000000002.webp",
	}

	for _, raw := range validURLs {
		cfg := Default()
		cfg.LogoURL = raw
		got, err := NormalizeAndValidate(cfg)
		if err != nil {
			t.Errorf("expected logo URL %q to be valid, got %v", raw, err)
		}
		if got.LogoURL != raw {
			t.Errorf("logo_url = %q, want %q", got.LogoURL, raw)
		}
	}
}

func TestValidateLogoImage(t *testing.T) {
	t.Parallel()

	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{R: 31, G: 78, B: 70, A: 255})

	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	var jpgBuf bytes.Buffer
	if err := jpeg.Encode(&jpgBuf, img, nil); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	webpBuf := minimalValidLosslessWebP()

	if img, err := ValidateLogoImage(pngBuf.Bytes()); err != nil || img.Ext != "png" || img.ContentType != "image/png" {
		t.Errorf("png = (%+v, %v)", img, err)
	}
	if img, err := ValidateLogoImage(jpgBuf.Bytes()); err != nil || img.Ext != "jpg" || img.ContentType != "image/jpeg" {
		t.Errorf("jpeg = (%+v, %v)", img, err)
	}
	if img, err := ValidateLogoImage(webpBuf); err != nil || img.Ext != "webp" || img.ContentType != "image/webp" {
		t.Errorf("webp = (%+v, %v)", img, err)
	}

	invalidPayloads := [][]byte{
		{},
		[]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		[]byte(`<html><body>not an image</body></html>`),
		append([]byte("\x89PNG\r\n\x1a\n"), []byte("corrupted")...),
		bytes.Repeat([]byte{0x00}, MaxLogoSize+1),
	}
	for i, payload := range invalidPayloads {
		if _, err := ValidateLogoImage(payload); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("invalid payload %d expected ErrValidation, got %v", i, err)
		}
	}
}

func TestValidateLogoFilename(t *testing.T) {
	t.Parallel()

	key, ct, err := ValidateLogoFilename("01900000-0000-7000-8000-000000000001.png")
	if err != nil || key != "theme/logos/01900000-0000-7000-8000-000000000001.png" || ct != "image/png" {
		t.Fatalf("valid filename failed: (%q, %q, %v)", key, ct, err)
	}

	bad := []string{
		"logo.png",
		"01900000-0000-7000-8000-000000000001.svg",
		"../secret.png",
		"01900000-0000-7000-8000-000000000001.png/../../x",
	}
	for _, name := range bad {
		if _, _, err := ValidateLogoFilename(name); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("filename %q expected ErrValidation, got %v", name, err)
		}
	}
}

func TestETagMatches(t *testing.T) {
	t.Parallel()

	current := `"abcdef123456"`
	if !etagMatches(`"abcdef123456"`, current) {
		t.Error("exact match failed")
	}
	if !etagMatches(`W/"abcdef123456"`, current) {
		t.Error("weak match failed")
	}
	if !etagMatches(`"other", "abcdef123456"`, current) {
		t.Error("comma list match failed")
	}
	if !etagMatches(`*`, current) {
		t.Error("wildcard match failed")
	}
	if etagMatches(`"different"`, current) {
		t.Error("mismatch should return false")
	}
}

// minimalValidLosslessWebP crafts a valid 1x1 VP8L WebP container header for testing.
func minimalValidLosslessWebP() []byte {
	out := make([]byte, 0, 26)
	out = append(out, "RIFF"...)
	// 4 (WEBP) + 4 (VP8L) + 4 (chunk size=5) + 5 (VP8L payload) + 1 padding = 18
	out = binary.LittleEndian.AppendUint32(out, 18)
	out = append(out, "WEBP"...)
	out = append(out, "VP8L"...)
	out = binary.LittleEndian.AppendUint32(out, 5)
	out = append(out, 0x2f) // VP8L signature
	// width-1=0 (1px), height-1=0 (1px)
	out = binary.LittleEndian.AppendUint32(out, 0)
	out = append(out, 0x00) // chunk padding
	return out
}
