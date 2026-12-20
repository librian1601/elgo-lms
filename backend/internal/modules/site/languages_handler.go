package site

import (
	"context"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

const privateBundleCacheControl = "private, no-store"

// GetLanguageBundle implements generated.StrictServerInterface.
func (h *Handler) GetLanguageBundle(ctx context.Context, request generated.GetLanguageBundleRequestObject) (generated.GetLanguageBundleResponseObject, error) {
	var viewerID *uuid.UUID
	if id, ok := authctx.UserID(ctx); ok {
		viewerID = &id
	}
	bundle, publicCacheable, err := h.service.GetLanguageBundle(ctx, request.Code, viewerID)
	if err != nil {
		return nil, err
	}

	etag := bundle.ETag()
	cc := cacheControl
	if !publicCacheable {
		cc = privateBundleCacheControl
	}

	if publicCacheable && request.Params.IfNoneMatch != nil && etagMatches(*request.Params.IfNoneMatch, etag) {
		return generated.GetLanguageBundle304Response{
			Headers: generated.GetLanguageBundle304ResponseHeaders{CacheControl: &cc, ETag: &etag},
		}, nil
	}
	return generated.GetLanguageBundle200JSONResponse{
		Body: generated.LanguageBundle{
			Code:       string(bundle.Code),
			Name:       bundle.Name,
			NativeName: bundle.NativeName,
			Bcp47:      bundle.BCP47,
			Dir:        generated.TextDirection(bundle.Dir),
			Version:    bundle.Version,
			Messages:   bundle.Messages,
		},
		Headers: generated.GetLanguageBundle200ResponseHeaders{CacheControl: &cc, ETag: &etag},
	}, nil
}

// ListAdminLanguages implements generated.StrictServerInterface.
func (h *Handler) ListAdminLanguages(ctx context.Context, _ generated.ListAdminLanguagesRequestObject) (generated.ListAdminLanguagesResponseObject, error) {
	actorID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.ErrUnauthorized
	}
	list, err := h.service.ListAdminLanguages(ctx, actorID)
	if err != nil {
		return nil, err
	}
	items := make([]generated.LanguagePackSummary, len(list))
	for i, item := range list {
		items[i] = toLanguagePackSummary(item)
	}
	return generated.ListAdminLanguages200JSONResponse{Items: items}, nil
}

// UpsertLanguagePack implements generated.StrictServerInterface.
func (h *Handler) UpsertLanguagePack(ctx context.Context, request generated.UpsertLanguagePackRequestObject) (generated.UpsertLanguagePackResponseObject, error) {
	actorID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.ErrUnauthorized
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	dir := ""
	if request.Body.Dir != nil {
		dir = string(*request.Body.Dir)
	}
	mode := ""
	if request.Body.Mode != nil {
		mode = string(*request.Body.Mode)
	}
	saved, err := h.service.UpsertLanguagePack(ctx, actorID, request.Code, UpsertLanguagePackInput{
		Name:       request.Body.Name,
		NativeName: request.Body.NativeName,
		BCP47:      request.Body.Bcp47,
		Dir:        dir,
		IsEnabled:  request.Body.IsEnabled,
		Mode:       mode,
		Messages:   request.Body.Messages,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpsertLanguagePack200JSONResponse(toLanguagePackSummary(saved)), nil
}

// UpdateLanguagePack implements generated.StrictServerInterface.
func (h *Handler) UpdateLanguagePack(ctx context.Context, request generated.UpdateLanguagePackRequestObject) (generated.UpdateLanguagePackResponseObject, error) {
	actorID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.ErrUnauthorized
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	var dir *string
	if request.Body.Dir != nil {
		v := string(*request.Body.Dir)
		dir = &v
	}
	saved, err := h.service.UpdateLanguagePack(ctx, actorID, request.Code, PatchLanguagePackInput{
		Name:       request.Body.Name,
		NativeName: request.Body.NativeName,
		BCP47:      request.Body.Bcp47,
		Dir:        dir,
		IsEnabled:  request.Body.IsEnabled,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateLanguagePack200JSONResponse(toLanguagePackSummary(saved)), nil
}

// DeleteLanguagePack implements generated.StrictServerInterface.
func (h *Handler) DeleteLanguagePack(ctx context.Context, request generated.DeleteLanguagePackRequestObject) (generated.DeleteLanguagePackResponseObject, error) {
	actorID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.ErrUnauthorized
	}
	if err := h.service.DeleteLanguagePack(ctx, actorID, request.Code); err != nil {
		return nil, err
	}
	return generated.DeleteLanguagePack204Response{}, nil
}

func toLanguagePackSummary(item LanguagePackSummary) generated.LanguagePackSummary {
	return generated.LanguagePackSummary{
		Code:       string(item.Code),
		Name:       item.Name,
		NativeName: item.NativeName,
		Bcp47:      item.BCP47,
		Dir:        generated.TextDirection(item.Dir),
		IsBuiltin:  item.IsBuiltin,
		IsEnabled:  item.IsEnabled,
		IsDefault:  item.IsDefault,
		KeyCount:   item.KeyCount,
		Version:    item.Version,
		UpdatedAt:  item.UpdatedAt,
	}
}
