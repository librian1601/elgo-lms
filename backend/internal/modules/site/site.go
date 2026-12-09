// Package site manages institution-wide site settings that the SPA needs before
// sign-in, starting with the default UI locale and whether users may override
// it.
package site

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	// SettingKey is the institution_settings row owned by this module. The
	// queries in sql/queries/site.sql hardcode it.
	SettingKey = "site_settings"

	// CapSystemManage is the RBAC capability required to change site settings.
	CapSystemManage = "system:manage"
)

// Locale is a UI locale code.
type Locale string

const (
	LocaleID Locale = "id"
	LocaleEN Locale = "en"
)

// supportedLocales is the display order of the locales the server supports.
// Adding a locale here (and to SiteLocale in api/openapi.yaml) is all a third
// language needs on the backend.
var supportedLocales = []Locale{LocaleID, LocaleEN}

// SupportedLocales returns the locales the server supports, in display order.
func SupportedLocales() []Locale {
	return slices.Clone(supportedLocales)
}

// Supported reports whether l is one of SupportedLocales. The match is exact:
// codes are lowercase, as in the API contract.
func (l Locale) Supported() bool {
	return slices.Contains(supportedLocales, l)
}

// Settings are the effective site settings. They are also the cached form, so
// SupportedLocales is not part of them: the list always comes from the running
// binary.
type Settings struct {
	DefaultLocale           Locale `json:"default_locale"`
	AllowUserLocaleOverride bool   `json:"allow_user_locale_override"`
	// UpdatedAt is nil while the built-in defaults are in effect.
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
}

// Input holds the settings an administrator may change.
type Input struct {
	DefaultLocale           Locale
	AllowUserLocaleOverride bool
}

// Default returns the built-in settings used until an administrator saves any.
func Default() Settings {
	return Settings{
		DefaultLocale:           LocaleID,
		AllowUserLocaleOverride: true,
	}
}

// ETag returns a strong quoted ETag of the settings as served, including the
// supported locales, so that clients revalidate when a locale is added.
func (s Settings) ETag() string {
	raw, err := json.Marshal(struct {
		Settings
		SupportedLocales []Locale `json:"supported_locales"`
	}{s, supportedLocales})
	if err != nil {
		// Unreachable: every field marshals. Still yield a usable validator.
		return fmt.Sprintf(`"%s-%t"`, s.DefaultLocale, s.AllowUserLocaleOverride)
	}
	sum := sha256.Sum256(raw)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

// Validate checks in against the supported locales.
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
