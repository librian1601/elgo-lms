package theme

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

const (
	themeCacheControl = "public, max-age=60, must-revalidate"
	logoCacheControl  = "public, max-age=31536000, immutable"
	logoCSP           = "default-src 'none'; sandbox"
	logoNoSniff       = "nosniff"
	logoFormMemory    = 1 << 20
)

// Handler implements the theme operations of generated.StrictServerInterface.
type Handler struct {
	service *Service
	logger  *slog.Logger
}

// NewHandler creates a Handler.
func NewHandler(service *Service, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{service: service, logger: logger}
}

func caller(ctx context.Context) (uuid.UUID, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return uuid.Nil, apperr.ErrUnauthorized
	}
	return userID, nil
}

// GetTheme implements generated.StrictServerInterface.
func (h *Handler) GetTheme(ctx context.Context, request generated.GetThemeRequestObject) (generated.GetThemeResponseObject, error) {
	cfg, err := h.service.Get(ctx)
	if err != nil {
		return nil, err
	}
	etag := cfg.ETag()
	cacheControl := themeCacheControl

	if request.Params.IfNoneMatch != nil && etagMatches(*request.Params.IfNoneMatch, etag) {
		return generated.GetTheme304Response{
			Headers: generated.GetTheme304ResponseHeaders{
				CacheControl: &cacheControl,
				ETag:         &etag,
			},
		}, nil
	}

	return generated.GetTheme200JSONResponse{
		Body: toResponse(cfg),
		Headers: generated.GetTheme200ResponseHeaders{
			CacheControl: &cacheControl,
			ETag:         &etag,
		},
	}, nil
}

// UpdateTheme implements generated.StrictServerInterface.
func (h *Handler) UpdateTheme(ctx context.Context, request generated.UpdateThemeRequestObject) (generated.UpdateThemeResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	body := request.Body
	saved, err := h.service.Update(ctx, actorID, Config{
		InstitutionName:    body.InstitutionName,
		InstitutionTagline: stringOrEmpty(body.InstitutionTagline),
		LogoURL:            stringOrEmpty(body.LogoUrl),
		RadiusPreset:       RadiusPreset(body.RadiusPreset),
		FontPreset:         FontPreset(body.FontPreset),
		Light:              fromGeneratedPalette(body.Light),
		Dark:               fromGeneratedPalette(body.Dark),
	})
	if err != nil {
		return nil, err
	}
	etag := saved.ETag()
	cacheControl := themeCacheControl
	return generated.UpdateTheme200JSONResponse{
		Body: toResponse(saved),
		Headers: generated.UpdateTheme200ResponseHeaders{
			CacheControl: &cacheControl,
			ETag:         &etag,
		},
	}, nil
}

// ResetTheme implements generated.StrictServerInterface.
func (h *Handler) ResetTheme(ctx context.Context, _ generated.ResetThemeRequestObject) (generated.ResetThemeResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	defaults, err := h.service.Reset(ctx, actorID)
	if err != nil {
		return nil, err
	}
	etag := defaults.ETag()
	cacheControl := themeCacheControl
	return generated.ResetTheme200JSONResponse{
		Body: toResponse(defaults),
		Headers: generated.ResetTheme200ResponseHeaders{
			CacheControl: &cacheControl,
			ETag:         &etag,
		},
	}, nil
}

// UploadThemeLogo implements generated.StrictServerInterface.
func (h *Handler) UploadThemeLogo(ctx context.Context, request generated.UploadThemeLogoRequestObject) (generated.UploadThemeLogoResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	// Check authorization before parsing multipart body to prevent disk/memory abuse.
	if err = h.service.AuthorizeManage(ctx, actorID); err != nil {
		return nil, err
	}

	form, err := request.Body.ReadForm(logoFormMemory)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return nil, apperr.Invalid("file", "must not be larger than 2 MiB")
		}
		return nil, fmt.Errorf("theme: read form: %w: %w", apperr.ErrValidation, err)
	}
	defer func() {
		if removeErr := form.RemoveAll(); removeErr != nil {
			h.logger.WarnContext(ctx, "remove theme upload spool", slog.Any("error", removeErr))
		}
	}()

	files := form.File["file"]
	if len(files) != 1 {
		return nil, apperr.Invalid("file", "exactly one file is required")
	}
	if files[0].Size > MaxLogoSize {
		return nil, apperr.Invalid("file", "must not be larger than 2 MiB")
	}
	fileReader, err := files[0].Open()
	if err != nil {
		return nil, fmt.Errorf("theme: open upload: %w", err)
	}
	defer func() {
		if closeErr := fileReader.Close(); closeErr != nil {
			h.logger.WarnContext(ctx, "close theme logo upload", slog.Any("error", closeErr))
		}
	}()

	uploaded, err := h.service.UploadLogo(ctx, actorID, fileReader)
	if err != nil {
		return nil, err
	}
	return generated.UploadThemeLogo201JSONResponse{
		LogoUrl:     uploaded.LogoURL,
		ContentType: uploaded.ContentType,
		FileSize:    uploaded.FileSize,
	}, nil
}

// GetThemeLogo implements generated.StrictServerInterface.
func (h *Handler) GetThemeLogo(ctx context.Context, request generated.GetThemeLogoRequestObject) (generated.GetThemeLogoResponseObject, error) {
	opened, err := h.service.OpenLogo(ctx, request.Filename)
	if err != nil {
		return nil, err
	}
	cacheControl := logoCacheControl
	csp := logoCSP
	noSniff := logoNoSniff
	return generated.GetThemeLogo200AsteriskResponse{
		Body:          opened.Body,
		ContentType:   opened.Asset.ContentType,
		ContentLength: opened.Asset.FileSize,
		Headers: generated.GetThemeLogo200ResponseHeaders{
			CacheControl:          &cacheControl,
			ContentSecurityPolicy: &csp,
			XContentTypeOptions:   &noSniff,
		},
	}, nil
}

func toResponse(cfg Config) generated.ThemeConfig {
	var tagline *string
	if cfg.InstitutionTagline != "" {
		v := cfg.InstitutionTagline
		tagline = &v
	}
	var logoURL *string
	if cfg.LogoURL != "" {
		v := cfg.LogoURL
		logoURL = &v
	}
	return generated.ThemeConfig{
		InstitutionName:    cfg.InstitutionName,
		InstitutionTagline: tagline,
		LogoUrl:            logoURL,
		RadiusPreset:       generated.ThemeRadiusPreset(cfg.RadiusPreset),
		FontPreset:         generated.ThemeFontPreset(cfg.FontPreset),
		Light:              toGeneratedPalette(cfg.Light),
		Dark:               toGeneratedPalette(cfg.Dark),
		IsDefault:          cfg.IsDefault,
		UpdatedAt:          cfg.UpdatedAt.UTC(),
	}
}

func toGeneratedPalette(p Palette) generated.ThemePalette {
	return generated.ThemePalette{
		Primary:      p.Primary,
		PrimaryHover: p.PrimaryHover,
		Accent:       p.Accent,
		Bg:           p.Bg,
		Surface:      p.Surface,
	}
}

func fromGeneratedPalette(p generated.ThemePalette) Palette {
	return Palette{
		Primary:      p.Primary,
		PrimaryHover: p.PrimaryHover,
		Accent:       p.Accent,
		Bg:           p.Bg,
		Surface:      p.Surface,
	}
}

func stringOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// etagMatches checks RFC 9110 weak comparison for If-None-Match.
func etagMatches(ifNoneMatch, currentETag string) bool {
	for candidate := range strings.SplitSeq(ifNoneMatch, ",") {
		token := strings.TrimSpace(candidate)
		if token == "*" {
			return true
		}
		token = strings.TrimPrefix(token, "W/")
		if token == currentETag {
			return true
		}
	}
	return false
}
