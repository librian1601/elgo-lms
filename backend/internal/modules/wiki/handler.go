package wiki

import (
	"context"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

// Handler implements the Wiki operations of generated.StrictServerInterface.
type Handler struct {
	service *Service
}

// NewHandler creates a Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func caller(ctx context.Context) (uuid.UUID, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return uuid.Nil, apperr.ErrUnauthorized
	}
	return userID, nil
}

// CreateWiki implements generated.StrictServerInterface.
func (h *Handler) CreateWiki(ctx context.Context, request generated.CreateWikiRequestObject) (generated.CreateWikiResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	created, err := h.service.CreateWiki(ctx, actorID, request.CourseId, request.SectionId, NewWiki{
		Title:          body.Title,
		Summary:        valueOr(body.Summary, ""),
		IsVisible:      valueOr(body.IsVisible, true),
		FirstPageTitle: valueOr(body.FirstPageTitle, defaultFirstPageTitle),
		Locked:         valueOr(body.Locked, false),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateWiki201JSONResponse(wikiResponse(created)), nil
}

// GetWiki implements generated.StrictServerInterface.
func (h *Handler) GetWiki(ctx context.Context, request generated.GetWikiRequestObject) (generated.GetWikiResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	found, err := h.service.GetWiki(ctx, userID, request.ActivityId)
	if err != nil {
		return nil, err
	}
	return generated.GetWiki200JSONResponse(wikiResponse(found)), nil
}

// UpdateWiki implements generated.StrictServerInterface.
func (h *Handler) UpdateWiki(ctx context.Context, request generated.UpdateWikiRequestObject) (generated.UpdateWikiResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	updated, err := h.service.UpdateWiki(ctx, actorID, request.ActivityId, Changes{
		ActivityChanges: ActivityChanges{Title: body.Title, Summary: body.Summary, IsVisible: body.IsVisible},
		FirstPageTitle:  body.FirstPageTitle,
		Locked:          body.Locked,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateWiki200JSONResponse(wikiResponse(updated)), nil
}

// CreateWikiPage implements generated.StrictServerInterface.
func (h *Handler) CreateWikiPage(ctx context.Context, request generated.CreateWikiPageRequestObject) (generated.CreateWikiPageResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	page, err := h.service.CreatePage(ctx, userID, request.ActivityId, CreatePageInput{
		Title:       body.Title,
		Slug:        valueOr(body.Slug, ""),
		ContentHTML: body.ContentHtml,
		EditSummary: valueOr(body.EditSummary, ""),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateWikiPage201JSONResponse(pageResponse(page)), nil
}

// GetWikiPage implements generated.StrictServerInterface.
func (h *Handler) GetWikiPage(ctx context.Context, request generated.GetWikiPageRequestObject) (generated.GetWikiPageResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	page, err := h.service.GetPage(ctx, userID, request.ActivityId, request.PageId)
	if err != nil {
		return nil, err
	}
	return generated.GetWikiPage200JSONResponse(pageResponse(page)), nil
}

// UpdateWikiPage implements generated.StrictServerInterface.
func (h *Handler) UpdateWikiPage(ctx context.Context, request generated.UpdateWikiPageRequestObject) (generated.UpdateWikiPageResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	page, err := h.service.UpdatePage(ctx, userID, request.ActivityId, request.PageId, UpdatePageInput{
		Title:           body.Title,
		ContentHTML:     body.ContentHtml,
		EditSummary:     valueOr(body.EditSummary, ""),
		ExpectedVersion: body.ExpectedVersion,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateWikiPage200JSONResponse(pageResponse(page)), nil
}

// SetWikiPageLock implements generated.StrictServerInterface.
func (h *Handler) SetWikiPageLock(ctx context.Context, request generated.SetWikiPageLockRequestObject) (generated.SetWikiPageLockResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	page, err := h.service.SetPageLock(ctx, actorID, request.ActivityId, request.PageId, request.Body.Locked)
	if err != nil {
		return nil, err
	}
	return generated.SetWikiPageLock200JSONResponse(pageResponse(page)), nil
}

// DeleteWikiPage implements generated.StrictServerInterface.
func (h *Handler) DeleteWikiPage(ctx context.Context, request generated.DeleteWikiPageRequestObject) (generated.DeleteWikiPageResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeletePage(ctx, actorID, request.ActivityId, request.PageId); err != nil {
		return nil, err
	}
	return generated.DeleteWikiPage204Response{}, nil
}

// ListWikiPageVersions implements generated.StrictServerInterface.
func (h *Handler) ListWikiPageVersions(ctx context.Context, request generated.ListWikiPageVersionsRequestObject) (generated.ListWikiPageVersionsResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	versions, err := h.service.ListPageVersions(ctx, userID, request.ActivityId, request.PageId)
	if err != nil {
		return nil, err
	}
	items := make([]generated.WikiPageVersionSummary, len(versions))
	for i, v := range versions {
		items[i] = versionSummaryResponse(v)
	}
	return generated.ListWikiPageVersions200JSONResponse{Items: items}, nil
}

// GetWikiPageVersion implements generated.StrictServerInterface.
func (h *Handler) GetWikiPageVersion(ctx context.Context, request generated.GetWikiPageVersionRequestObject) (generated.GetWikiPageVersionResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	version, err := h.service.GetPageVersion(ctx, userID, request.ActivityId, request.PageId, request.VersionNumber)
	if err != nil {
		return nil, err
	}
	return generated.GetWikiPageVersion200JSONResponse(versionDetailResponse(version)), nil
}

// RevertWikiPageVersion implements generated.StrictServerInterface.
func (h *Handler) RevertWikiPageVersion(ctx context.Context, request generated.RevertWikiPageVersionRequestObject) (generated.RevertWikiPageVersionResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	var input RevertInput
	if request.Body != nil {
		input.ExpectedVersion = request.Body.ExpectedVersion
		input.EditSummary = valueOr(request.Body.EditSummary, "")
	}
	page, err := h.service.RevertPage(ctx, userID, request.ActivityId, request.PageId, request.VersionNumber, input)
	if err != nil {
		return nil, err
	}
	return generated.RevertWikiPageVersion200JSONResponse(pageResponse(page)), nil
}

func wikiResponse(w Wiki) generated.Wiki {
	pages := make([]generated.WikiPageSummary, len(w.Pages))
	for i, p := range w.Pages {
		pages[i] = generated.WikiPageSummary{
			Id:                   p.ID,
			ActivityId:           p.ActivityID,
			Slug:                 p.Slug,
			Title:                p.Title,
			IsHome:               p.IsHome,
			CurrentVersionNumber: p.CurrentVersionNumber,
			Locked:               p.Locked,
			CreatedAt:            p.CreatedAt,
			UpdatedAt:            p.UpdatedAt,
		}
	}
	return generated.Wiki{
		Activity:       activityResponse(w.Activity),
		FirstPageTitle: w.Settings.FirstPageTitle,
		Locked:         w.Settings.Locked,
		PageCount:      len(pages),
		HomePageId:     w.HomePageID,
		CanCreatePage:  w.CanCreatePage,
		CanManage:      w.CanManage,
		Pages:          pages,
	}
}

func pageResponse(p PageView) generated.WikiPage {
	resp := generated.WikiPage{
		Id:                   p.ID,
		ActivityId:           p.ActivityID,
		Slug:                 p.Slug,
		Title:                p.Title,
		IsHome:               p.IsHome,
		CurrentVersionNumber: p.CurrentVersionNumber,
		Locked:               p.Locked,
		ContentHtml:          p.ContentHTML,
		EditSummary:          p.EditSummary,
		CanEdit:              p.CanEdit,
		CanLock:              p.CanLock,
		CanDelete:            p.CanDelete,
		CreatedAt:            p.CreatedAt,
		UpdatedAt:            p.UpdatedAt,
	}
	if p.Author != nil {
		resp.Author = authorResponse(p.Author)
	}
	return resp
}

func versionSummaryResponse(v VersionView) generated.WikiPageVersionSummary {
	resp := generated.WikiPageVersionSummary{
		Id:            v.ID,
		PageId:        v.PageID,
		VersionNumber: v.VersionNumber,
		EditSummary:   v.EditSummary,
		ContentLength: v.ContentLength,
		CreatedAt:     v.CreatedAt,
	}
	if v.Author != nil {
		resp.Author = authorResponse(v.Author)
	}
	return resp
}

func versionDetailResponse(v VersionView) generated.WikiPageVersionDetail {
	resp := generated.WikiPageVersionDetail{
		Id:            v.ID,
		PageId:        v.PageID,
		VersionNumber: v.VersionNumber,
		ContentHtml:   v.ContentHTML,
		EditSummary:   v.EditSummary,
		CreatedAt:     v.CreatedAt,
	}
	if v.Author != nil {
		resp.Author = authorResponse(v.Author)
	}
	return resp
}

func authorResponse(p *Person) *generated.WikiAuthor {
	author := &generated.WikiAuthor{Id: p.ID, FullName: p.FullName}
	if p.AvatarURL != "" {
		author.AvatarUrl = &p.AvatarURL
	}
	return author
}

func activityResponse(a Activity) generated.Activity {
	return generated.Activity{
		Id:        a.ID,
		CourseId:  a.CourseID,
		SectionId: a.SectionID,
		Kind:      generated.ActivityKind(a.Kind),
		Title:     a.Title,
		Summary:   a.Summary,
		Position:  int(a.Position),
		IsVisible: a.IsVisible,
		CreatedAt: a.CreatedAt,
		UpdatedAt: a.UpdatedAt,
	}
}

func valueOr[T any](p *T, fallback T) T {
	if p == nil {
		return fallback
	}
	return *p
}
