package site

import (
	"errors"
	"testing"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func TestValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		locale Locale
		valid  bool
	}{
		{"indonesian", LocaleID, true},
		{"english", LocaleEN, true},
		{"empty", "", false},
		{"unknown", "fr", false},
		{"not yet supported", "ar", false},
		{"uppercase", "EN", false},
		{"region subtag", "en-US", false},
		{"padded", " en", false},
		{"injection", "en\"; DROP TABLE institution_settings", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := Validate(Input{DefaultLocale: tt.locale})
			if tt.valid {
				if err != nil {
					t.Fatalf("Validate(%q) = %v, want nil", tt.locale, err)
				}
				return
			}
			assertInvalidLocale(t, err)
		})
	}
}

func assertInvalidLocale(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, apperr.ErrValidation) {
		t.Fatalf("err = %v, want ErrValidation", err)
	}
	var invalid *apperr.ValidationError
	if !errors.As(err, &invalid) {
		t.Fatalf("err = %T, want *apperr.ValidationError", err)
	}
	if reason := invalid.Fields["default_locale"]; reason != "must be one of: id, en" {
		t.Errorf("default_locale reason = %q, fields = %v", reason, invalid.Fields)
	}
}

func TestDefault(t *testing.T) {
	t.Parallel()

	def := Default()
	if def.DefaultLocale != LocaleID || def.UpdatedAt != nil {
		t.Fatalf("Default() = %+v, want id, no updated_at", def)
	}
	if err := Validate(Input{DefaultLocale: def.DefaultLocale}); err != nil {
		t.Fatalf("Default() does not validate: %v", err)
	}
	if def.ETag() != Default().ETag() {
		t.Error("ETag of the defaults is not deterministic")
	}
}

func TestSupportedLocalesIsACopy(t *testing.T) {
	t.Parallel()

	got := SupportedLocales()
	if len(got) != 2 || got[0] != LocaleID || got[1] != LocaleEN {
		t.Fatalf("SupportedLocales() = %v, want [id en]", got)
	}
	got[0] = "xx"
	if !LocaleID.Supported() || Locale("xx").Supported() {
		t.Fatal("mutating the returned slice changed the supported locales")
	}
}

func TestETagTracksEveryField(t *testing.T) {
	t.Parallel()

	saved := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	later := saved.Add(time.Microsecond)
	variants := map[string]Settings{
		"default":           Default(),
		"english":           {DefaultLocale: LocaleEN},
		"saved":             {DefaultLocale: LocaleID, UpdatedAt: &saved},
		"saved again later": {DefaultLocale: LocaleID, UpdatedAt: &later},
	}
	seen := map[string]string{}
	for name, settings := range variants {
		etag := settings.ETag()
		if len(etag) != 34 || etag[0] != '"' || etag[33] != '"' {
			t.Errorf("%s: ETag %s is not a quoted 128-bit hex digest", name, etag)
		}
		if other, dup := seen[etag]; dup {
			t.Errorf("%s and %s share ETag %s", name, other, etag)
		}
		seen[etag] = name
	}
}

func TestDecodeRecord(t *testing.T) {
	t.Parallel()

	updated := time.Date(2026, 12, 9, 17, 30, 0, 0, time.FixedZone("WIB", 7*60*60))
	tests := []struct {
		name    string
		payload string
		want    Settings
		wantErr bool
	}{
		{"saved", `{"default_locale":"en"}`, Settings{DefaultLocale: LocaleEN}, false},
		// Rows saved before the per-user override was removed still decode.
		{"legacy override off", `{"default_locale":"en","allow_user_locale_override":false}`, Settings{DefaultLocale: LocaleEN}, false},
		{"legacy override on", `{"default_locale":"en","allow_user_locale_override":true}`, Settings{DefaultLocale: LocaleEN}, false},
		{"legacy override only", `{"allow_user_locale_override":false}`, Settings{DefaultLocale: LocaleID}, false},
		{"unknown future key", `{"default_locale":"en","timezone":"Asia/Jakarta"}`, Settings{DefaultLocale: LocaleEN}, false},
		{"removed locale falls back", `{"default_locale":"ar"}`, Settings{DefaultLocale: LocaleID}, false},
		{"empty object", `{}`, Settings{DefaultLocale: LocaleID}, false},
		{"corrupt", `{"default_locale":`, Settings{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := decodeRecord(Record{Payload: []byte(tt.payload), UpdatedAt: updated}, BuiltinLocales(), TermRecord{Term: DefaultAcademicTerm()})
			if tt.wantErr {
				if err == nil {
					t.Fatalf("decodeRecord = %+v, want error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("decodeRecord: %v", err)
			}
			if got.DefaultLocale != tt.want.DefaultLocale {
				t.Errorf("decodeRecord = %+v, want %+v", got, tt.want)
			}
			if got.UpdatedAt == nil || !got.UpdatedAt.Equal(updated) || got.UpdatedAt.Location() != time.UTC {
				t.Errorf("updated_at = %v, want %v in UTC", got.UpdatedAt, updated)
			}
		})
	}
}

func TestETagMatches(t *testing.T) {
	t.Parallel()

	current := `"abcdef123456"`
	tests := []struct {
		header string
		want   bool
	}{
		{`"abcdef123456"`, true},
		{`W/"abcdef123456"`, true},
		{`"other", "abcdef123456"`, true},
		{`*`, true},
		{`"different"`, false},
		{`abcdef123456`, false},
		{``, false},
	}
	for _, tt := range tests {
		if got := etagMatches(tt.header, current); got != tt.want {
			t.Errorf("etagMatches(%q) = %t, want %t", tt.header, got, tt.want)
		}
	}
}
