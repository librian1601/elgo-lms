package site

import (
	"context"
	"strings"

	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

// cacheControl lets browsers reuse the settings briefly and then revalidate
// with If-None-Match, as GET /api/v1/theme does.
const cacheControl = "public, max-age=60, must-revalidate"

// Handler implements the site operations of generated.StrictServerInterface.
type Handler struct {
	service *Service
}

// NewHandler creates a Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// GetSiteSettings implements generated.StrictServerInterface.
func (h *Handler) GetSiteSettings(ctx context.Context, request generated.GetSiteSettingsRequestObject) (generated.GetSiteSettingsResponseObject, error) {
	settings, err := h.service.Get(ctx)
	if err != nil {
		return nil, err
	}
	etag := settings.ETag()
	cache := cacheControl

	if request.Params.IfNoneMatch != nil && etagMatches(*request.Params.IfNoneMatch, etag) {
		return generated.GetSiteSettings304Response{
			Headers: generated.GetSiteSettings304ResponseHeaders{CacheControl: &cache, ETag: &etag},
		}, nil
	}
	return generated.GetSiteSettings200JSONResponse{
		Body:    toResponse(settings),
		Headers: generated.GetSiteSettings200ResponseHeaders{CacheControl: &cache, ETag: &etag},
	}, nil
}

// UpdateSiteSettings implements generated.StrictServerInterface.
func (h *Handler) UpdateSiteSettings(ctx context.Context, request generated.UpdateSiteSettingsRequestObject) (generated.UpdateSiteSettingsResponseObject, error) {
	actorID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.ErrUnauthorized
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	in := Input{DefaultLocale: Locale(request.Body.DefaultLocale)}
	if request.Body.AcademicTerm != nil {
		term := fromGeneratedTerm(*request.Body.AcademicTerm)
		in.AcademicTerm = &term
	}
	saved, err := h.service.Update(ctx, actorID, in)
	if err != nil {
		return nil, err
	}
	etag := saved.ETag()
	cache := cacheControl
	return generated.UpdateSiteSettings200JSONResponse{
		Body:    toResponse(saved),
		Headers: generated.UpdateSiteSettings200ResponseHeaders{CacheControl: &cache, ETag: &etag},
	}, nil
}

// PatchAdminSiteSettings implements generated.StrictServerInterface.
func (h *Handler) PatchAdminSiteSettings(ctx context.Context, request generated.PatchAdminSiteSettingsRequestObject) (generated.PatchAdminSiteSettingsResponseObject, error) {
	actorID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.ErrUnauthorized
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	var in PatchInput
	if request.Body.DefaultLocale != nil {
		loc := Locale(*request.Body.DefaultLocale)
		in.DefaultLocale = &loc
	}
	if request.Body.AcademicTerm != nil {
		term := fromGeneratedTerm(*request.Body.AcademicTerm)
		in.AcademicTerm = &term
	}
	saved, err := h.service.Patch(ctx, actorID, in)
	if err != nil {
		return nil, err
	}
	etag := saved.ETag()
	cache := cacheControl
	return generated.PatchAdminSiteSettings200JSONResponse{
		Body:    toResponse(saved),
		Headers: generated.PatchAdminSiteSettings200ResponseHeaders{CacheControl: &cache, ETag: &etag},
	}, nil
}

func fromGeneratedTerm(in generated.AcademicTermSettings) AcademicTerm {
	var startDate, endDate *string
	if in.StartDate.IsSpecified() && !in.StartDate.IsNull() {
		if v, err := in.StartDate.Get(); err == nil {
			startDate = &v
		}
	}
	if in.EndDate.IsSpecified() && !in.EndDate.IsNull() {
		if v, err := in.EndDate.Get(); err == nil {
			endDate = &v
		}
	}
	return AcademicTerm{
		Name:      in.Name,
		StartDate: startDate,
		EndDate:   endDate,
		IsActive:  in.IsActive,
		IsVisible: in.IsVisible,
	}
}

func toNullableString(v *string) nullable.Nullable[string] {
	if v == nil {
		return nullable.NewNullNullable[string]()
	}
	return nullable.NewNullableWithValue(*v)
}

func toResponse(settings Settings) generated.SiteSettings {
	src := settings.SupportedLocales
	if len(src) == 0 {
		src = BuiltinLocales()
	}
	locales := make([]generated.SupportedLocale, len(src))
	for i, l := range src {
		locales[i] = generated.SupportedLocale{
			Code:       string(l.Code),
			Name:       l.Name,
			NativeName: l.NativeName,
			Bcp47:      l.BCP47,
			Dir:        generated.TextDirection(l.Dir),
			IsBuiltin:  l.IsBuiltin,
			Version:    l.Version,
		}
	}
	return generated.SiteSettings{
		DefaultLocale:    string(settings.DefaultLocale),
		SupportedLocales: &locales,
		AcademicTerm: generated.AcademicTermSettings{
			Name:      settings.AcademicTerm.Name,
			StartDate: toNullableString(settings.AcademicTerm.StartDate),
			EndDate:   toNullableString(settings.AcademicTerm.EndDate),
			IsActive:  settings.AcademicTerm.IsActive,
			IsVisible: settings.AcademicTerm.IsVisible,
		},
		UpdatedAt: settings.UpdatedAt,
	}
}

// etagMatches applies the RFC 9110 weak comparison of If-None-Match.
func etagMatches(ifNoneMatch, current string) bool {
	for candidate := range strings.SplitSeq(ifNoneMatch, ",") {
		token := strings.TrimSpace(candidate)
		if token == "*" || strings.TrimPrefix(token, "W/") == current {
			return true
		}
	}
	return false
}
