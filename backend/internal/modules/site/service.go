package site

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

const (
	// CacheKey is the Redis key of the cached settings.
	CacheKey = "site:settings:v1"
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

// Dependencies wires a site Service. Cache and Publisher may be nil.
type Dependencies struct {
	Store      Store
	Cache      Cache
	Authorizer Authorizer
	Publisher  Publisher
	Logger     *slog.Logger
}

// Service reads, validates, caches and saves the site settings.
type Service struct {
	store      Store
	cache      Cache
	authorizer Authorizer
	publisher  Publisher
	logger     *slog.Logger
}

// NewService constructs a Service.
func NewService(deps Dependencies) *Service {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		store:      deps.Store,
		cache:      deps.Cache,
		authorizer: deps.Authorizer,
		publisher:  deps.Publisher,
		logger:     logger,
	}
}

// storedPayload is the JSON kept in institution_settings.payload.
type storedPayload struct {
	DefaultLocale Locale `json:"default_locale"`
	// A pointer, so that a payload written before the field existed keeps the
	// default (true) instead of turning the override off.
	AllowUserLocaleOverride *bool `json:"allow_user_locale_override,omitempty"`
}

// Get returns the site settings, falling back to Default when none have been
// saved. Cache failures are logged and never fail the read.
func (s *Service) Get(ctx context.Context) (Settings, error) {
	if cached, ok := s.readCache(ctx); ok {
		return cached, nil
	}

	record, err := s.store.Get(ctx)
	if errors.Is(err, apperr.ErrNotFound) {
		settings := Default()
		s.writeCache(ctx, settings)
		return settings, nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("site.Get: %w", err)
	}

	settings, err := decodeRecord(record)
	if err != nil {
		return Settings{}, fmt.Errorf("site.Get: %w", err)
	}
	s.writeCache(ctx, settings)
	return settings, nil
}

// Update requires system:manage in the system context, validates in, saves it,
// refreshes the cache, and publishes site.settings_updated after the commit.
func (s *Service) Update(ctx context.Context, actorID uuid.UUID, in Input) (Settings, error) {
	if err := s.authorizeManage(ctx, actorID); err != nil {
		return Settings{}, err
	}
	if err := Validate(in); err != nil {
		return Settings{}, err
	}

	allow := in.AllowUserLocaleOverride
	payload, err := json.Marshal(storedPayload{DefaultLocale: in.DefaultLocale, AllowUserLocaleOverride: &allow})
	if err != nil {
		return Settings{}, fmt.Errorf("site.Update: marshal payload: %w", err)
	}

	// A single statement: once Upsert returns, the row is committed.
	saved, err := s.store.Upsert(ctx, payload, actorID)
	if err != nil {
		return Settings{}, fmt.Errorf("site.Update: %w", err)
	}
	settings, err := decodeRecord(saved)
	if err != nil {
		return Settings{}, fmt.Errorf("site.Update: %w", err)
	}

	// Drop the old entry first, so a failed write cannot leave it in place.
	s.invalidateCache(ctx)
	s.writeCache(ctx, settings)

	if s.publisher != nil {
		event := SettingsUpdated{
			ActorID:                 actorID,
			DefaultLocale:           settings.DefaultLocale,
			AllowUserLocaleOverride: settings.AllowUserLocaleOverride,
			OccurredAt:              saved.UpdatedAt,
		}
		if publishErr := s.publisher.PublishAsync(ctx, event); publishErr != nil {
			s.logger.WarnContext(ctx, "publish site.settings_updated failed", slog.Any("error", publishErr))
		}
	}
	return settings, nil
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

// decodeRecord turns a stored row into Settings. A stored locale the server no
// longer supports falls back to the default, so removing a locale never breaks
// the public boot endpoint.
func decodeRecord(record Record) (Settings, error) {
	var payload storedPayload
	if err := json.Unmarshal(record.Payload, &payload); err != nil {
		return Settings{}, fmt.Errorf("decode stored site settings: %w", err)
	}
	settings := Default()
	if payload.DefaultLocale.Supported() {
		settings.DefaultLocale = payload.DefaultLocale
	}
	if payload.AllowUserLocaleOverride != nil {
		settings.AllowUserLocaleOverride = *payload.AllowUserLocaleOverride
	}
	updatedAt := record.UpdatedAt.UTC()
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
	// Written by a binary that supports more locales, during a rolling deploy.
	if !cached.DefaultLocale.Supported() {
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
