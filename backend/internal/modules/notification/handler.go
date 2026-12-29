package notification

import (
	"context"
	"time"

	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

// Handler implements the notification operations of generated.StrictServerInterface.
type Handler struct {
	service *Service
}

// NewHandler creates a Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// ListNotifications implements generated.StrictServerInterface.
func (h *Handler) ListNotifications(ctx context.Context, request generated.ListNotificationsRequestObject) (generated.ListNotificationsResponseObject, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.ErrUnauthorized
	}
	var q ListQuery
	if request.Params.UnreadOnly != nil {
		q.UnreadOnly = *request.Params.UnreadOnly
	}
	if request.Params.Category != nil {
		q.Category = Category(*request.Params.Category)
	}
	if request.Params.Limit != nil {
		q.Limit = *request.Params.Limit
	}
	if request.Params.Cursor != nil {
		q.Cursor = *request.Params.Cursor
	}
	page, err := h.service.List(ctx, userID, q)
	if err != nil {
		return nil, err
	}
	items := make([]generated.Notification, len(page.Items))
	for i, item := range page.Items {
		items[i] = toGeneratedNotification(item)
	}
	return generated.ListNotifications200JSONResponse{
		Items:       items,
		UnreadCount: page.UnreadCount,
		NextCursor:  page.NextCursor,
	}, nil
}

// GetNotificationUnreadCount implements generated.StrictServerInterface.
func (h *Handler) GetNotificationUnreadCount(ctx context.Context, _ generated.GetNotificationUnreadCountRequestObject) (generated.GetNotificationUnreadCountResponseObject, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.ErrUnauthorized
	}
	count, err := h.service.UnreadCount(ctx, userID)
	if err != nil {
		return nil, err
	}
	return generated.GetNotificationUnreadCount200JSONResponse{UnreadCount: count}, nil
}

// MarkNotificationRead implements generated.StrictServerInterface.
func (h *Handler) MarkNotificationRead(ctx context.Context, request generated.MarkNotificationReadRequestObject) (generated.MarkNotificationReadResponseObject, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.ErrUnauthorized
	}
	item, err := h.service.MarkRead(ctx, userID, request.Id)
	if err != nil {
		return nil, err
	}
	return generated.MarkNotificationRead200JSONResponse(toGeneratedNotification(item)), nil
}

// MarkAllNotificationsRead implements generated.StrictServerInterface.
func (h *Handler) MarkAllNotificationsRead(ctx context.Context, _ generated.MarkAllNotificationsReadRequestObject) (generated.MarkAllNotificationsReadResponseObject, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.ErrUnauthorized
	}
	updated, err := h.service.MarkAllRead(ctx, userID)
	if err != nil {
		return nil, err
	}
	return generated.MarkAllNotificationsRead200JSONResponse{
		UpdatedCount: updated,
		UnreadCount:  0,
	}, nil
}

// GetNotificationPreferences implements generated.StrictServerInterface.
func (h *Handler) GetNotificationPreferences(ctx context.Context, _ generated.GetNotificationPreferencesRequestObject) (generated.GetNotificationPreferencesResponseObject, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.ErrUnauthorized
	}
	res, err := h.service.GetPreferences(ctx, userID)
	if err != nil {
		return nil, err
	}
	return generated.GetNotificationPreferences200JSONResponse(toGeneratedPreferences(res)), nil
}

// UpdateNotificationPreferences implements generated.StrictServerInterface.
func (h *Handler) UpdateNotificationPreferences(ctx context.Context, request generated.UpdateNotificationPreferencesRequestObject) (generated.UpdateNotificationPreferencesResponseObject, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.ErrUnauthorized
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	in := make([]PreferenceInput, len(request.Body.Items))
	for i, item := range request.Body.Items {
		in[i] = PreferenceInput{
			Category:     Category(item.Category),
			InAppEnabled: item.InAppEnabled,
			EmailEnabled: item.EmailEnabled,
		}
	}
	res, err := h.service.UpdatePreferences(ctx, userID, in)
	if err != nil {
		return nil, err
	}
	return generated.UpdateNotificationPreferences200JSONResponse(toGeneratedPreferences(res)), nil
}

// IssueNotificationRealtimeTicket implements generated.StrictServerInterface.
func (h *Handler) IssueNotificationRealtimeTicket(ctx context.Context, _ generated.IssueNotificationRealtimeTicketRequestObject) (generated.IssueNotificationRealtimeTicketResponseObject, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.ErrUnauthorized
	}
	ticket, err := h.service.IssueRealtimeTicket(ctx, userID)
	if err != nil {
		return nil, err
	}
	return generated.IssueNotificationRealtimeTicket200JSONResponse{
		Ticket:       ticket.Ticket,
		ExpiresAt:    ticket.ExpiresAt,
		Path:         ticket.Path,
		Subprotocols: ticket.Subprotocols,
	}, nil
}

func toGeneratedNotification(n Notification) generated.Notification {
	meta := n.Metadata
	if meta == nil {
		meta = map[string]any{}
	}
	var readAt nullable.Nullable[time.Time]
	if n.ReadAt != nil {
		readAt = nullable.NewNullableWithValue(n.ReadAt.UTC())
	} else {
		readAt = nullable.NewNullNullable[time.Time]()
	}
	return generated.Notification{
		Id:        n.ID,
		Category:  generated.NotificationCategory(n.Category),
		EventType: n.EventType,
		Title:     n.Title,
		Body:      n.Body,
		LinkUrl:   n.LinkURL,
		Metadata:  meta,
		ReadAt:    readAt,
		CreatedAt: n.CreatedAt.UTC(),
	}
}

func toGeneratedPreferences(res PreferencesResult) generated.NotificationPreferencesResponse {
	items := make([]generated.NotificationPreference, len(res.Items))
	for i, p := range res.Items {
		items[i] = generated.NotificationPreference{
			Category:     generated.NotificationCategory(p.Category),
			InAppEnabled: p.InAppEnabled,
			EmailEnabled: p.EmailEnabled,
			UpdatedAt:    p.UpdatedAt,
		}
	}
	return generated.NotificationPreferencesResponse{
		Items:       items,
		SmtpEnabled: res.SMTPEnabled,
	}
}
