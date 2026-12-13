package site

import (
	"context"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

func caller(ctx context.Context) (uuid.UUID, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return uuid.Nil, apperr.ErrUnauthorized
	}
	return userID, nil
}

// viewer is the signed-in user, or nil for an anonymous visitor.
func viewer(ctx context.Context) *uuid.UUID {
	if userID, ok := authctx.UserID(ctx); ok {
		return &userID
	}
	return nil
}

func valueOr[T any](value *T, fallback T) T {
	if value == nil {
		return fallback
	}
	return *value
}

// portalQuery reads the listing parameters. An explicit limit of 0 is out of
// range, not the default.
func portalQuery(limit, offset *int, includeUnpublished *bool) PortalQuery {
	query := PortalQuery{
		Limit: valueOr(limit, DefaultPageSize), Offset: valueOr(offset, 0),
		IncludeUnpublished: valueOr(includeUnpublished, false),
	}
	if limit != nil && *limit == 0 {
		query.Limit = -1
	}
	return query
}

// ListPortalAnnouncements implements generated.StrictServerInterface.
func (h *Handler) ListPortalAnnouncements(ctx context.Context, request generated.ListPortalAnnouncementsRequestObject) (generated.ListPortalAnnouncementsResponseObject, error) {
	p := request.Params
	list, err := h.service.ListAnnouncements(ctx, viewer(ctx), portalQuery(p.Limit, p.Offset, p.IncludeUnpublished))
	if err != nil {
		return nil, err
	}
	items := make([]generated.PortalAnnouncement, len(list.Items))
	for i, item := range list.Items {
		items[i] = announcementResponse(item)
	}
	return generated.ListPortalAnnouncements200JSONResponse{
		Items: items, Total: list.Total, Limit: list.Limit, Offset: list.Offset,
	}, nil
}

// CreatePortalAnnouncement implements generated.StrictServerInterface.
func (h *Handler) CreatePortalAnnouncement(ctx context.Context, request generated.CreatePortalAnnouncementRequestObject) (generated.CreatePortalAnnouncementResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	created, err := h.service.CreateAnnouncement(ctx, actorID, AnnouncementInput{
		Title: body.Title, BodyHTML: body.BodyHtml,
		Published: valueOr(body.Published, true), Pinned: valueOr(body.Pinned, false),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreatePortalAnnouncement201JSONResponse(announcementResponse(created)), nil
}

// UpdatePortalAnnouncement implements generated.StrictServerInterface.
func (h *Handler) UpdatePortalAnnouncement(ctx context.Context, request generated.UpdatePortalAnnouncementRequestObject) (generated.UpdatePortalAnnouncementResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	updated, err := h.service.UpdateAnnouncement(ctx, actorID, request.Id, AnnouncementChanges{
		Title: body.Title, BodyHTML: body.BodyHtml, Published: body.Published, Pinned: body.Pinned,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdatePortalAnnouncement200JSONResponse(announcementResponse(updated)), nil
}

// DeletePortalAnnouncement implements generated.StrictServerInterface.
func (h *Handler) DeletePortalAnnouncement(ctx context.Context, request generated.DeletePortalAnnouncementRequestObject) (generated.DeletePortalAnnouncementResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeleteAnnouncement(ctx, actorID, request.Id); err != nil {
		return nil, err
	}
	return generated.DeletePortalAnnouncement204Response{}, nil
}

// ListPortalAgendaItems implements generated.StrictServerInterface.
func (h *Handler) ListPortalAgendaItems(ctx context.Context, request generated.ListPortalAgendaItemsRequestObject) (generated.ListPortalAgendaItemsResponseObject, error) {
	p := request.Params
	list, err := h.service.ListAgenda(ctx, viewer(ctx), AgendaQuery{
		PortalQuery: portalQuery(p.Limit, p.Offset, p.IncludeUnpublished), Upcoming: valueOr(p.Upcoming, false),
	})
	if err != nil {
		return nil, err
	}
	items := make([]generated.PortalAgendaItem, len(list.Items))
	for i, item := range list.Items {
		items[i] = agendaResponse(item)
	}
	return generated.ListPortalAgendaItems200JSONResponse{
		Items: items, Total: list.Total, Limit: list.Limit, Offset: list.Offset,
	}, nil
}

// CreatePortalAgendaItem implements generated.StrictServerInterface.
func (h *Handler) CreatePortalAgendaItem(ctx context.Context, request generated.CreatePortalAgendaItemRequestObject) (generated.CreatePortalAgendaItemResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	created, err := h.service.CreateAgendaItem(ctx, actorID, AgendaInput{
		Title: body.Title, Description: valueOr(body.Description, ""), StartsAt: body.StartsAt,
		EndsAt: body.EndsAt, Location: valueOr(body.Location, ""), Published: valueOr(body.Published, true),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreatePortalAgendaItem201JSONResponse(agendaResponse(created)), nil
}

// UpdatePortalAgendaItem implements generated.StrictServerInterface.
func (h *Handler) UpdatePortalAgendaItem(ctx context.Context, request generated.UpdatePortalAgendaItemRequestObject) (generated.UpdatePortalAgendaItemResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	changes := AgendaChanges{
		Title: body.Title, Description: body.Description, StartsAt: body.StartsAt,
		Location: body.Location, Published: body.Published,
	}
	if body.EndsAt.IsSpecified() {
		changes.SetEndsAt = true
		if !body.EndsAt.IsNull() {
			end, getErr := body.EndsAt.Get()
			if getErr != nil {
				return nil, apperr.Invalid("ends_at", "is not a time")
			}
			changes.EndsAt = &end
		}
	}
	updated, err := h.service.UpdateAgendaItem(ctx, actorID, request.Id, changes)
	if err != nil {
		return nil, err
	}
	return generated.UpdatePortalAgendaItem200JSONResponse(agendaResponse(updated)), nil
}

// DeletePortalAgendaItem implements generated.StrictServerInterface.
func (h *Handler) DeletePortalAgendaItem(ctx context.Context, request generated.DeletePortalAgendaItemRequestObject) (generated.DeletePortalAgendaItemResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeleteAgendaItem(ctx, actorID, request.Id); err != nil {
		return nil, err
	}
	return generated.DeletePortalAgendaItem204Response{}, nil
}

func announcementResponse(a Announcement) generated.PortalAnnouncement {
	return generated.PortalAnnouncement{
		Id: a.ID, Title: a.Title, BodyHtml: a.BodyHTML, Published: a.Published, Pinned: a.Pinned,
		PublishedAt: a.PublishedAt, CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt,
	}
}

func agendaResponse(a AgendaItem) generated.PortalAgendaItem {
	return generated.PortalAgendaItem{
		Id: a.ID, Title: a.Title, Description: a.Description, StartsAt: a.StartsAt, EndsAt: a.EndsAt,
		Location: a.Location, Published: a.Published, CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt,
	}
}
