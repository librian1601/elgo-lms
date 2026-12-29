package calendar

import (
	"bytes"
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

// Handler implements the calendar operations of generated.StrictServerInterface.
type Handler struct {
	service *Service
}

// NewHandler creates a Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// ListCalendarEvents implements generated.StrictServerInterface.
func (h *Handler) ListCalendarEvents(ctx context.Context, request generated.ListCalendarEventsRequestObject) (generated.ListCalendarEventsResponseObject, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.ErrUnauthorized
	}

	var courseID *uuid.UUID
	if request.Params.CourseId != nil {
		id := *request.Params.CourseId
		courseID = &id
	}
	var types []SourceType
	if request.Params.Types != nil && strings.TrimSpace(*request.Params.Types) != "" {
		for part := range strings.SplitSeq(*request.Params.Types, ",") {
			trimmed := strings.TrimSpace(part)
			if trimmed != "" {
				types = append(types, SourceType(trimmed))
			}
		}
	}

	list, err := h.service.ListEvents(ctx, userID, ListQuery{
		From:     request.Params.From,
		To:       request.Params.To,
		CourseID: courseID,
		Types:    types,
	})
	if err != nil {
		return nil, err
	}

	items := make([]generated.CalendarEvent, len(list.Items))
	for i, ev := range list.Items {
		var endsAt nullable.Nullable[time.Time]
		if ev.EndsAt != nil {
			endsAt = nullable.NewNullableWithValue(ev.EndsAt.UTC())
		} else {
			endsAt = nullable.NewNullNullable[time.Time]()
		}
		item := generated.CalendarEvent{
			Id:          ev.ID,
			SourceType:  generated.CalendarEventSourceType(ev.SourceType),
			Title:       ev.Title,
			Description: ev.Description,
			StartsAt:    ev.StartsAt.UTC(),
			EndsAt:      endsAt,
			AllDay:      ev.AllDay,
			CourseId:    ev.CourseID,
			ActivityId:  ev.ActivityID,
			LinkUrl:     ev.LinkURL,
		}
		if ev.CourseTitle != "" {
			title := ev.CourseTitle
			item.CourseTitle = &title
		}
		items[i] = item
	}

	courses := make([]generated.CalendarCourseOption, len(list.Courses))
	for i, c := range list.Courses {
		courses[i] = generated.CalendarCourseOption{
			Id:    c.ID,
			Code:  c.Code,
			Title: c.Title,
		}
	}

	return generated.ListCalendarEvents200JSONResponse{
		From:    list.From,
		To:      list.To,
		Items:   items,
		Courses: courses,
	}, nil
}

// GetCalendarFeedToken implements generated.StrictServerInterface.
func (h *Handler) GetCalendarFeedToken(ctx context.Context, _ generated.GetCalendarFeedTokenRequestObject) (generated.GetCalendarFeedTokenResponseObject, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.ErrUnauthorized
	}
	status, err := h.service.GetFeedTokenStatus(ctx, userID)
	if err != nil {
		return nil, err
	}
	return generated.GetCalendarFeedToken200JSONResponse{
		HasToken:  status.HasToken,
		CreatedAt: status.CreatedAt,
		UpdatedAt: status.UpdatedAt,
	}, nil
}

// RotateCalendarFeedToken implements generated.StrictServerInterface.
func (h *Handler) RotateCalendarFeedToken(ctx context.Context, _ generated.RotateCalendarFeedTokenRequestObject) (generated.RotateCalendarFeedTokenResponseObject, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.ErrUnauthorized
	}
	issued, err := h.service.RotateFeedToken(ctx, userID)
	if err != nil {
		return nil, err
	}
	return generated.RotateCalendarFeedToken200JSONResponse{
		Token:     issued.Token,
		FeedUrl:   issued.FeedURL,
		CreatedAt: issued.CreatedAt,
		UpdatedAt: issued.UpdatedAt,
	}, nil
}

// RevokeCalendarFeedToken implements generated.StrictServerInterface.
func (h *Handler) RevokeCalendarFeedToken(ctx context.Context, _ generated.RevokeCalendarFeedTokenRequestObject) (generated.RevokeCalendarFeedTokenResponseObject, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.ErrUnauthorized
	}
	if err := h.service.RevokeFeedToken(ctx, userID); err != nil {
		return nil, err
	}
	return generated.RevokeCalendarFeedToken204Response{}, nil
}

// GetCalendarFeedICS implements generated.StrictServerInterface.
func (h *Handler) GetCalendarFeedICS(ctx context.Context, request generated.GetCalendarFeedICSRequestObject) (generated.GetCalendarFeedICSResponseObject, error) {
	data, err := h.service.RenderFeedICS(ctx, request.Token)
	if err != nil {
		return nil, err
	}
	disposition := `inline; filename="elgo-calendar.ics"`
	noSniff := "nosniff"
	noStore := "private, no-store"
	return generated.GetCalendarFeedICS200TextcalendarCharsetUtf8Response{
		Body:          bytes.NewReader(data),
		ContentLength: int64(len(data)),
		Headers: generated.GetCalendarFeedICS200ResponseHeaders{
			ContentDisposition:  &disposition,
			XContentTypeOptions: &noSniff,
			CacheControl:        &noStore,
		},
	}, nil
}
