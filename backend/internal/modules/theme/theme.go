// Package theme manages institution branding, curated semantic design tokens,
// and safe uploaded logos loaded at SPA boot.
package theme

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"time"
)

const (
	// SettingKeyActiveTheme is the singleton row key in institution_settings.
	SettingKeyActiveTheme = "active_theme"

	// CapSystemManage is the RBAC capability required to change theme settings.
	CapSystemManage = "system:manage"

	// MaxLogoSize limits uploaded institution logos to 2 MiB.
	MaxLogoSize = 2 << 20

	// LogoURLPrefix is the public API prefix for uploaded institution logos.
	LogoURLPrefix = "/api/v1/theme/logo/"

	// LogoStoragePrefix scopes uploaded logos inside platform/storage.
	LogoStoragePrefix = "theme/logos/"
)

// RadiusPreset selects one of the curated border-radius scales.
type RadiusPreset string

const (
	RadiusSharp    RadiusPreset = "sharp"
	RadiusBalanced RadiusPreset = "balanced"
	RadiusSoft     RadiusPreset = "soft"
)

// FontPreset selects one of the curated academic typography pairings.
type FontPreset string

const (
	FontEditorialSerif  FontPreset = "editorial_serif"
	FontModernSans      FontPreset = "modern_sans"
	FontClassicAcademic FontPreset = "classic_academic"
)

// Palette holds the strictly validated #RRGGBB tokens for one color mode.
type Palette struct {
	Primary      string `json:"primary"`
	PrimaryHover string `json:"primary_hover"`
	Accent       string `json:"accent"`
	Bg           string `json:"bg"`
	Surface      string `json:"surface"`
}

// Config is the validated theme.json payload served at GET /api/v1/theme.
type Config struct {
	InstitutionName    string       `json:"institution_name"`
	InstitutionTagline string       `json:"institution_tagline,omitempty"`
	LogoURL            string       `json:"logo_url,omitempty"`
	RadiusPreset       RadiusPreset `json:"radius_preset"`
	FontPreset         FontPreset   `json:"font_preset"`
	Light              Palette      `json:"light"`
	Dark               Palette      `json:"dark"`
	IsDefault          bool         `json:"is_default"`
	UpdatedAt          time.Time    `json:"updated_at"`
}

// LogoUpload describes a newly uploaded institution logo.
type LogoUpload struct {
	LogoURL     string
	ContentType string
	FileSize    int64
}

// LogoAsset holds metadata for serving a stored logo file.
type LogoAsset struct {
	ContentType string
	FileSize    int64
}

// defaultUpdatedAt keeps ETag generation deterministic before any custom theme
// has ever been saved.
var defaultUpdatedAt = time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

// Default returns the built-in "Paper & Ink" theme matching tokens.css.
func Default() Config {
	return Config{
		InstitutionName:    "elgo-lms",
		InstitutionTagline: "Portal e-learning akademik",
		LogoURL:            "",
		RadiusPreset:       RadiusBalanced,
		FontPreset:         FontEditorialSerif,
		Light: Palette{
			Primary:      "#1F4E46",
			PrimaryHover: "#183D37",
			Accent:       "#D97736",
			Bg:           "#FAF9F6",
			Surface:      "#FFFFFF",
		},
		Dark: Palette{
			Primary:      "#4F9A8B",
			PrimaryHover: "#5EAB9C",
			Accent:       "#E5945A",
			Bg:           "#151513",
			Surface:      "#1D1D1A",
		},
		IsDefault: true,
		UpdatedAt: defaultUpdatedAt,
	}
}

// ETag returns a strong quoted ETag computed from the canonical theme JSON.
func (c Config) ETag() string {
	raw, err := json.Marshal(c)
	if err != nil {
		return fmt.Sprintf(`"%d"`, c.UpdatedAt.UnixNano())
	}
	sum := sha256.Sum256(raw)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

// LogoReader is an opened logo stream and its validated metadata.
type LogoReader struct {
	Body  io.ReadCloser
	Asset LogoAsset
}
