package glossary

import (
	"context"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

// Handler implements the glossary operations of generated.StrictServerInterface.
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

// CreateGlossary implements generated.StrictServerInterface.
func (h *Handler) CreateGlossary(ctx context.Context, request generated.CreateGlossaryRequestObject) (generated.CreateGlossaryResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	created, err := h.service.CreateGlossary(ctx, actorID, request.CourseId, request.SectionId, NewGlossary{
		Title:                  body.Title,
		Summary:                valueOr(body.Summary, ""),
		IsVisible:              valueOr(body.IsVisible, true),
		RequireApproval:        valueOr(body.RequireApproval, true),
		AllowStudentEntries:    valueOr(body.AllowStudentEntries, true),
		AllowDuplicateConcepts: valueOr(body.AllowDuplicateConcepts, false),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateGlossary201JSONResponse(glossaryResponse(created)), nil
}

// GetGlossary implements generated.StrictServerInterface.
func (h *Handler) GetGlossary(ctx context.Context, request generated.GetGlossaryRequestObject) (generated.GetGlossaryResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	found, err := h.service.GetGlossary(ctx, userID, request.ActivityId)
	if err != nil {
		return nil, err
	}
	return generated.GetGlossary200JSONResponse(glossaryResponse(found)), nil
}

// UpdateGlossary implements generated.StrictServerInterface.
func (h *Handler) UpdateGlossary(ctx context.Context, request generated.UpdateGlossaryRequestObject) (generated.UpdateGlossaryResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	updated, err := h.service.UpdateGlossary(ctx, actorID, request.ActivityId, Changes{
		ActivityChanges:        ActivityChanges{Title: body.Title, Summary: body.Summary, IsVisible: body.IsVisible},
		RequireApproval:        body.RequireApproval,
		AllowStudentEntries:    body.AllowStudentEntries,
		AllowDuplicateConcepts: body.AllowDuplicateConcepts,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateGlossary200JSONResponse(glossaryResponse(updated)), nil
}

// ListGlossaryEntries implements generated.StrictServerInterface.
func (h *Handler) ListGlossaryEntries(ctx context.Context, request generated.ListGlossaryEntriesRequestObject) (generated.ListGlossaryEntriesResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	params := request.Params
	page, err := h.service.ListEntries(ctx, userID, request.ActivityId, Search{
		Query:  valueOr(params.Q, ""),
		Letter: valueOr(params.Letter, ""),
		Status: string(valueOr(params.Status, "")),
		Page:   Page{Limit: valueOr(params.Limit, DefaultPageSize), Offset: valueOr(params.Offset, 0)},
	})
	if err != nil {
		return nil, err
	}
	items := make([]generated.GlossaryEntry, len(page.Items))
	for i, entry := range page.Items {
		items[i] = entryResponse(entry)
	}
	return generated.ListGlossaryEntries200JSONResponse{
		Items: items, Total: page.Total, Limit: page.Page.Limit, Offset: page.Page.Offset,
	}, nil
}

// GetGlossaryEntry implements generated.StrictServerInterface.
func (h *Handler) GetGlossaryEntry(ctx context.Context, request generated.GetGlossaryEntryRequestObject) (generated.GetGlossaryEntryResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	entry, err := h.service.GetEntry(ctx, userID, request.ActivityId, request.EntryId)
	if err != nil {
		return nil, err
	}
	return generated.GetGlossaryEntry200JSONResponse(entryResponse(entry)), nil
}

// CreateGlossaryEntry implements generated.StrictServerInterface.
func (h *Handler) CreateGlossaryEntry(ctx context.Context, request generated.CreateGlossaryEntryRequestObject) (generated.CreateGlossaryEntryResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	entry, err := h.service.CreateEntry(ctx, userID, request.ActivityId, entryInput(*request.Body))
	if err != nil {
		return nil, err
	}
	return generated.CreateGlossaryEntry201JSONResponse(entryResponse(entry)), nil
}

// UpdateGlossaryEntry implements generated.StrictServerInterface.
func (h *Handler) UpdateGlossaryEntry(ctx context.Context, request generated.UpdateGlossaryEntryRequestObject) (generated.UpdateGlossaryEntryResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	entry, err := h.service.UpdateEntry(ctx, userID, request.ActivityId, request.EntryId, entryInput(*request.Body))
	if err != nil {
		return nil, err
	}
	return generated.UpdateGlossaryEntry200JSONResponse(entryResponse(entry)), nil
}

// DeleteGlossaryEntry implements generated.StrictServerInterface.
func (h *Handler) DeleteGlossaryEntry(ctx context.Context, request generated.DeleteGlossaryEntryRequestObject) (generated.DeleteGlossaryEntryResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeleteEntry(ctx, userID, request.ActivityId, request.EntryId); err != nil {
		return nil, err
	}
	return generated.DeleteGlossaryEntry204Response{}, nil
}

// ApproveGlossaryEntry implements generated.StrictServerInterface.
func (h *Handler) ApproveGlossaryEntry(ctx context.Context, request generated.ApproveGlossaryEntryRequestObject) (generated.ApproveGlossaryEntryResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	entry, err := h.service.ApproveEntry(ctx, actorID, request.ActivityId, request.EntryId)
	if err != nil {
		return nil, err
	}
	return generated.ApproveGlossaryEntry200JSONResponse(entryResponse(entry)), nil
}

// RejectGlossaryEntry implements generated.StrictServerInterface.
func (h *Handler) RejectGlossaryEntry(ctx context.Context, request generated.RejectGlossaryEntryRequestObject) (generated.RejectGlossaryEntryResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.RejectEntry(ctx, actorID, request.ActivityId, request.EntryId); err != nil {
		return nil, err
	}
	return generated.RejectGlossaryEntry204Response{}, nil
}

func entryInput(body generated.GlossaryEntryInput) EntryInput {
	return EntryInput{
		Concept: body.Concept, DefinitionHTML: body.DefinitionHtml, Aliases: valueOr(body.Aliases, nil),
	}
}

func glossaryResponse(g Glossary) generated.Glossary {
	return generated.Glossary{
		Activity:               activityResponse(g.Activity),
		RequireApproval:        g.Settings.RequireApproval,
		AllowStudentEntries:    g.Settings.AllowStudentEntries,
		AllowDuplicateConcepts: g.Settings.AllowDuplicateConcepts,
		EntryCount:             g.Counts.Approved,
		PendingCount:           g.Counts.Pending,
		CanAddEntry:            g.CanAddEntry,
		CanManage:              g.CanManage,
	}
}

func entryResponse(e EntryView) generated.GlossaryEntry {
	aliases := e.Aliases
	if aliases == nil {
		aliases = []string{}
	}
	response := generated.GlossaryEntry{
		Id:             e.ID,
		ActivityId:     e.ActivityID,
		Concept:        e.Concept,
		DefinitionHtml: e.DefinitionHTML,
		Aliases:        aliases,
		Status:         generated.GlossaryEntryStatus(e.Status),
		ApprovedAt:     e.ApprovedAt,
		CanEdit:        e.CanEdit,
		CanApprove:     e.CanApprove,
		CreatedAt:      e.CreatedAt,
		UpdatedAt:      e.UpdatedAt,
	}
	if e.Author != nil {
		author := generated.GlossaryAuthor{Id: e.Author.ID, FullName: e.Author.FullName}
		if e.Author.AvatarURL != "" {
			author.AvatarUrl = &e.Author.AvatarURL
		}
		response.Author = &author
	}
	return response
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
