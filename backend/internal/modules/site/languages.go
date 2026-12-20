package site

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	// MaxLanguagePackBytes caps a language pack JSON payload (2 MiB).
	MaxLanguagePackBytes = 2 << 20
	// MaxLanguagePackKeys caps the number of translation keys in one pack.
	MaxLanguagePackKeys = 10_000
	// MaxLanguageKeyLen caps the rune length of a single translation key.
	MaxLanguageKeyLen = 160
	// MaxLanguageValueLen caps the rune length of a single translated string.
	MaxLanguageValueLen = 8000
	// MaxLanguageNameLen caps display name and native name length.
	MaxLanguageNameLen = 100

	// BundleCacheKeyPrefix is the Redis key prefix for cached active bundles.
	BundleCacheKeyPrefix = "site:lang:bundle:v1:"

	// ImportModeReplace replaces all messages in a pack with the uploaded set.
	ImportModeReplace = "replace"
	// ImportModeMerge merges uploaded keys onto existing pack messages.
	ImportModeMerge = "merge"
)

// BundleCacheKey returns the Redis key for a language bundle.
func BundleCacheKey(code Locale) string {
	return BundleCacheKeyPrefix + string(code)
}

// LanguagePackMeta is the stored metadata of a dynamic language pack without
// its full messages map.
type LanguagePackMeta struct {
	Code       Locale
	Name       string
	NativeName string
	BCP47      string
	Dir        string
	IsEnabled  bool
	KeyCount   int
	Version    int
	UpdatedBy  *uuid.UUID
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// LanguagePack is a complete stored dynamic language pack including messages.
type LanguagePack struct {
	LanguagePackMeta
	Messages map[string]string
}

// LanguageBundle is the public runtime translation bundle served to the SPA.
type LanguageBundle struct {
	Code       Locale            `json:"code"`
	Name       string            `json:"name"`
	NativeName string            `json:"native_name"`
	BCP47      string            `json:"bcp47"`
	Dir        string            `json:"dir"`
	Version    int               `json:"version"`
	Messages   map[string]string `json:"messages"`
}

// ETag returns a strong quoted ETag for conditional GET /api/v1/languages/{code}/bundle.
func (b LanguageBundle) ETag() string {
	raw, err := json.Marshal(b)
	if err != nil {
		return fmt.Sprintf(`"%s-v%d"`, b.Code, b.Version)
	}
	sum := sha256.Sum256(raw)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

// LanguagePackSummary is the admin listing view for both built-in and dynamic packs.
type LanguagePackSummary struct {
	Code       Locale
	Name       string
	NativeName string
	BCP47      string
	Dir        string
	IsBuiltin  bool
	IsEnabled  bool
	IsDefault  bool
	KeyCount   int
	Version    int
	UpdatedAt  *time.Time
}

// UpsertLanguagePackInput carries the validated payload for PUT /api/v1/admin/languages/{code}.
type UpsertLanguagePackInput struct {
	Name       string
	NativeName string
	BCP47      string
	Dir        string // empty auto-detects RTL/LTR from code
	IsEnabled  *bool  // nil defaults to true on insert, preserves existing on merge, true on replace
	Mode       string // "replace" (default) or "merge"
	Messages   map[string]string
}

// PatchLanguagePackInput carries partial updates for PATCH /api/v1/admin/languages/{code}.
type PatchLanguagePackInput struct {
	Name       *string
	NativeName *string
	BCP47      *string
	Dir        *string
	IsEnabled  *bool
}

// LanguageStore is the PostgreSQL persistence contract for dynamic language packs.
type LanguageStore interface {
	ListLanguagePacks(ctx context.Context) ([]LanguagePackMeta, error)
	ListEnabledLanguagePacks(ctx context.Context) ([]LanguagePackMeta, error)
	GetLanguagePack(ctx context.Context, code Locale) (LanguagePack, error)
	// UpsertLanguagePackTx runs transform inside a single PostgreSQL transaction
	// while locking any existing row for code (existing is nil on insert), then
	// persists the returned pack and commits.
	UpsertLanguagePackTx(
		ctx context.Context,
		code Locale,
		transform func(existing *LanguagePack) (LanguagePack, error),
	) (LanguagePackMeta, error)
	UpdateLanguagePackMeta(
		ctx context.Context,
		code Locale,
		name, nativeName, bcp47, dir string,
		isEnabled bool,
		updatedBy uuid.UUID,
	) (LanguagePackMeta, error)
	DeleteLanguagePack(ctx context.Context, code Locale) error
}

// IsLocaleEnabled reports whether code is an active UI locale (built-in id/en
// or an enabled dynamic language pack). Satisfies iam.LocaleValidator and
// course.LocaleValidator without cross-module SQL.
func (s *Service) IsLocaleEnabled(ctx context.Context, code string) (bool, error) {
	if !IsValidLocaleCode(code) {
		return false, nil
	}
	if IsBuiltinLocale(Locale(code)) {
		return true, nil
	}
	settings, err := s.Get(ctx)
	if err != nil {
		return false, fmt.Errorf("site.IsLocaleEnabled: %w", err)
	}
	return settings.HasLocale(Locale(code)), nil
}

// GetLanguageBundle loads a dynamic language pack bundle for runtime UI use.
// Active packs are served from Redis cache (publicly cacheable); disabled packs
// are returned only to authenticated system:manage administrators (for export)
// and are marked non-public so handlers send Cache-Control: private, no-store.
func (s *Service) GetLanguageBundle(ctx context.Context, rawCode string, viewerID *uuid.UUID) (LanguageBundle, bool, error) {
	code := Locale(strings.ToLower(strings.TrimSpace(rawCode)))
	if !IsValidLocaleCode(string(code)) || IsBuiltinLocale(code) || s.languages == nil {
		return LanguageBundle{}, false, apperr.ErrNotFound
	}

	if cached, ok := s.readBundleCache(ctx, code); ok {
		return cached, true, nil
	}

	pack, err := s.languages.GetLanguagePack(ctx, code)
	if err != nil {
		return LanguageBundle{}, false, fmt.Errorf("site.GetLanguageBundle: %w", err)
	}
	bundle := bundleFromPack(pack)

	if pack.IsEnabled {
		s.writeBundleCache(ctx, bundle)
		return bundle, true, nil
	}

	// Disabled pack: visible only to system:manage administrators for export.
	if viewerID == nil {
		return LanguageBundle{}, false, apperr.ErrNotFound
	}
	if authErr := s.authorizeManage(ctx, *viewerID); authErr != nil {
		return LanguageBundle{}, false, apperr.ErrNotFound
	}
	return bundle, false, nil
}

// ListAdminLanguages returns built-in locales followed by all stored dynamic
// language packs (enabled and disabled) for Site Administration.
func (s *Service) ListAdminLanguages(ctx context.Context, actorID uuid.UUID) ([]LanguagePackSummary, error) {
	if err := s.authorizeManage(ctx, actorID); err != nil {
		return nil, err
	}
	settings, err := s.Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("site.ListAdminLanguages: %w", err)
	}

	out := make([]LanguagePackSummary, 0, len(builtinLocales)+4)
	for _, b := range builtinLocales {
		out = append(out, LanguagePackSummary{
			Code:       b.Code,
			Name:       b.Name,
			NativeName: b.NativeName,
			BCP47:      b.BCP47,
			Dir:        b.Dir,
			IsBuiltin:  true,
			IsEnabled:  true,
			IsDefault:  settings.DefaultLocale == b.Code,
			KeyCount:   0,
			Version:    b.Version,
		})
	}
	if s.languages == nil {
		return out, nil
	}

	packs, err := s.languages.ListLanguagePacks(ctx)
	if err != nil {
		return nil, fmt.Errorf("site.ListAdminLanguages: %w", err)
	}
	for _, p := range packs {
		updated := p.UpdatedAt.UTC()
		out = append(out, LanguagePackSummary{
			Code:       p.Code,
			Name:       p.Name,
			NativeName: p.NativeName,
			BCP47:      p.BCP47,
			Dir:        p.Dir,
			IsBuiltin:  false,
			IsEnabled:  p.IsEnabled,
			IsDefault:  settings.DefaultLocale == p.Code,
			KeyCount:   p.KeyCount,
			Version:    p.Version,
			UpdatedAt:  &updated,
		})
	}
	return out, nil
}

// UpsertLanguagePack creates, replaces, or merges a dynamic language pack.
func (s *Service) UpsertLanguagePack(
	ctx context.Context,
	actorID uuid.UUID,
	rawCode string,
	in UpsertLanguagePackInput,
) (LanguagePackSummary, error) {
	if err := s.authorizeManage(ctx, actorID); err != nil {
		return LanguagePackSummary{}, err
	}
	if s.languages == nil {
		return LanguagePackSummary{}, fmt.Errorf("site.UpsertLanguagePack: language store not configured")
	}

	code, err := validateCustomLocaleCode(rawCode)
	if err != nil {
		return LanguagePackSummary{}, err
	}
	name, nativeName, bcp47, dir, err := validateLanguageMeta(code, in.Name, in.NativeName, in.BCP47, in.Dir)
	if err != nil {
		return LanguagePackSummary{}, err
	}
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	if mode == "" {
		mode = ImportModeReplace
	}
	if mode != ImportModeReplace && mode != ImportModeMerge {
		return LanguagePackSummary{}, apperr.Invalid("mode", "must be replace or merge")
	}

	incoming, err := validateLanguageMessages(in.Messages)
	if err != nil {
		return LanguagePackSummary{}, err
	}

	currentSettings, err := s.Get(ctx)
	if err != nil {
		return LanguagePackSummary{}, fmt.Errorf("site.UpsertLanguagePack: %w", err)
	}
	if in.IsEnabled != nil && !*in.IsEnabled && currentSettings.DefaultLocale == code {
		return LanguagePackSummary{}, apperr.Conflict("language_in_use_as_default",
			"cannot disable the active site default language")
	}

	var action string
	saved, err := s.languages.UpsertLanguagePackTx(ctx, code, func(existing *LanguagePack) (LanguagePack, error) {
		isEnabled := true
		if in.IsEnabled != nil {
			isEnabled = *in.IsEnabled
		} else if existing != nil && mode == ImportModeMerge {
			isEnabled = existing.IsEnabled
		}
		if !isEnabled && currentSettings.DefaultLocale == code {
			return LanguagePack{}, apperr.Conflict("language_in_use_as_default",
				"cannot disable the active site default language")
		}

		finalMessages := make(map[string]string, len(incoming))
		if existing != nil {
			action = ActionUpdated
			if mode == ImportModeMerge {
				maps.Copy(finalMessages, existing.Messages)
			}
		} else {
			action = ActionCreated
		}
		maps.Copy(finalMessages, incoming)

		if len(finalMessages) > MaxLanguagePackKeys {
			return LanguagePack{}, apperr.Invalid("messages",
				fmt.Sprintf("must contain at most %d keys after merge", MaxLanguagePackKeys))
		}
		encoded, marshalErr := json.Marshal(finalMessages)
		if marshalErr != nil {
			return LanguagePack{}, fmt.Errorf("marshal merged messages: %w", marshalErr)
		}
		if len(encoded) > MaxLanguagePackBytes {
			return LanguagePack{}, apperr.Invalid("messages", "merged language pack exceeds 2 MiB limit")
		}

		actorCopy := actorID
		return LanguagePack{
			LanguagePackMeta: LanguagePackMeta{
				Code:       code,
				Name:       name,
				NativeName: nativeName,
				BCP47:      bcp47,
				Dir:        dir,
				IsEnabled:  isEnabled,
				KeyCount:   len(finalMessages),
				UpdatedBy:  &actorCopy,
			},
			Messages: finalMessages,
		}, nil
	})
	if err != nil {
		return LanguagePackSummary{}, fmt.Errorf("site.UpsertLanguagePack: %w", err)
	}

	s.invalidateCache(ctx)
	s.invalidateBundleCache(ctx, code)
	s.publishLanguageChange(ctx, code, action, saved.Version, actorID, saved.UpdatedAt)

	updated := saved.UpdatedAt.UTC()
	return LanguagePackSummary{
		Code:       saved.Code,
		Name:       saved.Name,
		NativeName: saved.NativeName,
		BCP47:      saved.BCP47,
		Dir:        saved.Dir,
		IsBuiltin:  false,
		IsEnabled:  saved.IsEnabled,
		IsDefault:  currentSettings.DefaultLocale == saved.Code,
		KeyCount:   saved.KeyCount,
		Version:    saved.Version,
		UpdatedAt:  &updated,
	}, nil
}

// UpdateLanguagePack modifies metadata or toggles is_enabled for a custom pack.
func (s *Service) UpdateLanguagePack(
	ctx context.Context,
	actorID uuid.UUID,
	rawCode string,
	in PatchLanguagePackInput,
) (LanguagePackSummary, error) {
	if err := s.authorizeManage(ctx, actorID); err != nil {
		return LanguagePackSummary{}, err
	}
	if s.languages == nil {
		return LanguagePackSummary{}, fmt.Errorf("site.UpdateLanguagePack: language store not configured")
	}

	code, err := validateCustomLocaleCode(rawCode)
	if err != nil {
		return LanguagePackSummary{}, err
	}
	existing, err := s.languages.GetLanguagePack(ctx, code)
	if err != nil {
		return LanguagePackSummary{}, fmt.Errorf("site.UpdateLanguagePack: %w", err)
	}

	nextName := existing.Name
	if in.Name != nil {
		nextName = *in.Name
	}
	nextNative := existing.NativeName
	if in.NativeName != nil {
		nextNative = *in.NativeName
	}
	nextBCP47 := existing.BCP47
	if in.BCP47 != nil {
		nextBCP47 = *in.BCP47
	}
	nextDir := existing.Dir
	if in.Dir != nil {
		nextDir = *in.Dir
	}
	nextEnabled := existing.IsEnabled
	if in.IsEnabled != nil {
		nextEnabled = *in.IsEnabled
	}

	name, nativeName, bcp47, dir, err := validateLanguageMeta(code, nextName, nextNative, nextBCP47, nextDir)
	if err != nil {
		return LanguagePackSummary{}, err
	}

	currentSettings, err := s.Get(ctx)
	if err != nil {
		return LanguagePackSummary{}, fmt.Errorf("site.UpdateLanguagePack: %w", err)
	}
	if !nextEnabled && currentSettings.DefaultLocale == code {
		return LanguagePackSummary{}, apperr.Conflict("language_in_use_as_default",
			"cannot disable the active site default language")
	}

	saved, err := s.languages.UpdateLanguagePackMeta(ctx, code, name, nativeName, bcp47, dir, nextEnabled, actorID)
	if err != nil {
		return LanguagePackSummary{}, fmt.Errorf("site.UpdateLanguagePack: %w", err)
	}

	s.invalidateCache(ctx)
	s.invalidateBundleCache(ctx, code)
	s.publishLanguageChange(ctx, code, ActionUpdated, saved.Version, actorID, saved.UpdatedAt)

	updated := saved.UpdatedAt.UTC()
	return LanguagePackSummary{
		Code:       saved.Code,
		Name:       saved.Name,
		NativeName: saved.NativeName,
		BCP47:      saved.BCP47,
		Dir:        saved.Dir,
		IsBuiltin:  false,
		IsEnabled:  saved.IsEnabled,
		IsDefault:  currentSettings.DefaultLocale == saved.Code,
		KeyCount:   saved.KeyCount,
		Version:    saved.Version,
		UpdatedAt:  &updated,
	}, nil
}

// DeleteLanguagePack deletes a custom language pack unless it is built-in or
// currently active as site.default_locale.
func (s *Service) DeleteLanguagePack(ctx context.Context, actorID uuid.UUID, rawCode string) error {
	if err := s.authorizeManage(ctx, actorID); err != nil {
		return err
	}
	if s.languages == nil {
		return fmt.Errorf("site.DeleteLanguagePack: language store not configured")
	}

	code, err := validateCustomLocaleCode(rawCode)
	if err != nil {
		return err
	}
	currentSettings, err := s.Get(ctx)
	if err != nil {
		return fmt.Errorf("site.DeleteLanguagePack: %w", err)
	}
	if currentSettings.DefaultLocale == code {
		return apperr.Conflict("language_in_use_as_default",
			"cannot delete the active site default language")
	}
	if err = s.languages.DeleteLanguagePack(ctx, code); err != nil {
		return fmt.Errorf("site.DeleteLanguagePack: %w", err)
	}

	s.invalidateCache(ctx)
	s.invalidateBundleCache(ctx, code)
	s.publishLanguageChange(ctx, code, ActionDeleted, 0, actorID, s.now().UTC())
	return nil
}

// ---- validation & cache helpers ----

func validateCustomLocaleCode(raw string) (Locale, error) {
	trimmed := strings.TrimSpace(raw)
	if !IsValidLocaleCode(trimmed) {
		return "", apperr.Invalid("code", "must be a lowercase BCP-47 locale code such as ja, ar, or zh-cn")
	}
	code := Locale(trimmed)
	if IsBuiltinLocale(code) {
		return "", apperr.Conflict("builtin_language", "built-in languages (id, en) cannot be modified or deleted")
	}
	return code, nil
}

func validateLanguageMeta(code Locale, rawName, rawNative, rawBCP47, rawDir string) (string, string, string, string, error) {
	name := strings.TrimSpace(rawName)
	nativeName := strings.TrimSpace(rawNative)
	bcp47 := strings.TrimSpace(rawBCP47)
	dir := strings.ToLower(strings.TrimSpace(rawDir))

	fields := map[string]string{}
	if name == "" || utf8.RuneCountInString(name) > MaxLanguageNameLen || !validSingleLine(name) {
		fields["name"] = fmt.Sprintf("must be 1 to %d printable characters", MaxLanguageNameLen)
	}
	if nativeName == "" || utf8.RuneCountInString(nativeName) > MaxLanguageNameLen || !validSingleLine(nativeName) {
		fields["native_name"] = fmt.Sprintf("must be 1 to %d printable characters", MaxLanguageNameLen)
	}
	if bcp47 == "" {
		bcp47 = string(code)
	}
	if !bcp47Pattern.MatchString(bcp47) {
		fields["bcp47"] = "must be a valid BCP-47 locale tag such as ar-SA or ja-JP"
	}
	if dir == "" {
		dir = DetectDirection(string(code))
	} else if dir != DirLTR && dir != DirRTL {
		fields["dir"] = "must be ltr or rtl"
	}
	if len(fields) > 0 {
		return "", "", "", "", &apperr.ValidationError{Fields: fields}
	}
	return name, nativeName, bcp47, dir, nil
}

func validateLanguageMessages(raw map[string]string) (map[string]string, error) {
	if raw == nil {
		return nil, apperr.Invalid("messages", "must be a JSON object of string translations")
	}
	if len(raw) > MaxLanguagePackKeys {
		return nil, apperr.Invalid("messages", fmt.Sprintf("must contain at most %d keys", MaxLanguagePackKeys))
	}
	cleaned := make(map[string]string, len(raw))
	for rawKey, value := range raw {
		key := strings.TrimSpace(rawKey)
		if key == "" || utf8.RuneCountInString(key) > MaxLanguageKeyLen || !validSingleLine(key) {
			return nil, apperr.Invalid("messages", fmt.Sprintf("invalid translation key %q", key))
		}
		if !utf8.ValidString(value) || strings.ContainsRune(value, 0) || utf8.RuneCountInString(value) > MaxLanguageValueLen {
			return nil, apperr.Invalid("messages", fmt.Sprintf("invalid translation value for key %q", key))
		}
		cleaned[key] = value
	}
	encoded, err := json.Marshal(cleaned)
	if err != nil {
		return nil, fmt.Errorf("encode language messages: %w", err)
	}
	if len(encoded) > MaxLanguagePackBytes {
		return nil, apperr.Invalid("messages", "language pack JSON exceeds 2 MiB limit")
	}
	return cleaned, nil
}

func validSingleLine(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsFunc(s, unicode.IsControl)
}

func bundleFromPack(p LanguagePack) LanguageBundle {
	msgs := p.Messages
	if msgs == nil {
		msgs = map[string]string{}
	}
	return LanguageBundle{
		Code:       p.Code,
		Name:       p.Name,
		NativeName: p.NativeName,
		BCP47:      p.BCP47,
		Dir:        p.Dir,
		Version:    p.Version,
		Messages:   msgs,
	}
}

func (s *Service) readBundleCache(ctx context.Context, code Locale) (LanguageBundle, bool) {
	if s.cache == nil {
		return LanguageBundle{}, false
	}
	raw, hit, err := s.cache.Get(ctx, BundleCacheKey(code))
	if err != nil {
		s.logger.WarnContext(ctx, "language bundle cache read failed",
			slog.String("code", string(code)), slog.Any("error", err))
		return LanguageBundle{}, false
	}
	if !hit {
		return LanguageBundle{}, false
	}
	var cached LanguageBundle
	if err = json.Unmarshal(raw, &cached); err != nil {
		s.logger.WarnContext(ctx, "language bundle cache unreadable",
			slog.String("code", string(code)), slog.Any("error", err))
		return LanguageBundle{}, false
	}
	return cached, true
}

func (s *Service) writeBundleCache(ctx context.Context, bundle LanguageBundle) {
	if s.cache == nil {
		return
	}
	raw, err := json.Marshal(bundle)
	if err != nil {
		s.logger.WarnContext(ctx, "language bundle cache encode failed",
			slog.String("code", string(bundle.Code)), slog.Any("error", err))
		return
	}
	if err = s.cache.Set(ctx, BundleCacheKey(bundle.Code), raw, cacheTTL); err != nil {
		s.logger.WarnContext(ctx, "language bundle cache write failed",
			slog.String("code", string(bundle.Code)), slog.Any("error", err))
	}
}

func (s *Service) invalidateBundleCache(ctx context.Context, code Locale) {
	if s.cache == nil {
		return
	}
	if err := s.cache.Delete(ctx, BundleCacheKey(code)); err != nil {
		s.logger.WarnContext(ctx, "language bundle cache invalidate failed",
			slog.String("code", string(code)), slog.Any("error", err))
	}
}

func (s *Service) publishLanguageChange(ctx context.Context, code Locale, action string, version int, actorID uuid.UUID, at time.Time) {
	if s.publisher == nil {
		return
	}
	event := LanguagePackChanged{
		Code:       code,
		Action:     action,
		Version:    version,
		ActorID:    actorID,
		OccurredAt: at.UTC(),
	}
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.WarnContext(ctx, "publish site.language_pack_changed failed",
			slog.String("code", string(code)), slog.Any("error", err))
	}
}
