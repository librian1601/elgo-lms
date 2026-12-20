package theme

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imagecheck"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

const (
	// CacheKey is the Redis key of the cached active theme.
	CacheKey       = "theme:active:v1"
	cacheTTL       = 5 * time.Minute
	cleanupTimeout = 10 * time.Second
)

// Authorizer is satisfied by *rbac.Checker.
type Authorizer interface {
	Can(ctx context.Context, userID uuid.UUID, capability string, contextType rbac.ContextType, contextID *uuid.UUID) (bool, error)
}

// Files is the subset of platform/storage.Store used by the theme module.
type Files interface {
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) (storage.ObjectInfo, error)
	Open(ctx context.Context, key string) (io.ReadCloser, storage.ObjectInfo, error)
	Delete(ctx context.Context, key string) error
}

// Publisher is satisfied by *eventbus.Bus.
type Publisher interface {
	PublishAsync(ctx context.Context, event eventbus.Event) error
}

// Dependencies wires a theme Service.
type Dependencies struct {
	Store      Store
	Cache      Cache
	Authorizer Authorizer
	Files      Files
	Publisher  Publisher
	Logger     *slog.Logger
}

// Service implements theme persistence, validation, caching, and logo storage.
type Service struct {
	store      Store
	cache      Cache
	authorizer Authorizer
	files      Files
	publisher  Publisher
	logger     *slog.Logger
	now        func() time.Time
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
		files:      deps.Files,
		publisher:  deps.Publisher,
		logger:     logger,
		now:        time.Now,
	}
}

type storedPayload struct {
	InstitutionName    string       `json:"institution_name"`
	InstitutionTagline string       `json:"institution_tagline,omitempty"`
	LogoURL            string       `json:"logo_url,omitempty"`
	RadiusPreset       RadiusPreset `json:"radius_preset"`
	FontPreset         FontPreset   `json:"font_preset"`
	Light              Palette      `json:"light"`
	Dark               Palette      `json:"dark"`
}

type storedMetadata struct {
	LogoStorageKey string `json:"logo_storage_key,omitempty"`
}

// AuthorizeManage checks that actorID holds system:manage in the system context.
func (s *Service) AuthorizeManage(ctx context.Context, actorID uuid.UUID) error {
	allowed, err := s.authorizer.Can(ctx, actorID, CapSystemManage, rbac.ContextSystem, nil)
	if err != nil {
		return fmt.Errorf("theme.AuthorizeManage: %w", err)
	}
	if !allowed {
		return apperr.ErrForbidden
	}
	return nil
}

// Get returns the active institution theme, falling back to Paper & Ink defaults
// when none has been customized yet.
func (s *Service) Get(ctx context.Context) (Config, error) {
	if s.cache != nil {
		raw, hit, err := s.cache.Get(ctx, CacheKey)
		if err != nil {
			s.logger.WarnContext(ctx, "theme cache read failed", slog.Any("error", err))
		} else if hit {
			var cached Config
			if unmarshalErr := json.Unmarshal(raw, &cached); unmarshalErr == nil {
				return cached, nil
			}
		}
	}

	record, err := s.store.GetSetting(ctx, SettingKeyActiveTheme)
	if errors.Is(err, apperr.ErrNotFound) {
		cfg := Default()
		s.writeCache(ctx, cfg)
		return cfg, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("theme.Get: %w", err)
	}

	cfg, err := decodeRecord(record)
	if err != nil {
		return Config{}, fmt.Errorf("theme.Get: %w", err)
	}
	s.writeCache(ctx, cfg)
	return cfg, nil
}

// Update validates and saves the institution theme, invalidates the cache, and
// publishes theme.updated after the DB transaction commits.
func (s *Service) Update(ctx context.Context, actorID uuid.UUID, input Config) (Config, error) {
	if err := s.AuthorizeManage(ctx, actorID); err != nil {
		return Config{}, err
	}
	validated, err := NormalizeAndValidate(input)
	if err != nil {
		return Config{}, err
	}

	payloadBytes, metaBytes, err := encodeConfig(validated)
	if err != nil {
		return Config{}, fmt.Errorf("theme.Update: %w", err)
	}
	nextLogoKey, _ := ExtractLocalLogoKey(validated.LogoURL)

	var saved Record
	var previousLogoKey string
	err = s.store.InTx(ctx, func(q Querier) error {
		existing, getErr := q.GetSetting(ctx, SettingKeyActiveTheme)
		if getErr == nil {
			previousLogoKey = extractStoredLogoKey(existing.Metadata)
		} else if !errors.Is(getErr, apperr.ErrNotFound) {
			return getErr
		}

		var upsertErr error
		saved, upsertErr = q.UpsertSetting(ctx, SettingKeyActiveTheme, payloadBytes, metaBytes, &actorID)
		return upsertErr
	})
	if err != nil {
		return Config{}, fmt.Errorf("theme.Update: %w", err)
	}

	validated.IsDefault = false
	validated.UpdatedAt = saved.UpdatedAt.UTC()

	s.invalidateCache(ctx)
	s.writeCache(ctx, validated)

	if previousLogoKey != "" && previousLogoKey != nextLogoKey {
		s.deleteLogoBestEffort(ctx, previousLogoKey)
	}

	s.publishUpdated(ctx, ThemeUpdated{
		ActorID:         actorID,
		InstitutionName: validated.InstitutionName,
		RadiusPreset:    validated.RadiusPreset,
		FontPreset:      validated.FontPreset,
		Reset:           false,
		OccurredAt:      validated.UpdatedAt,
	})

	return validated, nil
}

// Reset removes the custom theme row, restores built-in Paper & Ink defaults,
// invalidates the cache, and publishes theme.updated after commit.
func (s *Service) Reset(ctx context.Context, actorID uuid.UUID) (Config, error) {
	if err := s.AuthorizeManage(ctx, actorID); err != nil {
		return Config{}, err
	}

	var previousLogoKey string
	err := s.store.InTx(ctx, func(q Querier) error {
		deletedRecord, existed, delErr := q.DeleteSetting(ctx, SettingKeyActiveTheme)
		if delErr != nil {
			return delErr
		}
		if existed {
			previousLogoKey = extractStoredLogoKey(deletedRecord.Metadata)
		}
		return nil
	})
	if err != nil {
		return Config{}, fmt.Errorf("theme.Reset: %w", err)
	}

	defaults := Default()
	s.invalidateCache(ctx)
	s.writeCache(ctx, defaults)

	if previousLogoKey != "" {
		s.deleteLogoBestEffort(ctx, previousLogoKey)
	}

	s.publishUpdated(ctx, ThemeUpdated{
		ActorID:         actorID,
		InstitutionName: defaults.InstitutionName,
		RadiusPreset:    defaults.RadiusPreset,
		FontPreset:      defaults.FontPreset,
		Reset:           true,
		OccurredAt:      s.now().UTC(),
	})

	return defaults, nil
}

// UploadLogo validates a raster logo (PNG, JPEG, WebP up to 2 MiB) and stores
// it in platform/storage under a fresh random filename.
func (s *Service) UploadLogo(ctx context.Context, actorID uuid.UUID, r io.Reader) (LogoUpload, error) {
	if err := s.AuthorizeManage(ctx, actorID); err != nil {
		return LogoUpload{}, err
	}
	if s.files == nil {
		return LogoUpload{}, fmt.Errorf("theme.UploadLogo: storage unavailable")
	}

	raw, err := io.ReadAll(io.LimitReader(r, MaxLogoSize+1))
	if err != nil {
		return LogoUpload{}, fmt.Errorf("theme.UploadLogo: read file: %w", err)
	}
	return SaveLogo(ctx, s.files, raw)
}

// SaveLogo validates a raster logo (PNG, JPEG, WebP up to 2 MiB) and stores it
// in files under a fresh random filename. The web installer uses it too.
func SaveLogo(ctx context.Context, files Files, raw []byte) (LogoUpload, error) {
	img, err := ValidateLogoImage(raw)
	if err != nil {
		return LogoUpload{}, err
	}
	filename, err := imagecheck.ObjectName(img.Format)
	if err != nil {
		return LogoUpload{}, fmt.Errorf("theme.SaveLogo: %w", err)
	}
	key := LogoStoragePrefix + filename

	info, err := files.Put(ctx, key, bytes.NewReader(img.Data), int64(len(img.Data)), img.ContentType)
	if err != nil {
		return LogoUpload{}, fmt.Errorf("theme.SaveLogo: store file: %w", err)
	}

	return LogoUpload{
		LogoURL:     LogoURLPrefix + filename,
		ContentType: img.ContentType,
		FileSize:    info.Size,
	}, nil
}

// OpenLogo streams a previously uploaded logo image from platform/storage.
func (s *Service) OpenLogo(ctx context.Context, filename string) (LogoReader, error) {
	if s.files == nil {
		return LogoReader{}, apperr.ErrNotFound
	}
	key, contentType, err := ValidateLogoFilename(filename)
	if err != nil {
		return LogoReader{}, err
	}
	body, info, err := s.files.Open(ctx, key)
	if err != nil {
		return LogoReader{}, fmt.Errorf("theme.OpenLogo: %w", err)
	}
	return LogoReader{
		Body: body,
		Asset: LogoAsset{
			ContentType: contentType,
			FileSize:    info.Size,
		},
	}, nil
}

// ReferencedStorageKeys reports the storage key of the currently active theme
// logo, if any. Used by the orphan storage file cleanup job.
func (s *Service) ReferencedStorageKeys(ctx context.Context) ([]string, error) {
	record, err := s.store.GetSetting(ctx, SettingKeyActiveTheme)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("theme.ReferencedStorageKeys: %w", err)
	}
	key := extractStoredLogoKey(record.Metadata)
	if key == "" {
		return nil, nil
	}
	return []string{key}, nil
}

// encodeConfig turns a validated theme into the payload and metadata of its
// institution_settings row.
func encodeConfig(validated Config) (payload, metadata []byte, err error) {
	payload, err = json.Marshal(storedPayload{
		InstitutionName:    validated.InstitutionName,
		InstitutionTagline: validated.InstitutionTagline,
		LogoURL:            validated.LogoURL,
		RadiusPreset:       validated.RadiusPreset,
		FontPreset:         validated.FontPreset,
		Light:              validated.Light,
		Dark:               validated.Dark,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("marshal payload: %w", err)
	}
	logoKey, _ := ExtractLocalLogoKey(validated.LogoURL)
	metadata, err = json.Marshal(storedMetadata{LogoStorageKey: logoKey})
	if err != nil {
		return nil, nil, fmt.Errorf("marshal metadata: %w", err)
	}
	return payload, metadata, nil
}

func decodeRecord(record Record) (Config, error) {
	var p storedPayload
	if err := json.Unmarshal(record.Payload, &p); err != nil {
		return Config{}, fmt.Errorf("unmarshal payload: %w", err)
	}
	return Config{
		InstitutionName:    p.InstitutionName,
		InstitutionTagline: p.InstitutionTagline,
		LogoURL:            p.LogoURL,
		RadiusPreset:       p.RadiusPreset,
		FontPreset:         p.FontPreset,
		Light:              p.Light,
		Dark:               p.Dark,
		IsDefault:          false,
		UpdatedAt:          record.UpdatedAt.UTC(),
	}, nil
}

func extractStoredLogoKey(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var meta storedMetadata
	if err := json.Unmarshal(raw, &meta); err != nil {
		return ""
	}
	return meta.LogoStorageKey
}

func (s *Service) writeCache(ctx context.Context, cfg Config) {
	if s.cache == nil {
		return
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return
	}
	if err = s.cache.Set(ctx, CacheKey, raw, cacheTTL); err != nil {
		s.logger.WarnContext(ctx, "theme cache write failed", slog.Any("error", err))
	}
}

func (s *Service) invalidateCache(ctx context.Context) {
	if s.cache == nil {
		return
	}
	if err := s.cache.Delete(ctx, CacheKey); err != nil {
		s.logger.WarnContext(ctx, "theme cache invalidate failed", slog.Any("error", err))
	}
}

func (s *Service) deleteLogoBestEffort(ctx context.Context, key string) {
	if s.files == nil || key == "" {
		return
	}
	cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	if err := s.files.Delete(cleanCtx, key); err != nil {
		s.logger.WarnContext(ctx, "remove superseded theme logo", slog.String("key", key), slog.Any("error", err))
	}
}

func (s *Service) publishUpdated(ctx context.Context, event ThemeUpdated) {
	if s.publisher == nil {
		return
	}
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.WarnContext(ctx, "publish theme.updated failed", slog.Any("error", err))
	}
}
