// Package site manages institution-wide site settings, public portal content,
// and dynamic UI language packs stored in PostgreSQL and synchronized across
// nodes via Redis.
package site

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	// SettingKey is the institution_settings row owned by this module. The
	// queries in sql/queries/site.sql hardcode it.
	SettingKey = "site_settings"

	// CapSystemManage is the RBAC capability required to change site settings
	// and manage dynamic language packs.
	CapSystemManage = "system:manage"

	// DirLTR and DirRTL are the allowed UI text directions.
	DirLTR = "ltr"
	DirRTL = "rtl"
)

// Locale is a validated lowercase BCP-47 UI locale code.
type Locale string

const (
	LocaleID Locale = "id"
	LocaleEN Locale = "en"
)

var (
	// localeCodePattern matches strict lowercase BCP-47 language codes such as
	// "id", "en", "ja", "ar", "ms", "su", "zh-cn", "pt-br".
	localeCodePattern = regexp.MustCompile(`^[a-z]{2,3}(-[a-z0-9]{2,4})?$`)
	// bcp47Pattern matches standard BCP-47 locale tags for Intl formatters
	// (e.g. "ar-SA", "ja-JP", "zh-Hans-CN", "id-ID").
	bcp47Pattern = regexp.MustCompile(`^[A-Za-z]{2,3}(?:-[A-Za-z0-9]{2,8}){0,3}$`)
	// rtlPrimarySubtags automatically default to RTL when dir is omitted.
	rtlPrimarySubtags = []string{"ar", "he", "fa", "ur"}
)

// SupportedLocale describes one active UI locale exposed by GET /api/v1/site.
type SupportedLocale struct {
	Code       Locale `json:"code"`
	Name       string `json:"name"`
	NativeName string `json:"native_name"`
	BCP47      string `json:"bcp47"`
	Dir        string `json:"dir"`
	IsBuiltin  bool   `json:"is_builtin"`
	Version    int    `json:"version"`
}

var builtinLocales = []SupportedLocale{
	{
		Code:       LocaleID,
		Name:       "Indonesian",
		NativeName: "Bahasa Indonesia",
		BCP47:      "id-ID",
		Dir:        DirLTR,
		IsBuiltin:  true,
		Version:    1,
	},
	{
		Code:       LocaleEN,
		Name:       "English",
		NativeName: "English",
		BCP47:      "en-US",
		Dir:        DirLTR,
		IsBuiltin:  true,
		Version:    1,
	},
}

// supportedLocales keeps the built-in codes in display order for Setup Mode.
var supportedLocales = []Locale{LocaleID, LocaleEN}

// SupportedLocales returns the built-in locales in display order.
func SupportedLocales() []Locale {
	return slices.Clone(supportedLocales)
}

// BuiltinLocales returns metadata for the built-in locales (id and en).
func BuiltinLocales() []SupportedLocale {
	return slices.Clone(builtinLocales)
}

// IsBuiltinLocale reports whether code is one of the built-in locales (id/en).
func IsBuiltinLocale(code Locale) bool {
	return code == LocaleID || code == LocaleEN
}

// IsValidLocaleCode reports whether code matches the strict lowercase BCP-47
// format accepted by language_packs, user_profiles, and courses.
func IsValidLocaleCode(code string) bool {
	return localeCodePattern.MatchString(code)
}

// DetectDirection returns "rtl" for Arabic, Hebrew, Persian, and Urdu (including
// regional variants like "ar-sa"), and "ltr" otherwise.
func DetectDirection(code string) string {
	primary := strings.ToLower(strings.TrimSpace(code))
	if idx := strings.IndexByte(primary, '-'); idx >= 0 {
		primary = primary[:idx]
	}
	if slices.Contains(rtlPrimarySubtags, primary) {
		return DirRTL
	}
	return DirLTR
}

// Supported reports whether l is one of the built-in locales (id or en).
func (l Locale) Supported() bool {
	return IsBuiltinLocale(l)
}

// Settings are the effective site settings, including the active supported
// locales (built-in + enabled dynamic language packs).
type Settings struct {
	DefaultLocale    Locale            `json:"default_locale"`
	SupportedLocales []SupportedLocale `json:"supported_locales"`
	// UpdatedAt is nil while the built-in defaults are in effect.
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
}

// Input holds the settings an administrator may change.
type Input struct {
	DefaultLocale Locale
}

// Default returns the built-in settings used until an administrator saves any.
func Default() Settings {
	return Settings{
		DefaultLocale:    LocaleID,
		SupportedLocales: BuiltinLocales(),
	}
}

// HasLocale reports whether code is present in s.SupportedLocales.
func (s Settings) HasLocale(code Locale) bool {
	for _, item := range s.SupportedLocales {
		if item.Code == code {
			return true
		}
	}
	return false
}

// ETag returns a strong quoted ETag of the settings as served, including every
// active supported locale and its version, so clients revalidate whenever
// default_locale or any language pack changes.
func (s Settings) ETag() string {
	locales := s.SupportedLocales
	if len(locales) == 0 {
		locales = builtinLocales
	}
	raw, err := json.Marshal(struct {
		DefaultLocale    Locale            `json:"default_locale"`
		SupportedLocales []SupportedLocale `json:"supported_locales"`
		UpdatedAt        *time.Time        `json:"updated_at,omitempty"`
	}{s.DefaultLocale, locales, s.UpdatedAt})
	if err != nil {
		// Unreachable: every field marshals. Still yield a usable validator.
		return fmt.Sprintf(`"%s"`, s.DefaultLocale)
	}
	sum := sha256.Sum256(raw)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

// Validate checks in against the built-in locales (used by Setup Mode before
// dynamic language packs exist).
func Validate(in Input) error {
	if !in.DefaultLocale.Supported() {
		names := make([]string, len(supportedLocales))
		for i, l := range supportedLocales {
			names[i] = string(l)
		}
		return apperr.Invalid("default_locale", "must be one of: "+strings.Join(names, ", "))
	}
	return nil
}
