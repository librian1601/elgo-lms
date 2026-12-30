package site

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

const (
	// CacheKey is the Redis key of the cached site settings (including active
	// dynamic language packs metadata and academic term).
	CacheKey = "site:settings:v3"
	cacheTTL = 5 * time.Minute
)

// Authorizer is satisfied by *rbac.Checker.
type Authorizer interface {
	Can(ctx context.Context, userID uuid.UUID, capability string, contextType rbac.ContextType, contextID *uuid.UUID) (bool, error)
}

// Publisher is satisfied by *eventbus.Bus.
type Publisher interface {
	PublishAsync(ctx context.Context, event eventbus.Event) error
}

// Dependencies wires a site Service. Cache, Publisher, Portal, Languages,
// Legal, Homepage, and Term may be nil (when nil and Store implements the
// corresponding interface, Store is used automatically). Files holds the images
// of the home page; Counter makes its counts, which are left out without it.
type Dependencies struct {
	Store      Store
	Term       TermStore
	Cache      Cache
	Authorizer Authorizer
	Publisher  Publisher
	Portal     PortalStore
	Languages  LanguageStore
	Legal      LegalStore
	Homepage   HomepageStore
	Files      Files
	Counter    InstitutionCounter
	Logger     *slog.Logger
}

// Service reads, validates, caches and saves the site settings, dynamic
// academic term, public portal content, legal pages, the home page layout, and
// dynamic UI language packs.
type Service struct {
	store      Store
	term       TermStore
	cache      Cache
	authorizer Authorizer
	publisher  Publisher
	portal     PortalStore
	languages  LanguageStore
	legal      LegalStore
	homepage   HomepageStore
	files      Files
	counter    InstitutionCounter
	counts     countsCache
	logger     *slog.Logger
	now        func() time.Time
}

// NewService constructs a Service.
func NewService(deps Dependencies) *Service {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	term := deps.Term
	if term == nil {
		if ts, ok := deps.Store.(TermStore); ok {
			term = ts
		}
	}
	languages := deps.Languages
	if languages == nil {
		if ls, ok := deps.Store.(LanguageStore); ok {
			languages = ls
		}
	}
	legal := deps.Legal
	if legal == nil {
		if lg, ok := deps.Store.(LegalStore); ok {
			legal = lg
		}
	}
	homepage := deps.Homepage
	if homepage == nil {
		if hs, ok := deps.Store.(HomepageStore); ok {
			homepage = hs
		}
	}
	return &Service{
		store:      deps.Store,
		term:       term,
		cache:      deps.Cache,
		authorizer: deps.Authorizer,
		publisher:  deps.Publisher,
		portal:     deps.Portal,
		languages:  languages,
		legal:      legal,
		homepage:   homepage,
		files:      deps.Files,
		counter:    deps.Counter,
		logger:     logger,
		now:        time.Now,
	}
}

// storedPayload is the JSON kept in institution_settings.payload. Decoding
// ignores keys it does not name, so rows saved by earlier releases, which also
// stored the since-removed per-user locale override flag, still read cleanly;
// the next save rewrites the payload without it.
type storedPayload struct {
	DefaultLocale Locale `json:"default_locale"`
}

// Get returns the site settings (including all active dynamic language packs
// and the academic term), falling back to Default when none have been saved.
// Cache failures are logged and never fail the read.
func (s *Service) Get(ctx context.Context) (Settings, error) {
	if cached, ok := s.readCache(ctx); ok {
		return cached, nil
	}

	supported, err := s.loadSupportedLocales(ctx)
	if err != nil {
		return Settings{}, fmt.Errorf("site.Get: %w", err)
	}
	termRec, err := s.loadAcademicTerm(ctx)
	if err != nil {
		return Settings{}, fmt.Errorf("site.Get: %w", err)
	}

	record, err := s.store.Get(ctx)
	if errors.Is(err, apperr.ErrNotFound) {
		settings := Settings{
			DefaultLocale:    LocaleID,
			SupportedLocales: supported,
			AcademicTerm:     termRec.Term,
		}
		if termRec.UpdatedBy != nil {
			updatedAt := termRec.UpdatedAt.UTC()
			settings.UpdatedAt = &updatedAt
		}
		s.writeCache(ctx, settings)
		return settings, nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("site.Get: %w", err)
	}

	settings, err := decodeRecord(record, supported, termRec)
	if err != nil {
		return Settings{}, fmt.Errorf("site.Get: %w", err)
	}
	s.writeCache(ctx, settings)
	return settings, nil
}

// Update requires system:manage in the system context, validates in against all
// currently active locales (built-in + enabled dynamic packs), saves it,
// refreshes the cache, and publishes site.settings_updated after the commit.
func (s *Service) Update(ctx context.Context, actorID uuid.UUID, in Input) (Settings, error) {
	return s.Patch(ctx, actorID, PatchInput{
		DefaultLocale: &in.DefaultLocale,
		AcademicTerm:  in.AcademicTerm,
	})
}

// Patch updates default_locale and/or academic_term atomically-by-field,
// invalidates the cache, and publishes site.settings_updated. Requires
// system:manage in the system context.
func (s *Service) Patch(ctx context.Context, actorID uuid.UUID, in PatchInput) (Settings, error) {
	if err := s.authorizeManage(ctx, actorID); err != nil {
		return Settings{}, err
	}
	if in.DefaultLocale == nil && in.AcademicTerm == nil {
		return Settings{}, apperr.Invalid("body", "at least one setting must be provided")
	}

	supported, err := s.loadSupportedLocales(ctx)
	if err != nil {
		return Settings{}, fmt.Errorf("site.Patch: %w", err)
	}

	if in.DefaultLocale != nil && !hasLocale(supported, *in.DefaultLocale) {
		names := make([]string, len(supported))
		for i, l := range supported {
			names[i] = string(l.Code)
		}
		return Settings{}, apperr.Invalid("default_locale", "must be one of: "+strings.Join(names, ", "))
	}

	var normalizedTerm AcademicTerm
	if in.AcademicTerm != nil {
		normalizedTerm, err = NormalizeAcademicTerm(*in.AcademicTerm)
		if err != nil {
			return Settings{}, err
		}
	}

	previousLocale, previousTerm, err := s.stored(ctx, supported)
	if err != nil {
		return Settings{}, fmt.Errorf("site.Patch: %w", err)
	}

	var (
		savedRecord    Record
		hasSavedRecord bool
		occurredAt     = s.now().UTC()
	)
	if in.DefaultLocale != nil {
		payload, marshalErr := json.Marshal(storedPayload{DefaultLocale: *in.DefaultLocale})
		if marshalErr != nil {
			return Settings{}, fmt.Errorf("site.Patch: marshal payload: %w", marshalErr)
		}
		savedRecord, err = s.store.Upsert(ctx, payload, actorID)
		if err != nil {
			return Settings{}, fmt.Errorf("site.Patch: %w", err)
		}
		hasSavedRecord = true
		occurredAt = savedRecord.UpdatedAt
	} else {
		savedRecord, err = s.store.Get(ctx)
		if err != nil && !errors.Is(err, apperr.ErrNotFound) {
			return Settings{}, fmt.Errorf("site.Patch: %w", err)
		}
		hasSavedRecord = err == nil
	}

	var termRec TermRecord
	if in.AcademicTerm != nil && s.term != nil {
		termRec, err = s.term.UpsertAcademicTerm(ctx, normalizedTerm, actorID)
		if err != nil {
			return Settings{}, fmt.Errorf("site.Patch: %w", err)
		}
		if termRec.UpdatedAt.After(occurredAt) {
			occurredAt = termRec.UpdatedAt
		}
	} else if in.AcademicTerm != nil {
		termRec = TermRecord{Term: normalizedTerm, UpdatedBy: &actorID, UpdatedAt: occurredAt}
	} else {
		termRec, err = s.loadAcademicTerm(ctx)
		if err != nil {
			return Settings{}, fmt.Errorf("site.Patch: %w", err)
		}
	}

	var settings Settings
	if hasSavedRecord {
		settings, err = decodeRecord(savedRecord, supported, termRec)
		if err != nil {
			return Settings{}, fmt.Errorf("site.Patch: %w", err)
		}
	} else {
		settings = Settings{
			DefaultLocale:    LocaleID,
			SupportedLocales: supported,
			AcademicTerm:     termRec.Term,
		}
		if termRec.UpdatedBy != nil {
			updatedAt := termRec.UpdatedAt.UTC()
			settings.UpdatedAt = &updatedAt
		}
	}

	// Drop the old entry first, so a failed write cannot leave it in place.
	s.invalidateCache(ctx)
	s.writeCache(ctx, settings)

	if s.publisher != nil {
		event := SettingsUpdated{
			ActorID:       actorID,
			DefaultLocale: settings.DefaultLocale,
			ChangedFields: changedSettings(previousLocale, settings.DefaultLocale, previousTerm, settings.AcademicTerm),
			OccurredAt:    occurredAt,
		}
		if publishErr := s.publisher.PublishAsync(ctx, event); publishErr != nil {
			s.logger.WarnContext(ctx, "publish site.settings_updated failed", slog.Any("error", publishErr))
		}
	}
	return settings, nil
}

// stored returns the saved settings, or their defaults, without the cache.
func (s *Service) stored(ctx context.Context, supported []SupportedLocale) (Locale, AcademicTerm, error) {
	term, err := s.loadAcademicTerm(ctx)
	if err != nil {
		return "", AcademicTerm{}, err
	}
	record, err := s.store.Get(ctx)
	if errors.Is(err, apperr.ErrNotFound) {
		return LocaleID, term.Term, nil
	}
	if err != nil {
		return "", AcademicTerm{}, err
	}
	settings, err := decodeRecord(record, supported, term)
	if err != nil {
		return "", AcademicTerm{}, err
	}
	return settings.DefaultLocale, settings.AcademicTerm, nil
}

// changedSettings names the settings that differ.
func changedSettings(localeBefore, localeAfter Locale, termBefore, termAfter AcademicTerm) []string {
	var fields []string
	if localeBefore != localeAfter {
		fields = append(fields, "default_locale")
	}
	if termBefore.Name != termAfter.Name || termBefore.IsActive != termAfter.IsActive ||
		termBefore.IsVisible != termAfter.IsVisible ||
		!sameDate(termBefore.StartDate, termAfter.StartDate) || !sameDate(termBefore.EndDate, termAfter.EndDate) {
		fields = append(fields, "academic_term")
	}
	return fields
}

func sameDate(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func (s *Service) loadAcademicTerm(ctx context.Context) (TermRecord, error) {
	if s.term == nil {
		return TermRecord{Term: DefaultAcademicTerm()}, nil
	}
	rec, err := s.term.GetAcademicTerm(ctx)
	if err != nil {
		return TermRecord{}, fmt.Errorf("load academic term: %w", err)
	}
	return rec, nil
}

func (s *Service) loadSupportedLocales(ctx context.Context) ([]SupportedLocale, error) {
	supported := BuiltinLocales()
	if s.languages == nil {
		return supported, nil
	}
	enabled, err := s.languages.ListEnabledLanguagePacks(ctx)
	if err != nil {
		return nil, fmt.Errorf("list enabled language packs: %w", err)
	}
	for _, pack := range enabled {
		if IsBuiltinLocale(pack.Code) {
			continue
		}
		supported = append(supported, SupportedLocale{
			Code:       pack.Code,
			Name:       pack.Name,
			NativeName: pack.NativeName,
			BCP47:      pack.BCP47,
			Dir:        pack.Dir,
			IsBuiltin:  false,
			Version:    pack.Version,
		})
	}
	return supported, nil
}

func hasLocale(supported []SupportedLocale, code Locale) bool {
	for _, item := range supported {
		if item.Code == code {
			return true
		}
	}
	return false
}

func (s *Service) authorizeManage(ctx context.Context, actorID uuid.UUID) error {
	allowed, err := s.authorizer.Can(ctx, actorID, CapSystemManage, rbac.ContextSystem, nil)
	if err != nil {
		return fmt.Errorf("site.authorizeManage: %w", err)
	}
	if !allowed {
		return apperr.ErrForbidden
	}
	return nil
}

// decodeRecord turns a stored row into Settings. A stored locale that is no
// longer enabled falls back to the built-in default, so disabling or removing
// a locale never breaks the public boot endpoint.
func decodeRecord(record Record, supported []SupportedLocale, termRec TermRecord) (Settings, error) {
	var payload storedPayload
	if err := json.Unmarshal(record.Payload, &payload); err != nil {
		return Settings{}, fmt.Errorf("decode stored site settings: %w", err)
	}
	settings := Settings{
		DefaultLocale:    LocaleID,
		SupportedLocales: supported,
		AcademicTerm:     termRec.Term,
	}
	if hasLocale(supported, payload.DefaultLocale) {
		settings.DefaultLocale = payload.DefaultLocale
	}
	updatedAt := record.UpdatedAt.UTC()
	if termRec.UpdatedBy != nil && termRec.UpdatedAt.After(updatedAt) {
		updatedAt = termRec.UpdatedAt.UTC()
	}
	settings.UpdatedAt = &updatedAt
	return settings, nil
}

func (s *Service) readCache(ctx context.Context) (Settings, bool) {
	if s.cache == nil {
		return Settings{}, false
	}
	raw, hit, err := s.cache.Get(ctx, CacheKey)
	if err != nil {
		s.logger.WarnContext(ctx, "site cache read failed", slog.Any("error", err))
		return Settings{}, false
	}
	if !hit {
		return Settings{}, false
	}
	// Unusable entries are read through to PostgreSQL; the next write replaces
	// them.
	var cached Settings
	if err = json.Unmarshal(raw, &cached); err != nil {
		s.logger.WarnContext(ctx, "site cache entry unreadable", slog.Any("error", err))
		return Settings{}, false
	}
	if len(cached.SupportedLocales) == 0 {
		if s.languages != nil {
			return Settings{}, false
		}
		cached.SupportedLocales = BuiltinLocales()
	}
	if !cached.HasLocale(cached.DefaultLocale) {
		return Settings{}, false
	}
	return cached, true
}

func (s *Service) writeCache(ctx context.Context, settings Settings) {
	if s.cache == nil {
		return
	}
	raw, err := json.Marshal(settings)
	if err != nil {
		s.logger.WarnContext(ctx, "site cache encode failed", slog.Any("error", err))
		return
	}
	if err = s.cache.Set(ctx, CacheKey, raw, cacheTTL); err != nil {
		s.logger.WarnContext(ctx, "site cache write failed", slog.Any("error", err))
	}
}

func (s *Service) invalidateCache(ctx context.Context) {
	if s.cache == nil {
		return
	}
	if err := s.cache.Delete(ctx, CacheKey); err != nil {
		s.logger.WarnContext(ctx, "site cache invalidate failed", slog.Any("error", err))
	}
}
