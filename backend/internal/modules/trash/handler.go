package trash

import (
	"context"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

// Handler serves the recycle bin operations of api/openapi.yaml.
type Handler struct {
	service *Service
}

// NewHandler creates a Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func callerID(ctx context.Context) (uuid.UUID, error) {
	id, ok := authctx.UserID(ctx)
	if !ok {
		return uuid.Nil, apperr.ErrUnauthorized
	}
	return id, nil
}

func entityType(t generated.TrashEntityType) (EntityType, error) {
	parsed, ok := ParseType(string(t))
	if !ok {
		return "", apperr.Invalid("entityType", "must be course, section, activity, category or user")
	}
	return parsed, nil
}

// filterType turns the type filter into an EntityType, "" for all.
func filterType(field string, filter *generated.TrashTypeFilter) (EntityType, error) {
	if filter == nil || *filter == generated.TrashFilterAll {
		return "", nil
	}
	parsed, ok := ParseType(string(*filter))
	if !ok {
		return "", apperr.Invalid(field, "must be all, course, section, activity, category or user")
	}
	return parsed, nil
}

// ListTrash implements generated.StrictServerInterface.
func (h *Handler) ListTrash(ctx context.Context, request generated.ListTrashRequestObject) (generated.ListTrashResponseObject, error) {
	actorID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	query := Query{}
	if query.Type, err = filterType("type", request.Params.Type); err != nil {
		return nil, err
	}
	if request.Params.Q != nil {
		query.Search = *request.Params.Q
	}
	if request.Params.Limit != nil {
		query.Limit = *request.Params.Limit
		if query.Limit == 0 {
			return nil, apperr.Invalid("limit", "must be between 1 and 100")
		}
	}
	if request.Params.Offset != nil {
		query.Offset = *request.Params.Offset
	}
	list, err := h.service.List(ctx, actorID, query)
	if err != nil {
		return nil, err
	}
	items := make([]generated.TrashItem, len(list.Items))
	for i, item := range list.Items {
		items[i] = itemResponse(item)
	}
	return generated.ListTrash200JSONResponse{
		Items:  items,
		Total:  list.Total,
		Limit:  list.Limit,
		Offset: list.Offset,
		Counts: generated.TrashCounts{
			All:      list.Counts[TypeCourse] + list.Counts[TypeSection] + list.Counts[TypeActivity] + list.Counts[TypeCategory] + list.Counts[TypeUser],
			Course:   list.Counts[TypeCourse],
			Section:  list.Counts[TypeSection],
			Activity: list.Counts[TypeActivity],
			Category: list.Counts[TypeCategory],
			User:     list.Counts[TypeUser],
		},
		ReclaimableBytes: list.ReclaimableBytes,
	}, nil
}

func itemResponse(item Item) generated.TrashItem {
	out := generated.TrashItem{
		Id:             item.ID,
		EntityType:     generated.TrashEntityType(item.Type),
		Title:          item.Title,
		Subtitle:       item.Subtitle,
		DeletedAt:      item.DeletedAt,
		EstimatedBytes: item.EstimatedBytes,
		CanRestore:     item.RestoreBlocker == "",
		CanPurge:       item.PurgeBlocker == "",
	}
	if item.ParentLabel != "" {
		label := item.ParentLabel
		out.ParentLabel = &label
	}
	if item.RestoreBlocker != "" {
		blocker := generated.TrashRestoreBlocker(item.RestoreBlocker)
		out.RestoreBlocker = &blocker
	}
	if item.PurgeBlocker != "" {
		blocker := generated.TrashPurgeBlocker(item.PurgeBlocker)
		out.PurgeBlocker = &blocker
	}
	return out
}

// RestoreTrashItem implements generated.StrictServerInterface.
func (h *Handler) RestoreTrashItem(ctx context.Context, request generated.RestoreTrashItemRequestObject) (generated.RestoreTrashItemResponseObject, error) {
	actorID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	t, err := entityType(request.EntityType)
	if err != nil {
		return nil, err
	}
	if err = h.service.Restore(ctx, actorID, t, request.Id); err != nil {
		return nil, err
	}
	return generated.RestoreTrashItem204Response{}, nil
}

// PurgeTrashItem implements generated.StrictServerInterface.
func (h *Handler) PurgeTrashItem(ctx context.Context, request generated.PurgeTrashItemRequestObject) (generated.PurgeTrashItemResponseObject, error) {
	actorID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	t, err := entityType(request.EntityType)
	if err != nil {
		return nil, err
	}
	result, err := h.service.Purge(ctx, actorID, t, request.Id)
	if err != nil {
		return nil, err
	}
	return generated.PurgeTrashItem200JSONResponse{
		EntityType:   generated.TrashEntityType(result.Type),
		Id:           result.ID,
		FreedBytes:   result.FreedBytes,
		DeletedFiles: result.DeletedFiles,
	}, nil
}

// EmptyTrash implements generated.StrictServerInterface.
func (h *Handler) EmptyTrash(ctx context.Context, request generated.EmptyTrashRequestObject) (generated.EmptyTrashResponseObject, error) {
	actorID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	var req EmptyRequest
	if request.Body != nil {
		if req.Type, err = filterType("entity_type", request.Body.EntityType); err != nil {
			return nil, err
		}
		if request.Body.OlderThanDays != nil {
			req.OlderThanDays = *request.Body.OlderThanDays
		}
	}
	result, err := h.service.Empty(ctx, actorID, req)
	if err != nil {
		return nil, err
	}
	failures := make([]generated.TrashPurgeFailure, len(result.Failures))
	for i, failure := range result.Failures {
		failures[i] = generated.TrashPurgeFailure{
			EntityType: generated.TrashEntityType(failure.Type),
			Id:         failure.ID,
			Title:      failure.Title,
			Code:       failure.Code,
			Message:    failure.Message,
		}
	}
	return generated.EmptyTrash200JSONResponse{
		PurgedCount:  result.Purged,
		SkippedCount: result.Skipped,
		FreedBytes:   result.FreedBytes,
		Errors:       failures,
	}, nil
}

// GetTrashSettings implements generated.StrictServerInterface.
func (h *Handler) GetTrashSettings(ctx context.Context, _ generated.GetTrashSettingsRequestObject) (generated.GetTrashSettingsResponseObject, error) {
	actorID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	settings, err := h.service.Settings(ctx, actorID)
	if err != nil {
		return nil, err
	}
	return generated.GetTrashSettings200JSONResponse(settingsResponse(settings)), nil
}

// UpdateTrashSettings implements generated.StrictServerInterface.
func (h *Handler) UpdateTrashSettings(ctx context.Context, request generated.UpdateTrashSettingsRequestObject) (generated.UpdateTrashSettingsResponseObject, error) {
	actorID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.Invalid("body", "is required")
	}
	settings, err := h.service.UpdateSettings(ctx, actorID, request.Body.RetentionDays)
	if err != nil {
		return nil, err
	}
	return generated.UpdateTrashSettings200JSONResponse(settingsResponse(settings)), nil
}

func settingsResponse(settings Settings) generated.TrashSettings {
	return generated.TrashSettings{RetentionDays: settings.RetentionDays, UpdatedAt: settings.UpdatedAt}
}
