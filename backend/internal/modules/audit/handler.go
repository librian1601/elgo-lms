package audit

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

const exportFileName = "elgo-audit-logs.csv"

// Handler implements the audit operations of generated.StrictServerInterface.
type Handler struct {
	service *Service
	logger  *slog.Logger
}

// NewHandler creates a Handler.
func NewHandler(service *Service, logger *slog.Logger) *Handler {
	return &Handler{service: service, logger: logger}
}

// ListAuditLogs implements generated.StrictServerInterface.
func (h *Handler) ListAuditLogs(ctx context.Context, request generated.ListAuditLogsRequestObject) (generated.ListAuditLogsResponseObject, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.ErrUnauthorized
	}
	p := request.Params
	filter, err := parseFilter(p.Action, p.ResourceType, p.Q, p.From, p.To)
	if err != nil {
		return nil, err
	}
	filter.ActorID = p.ActorId
	limit := DefaultLimit
	if p.Limit != nil {
		if limit = *p.Limit; limit == 0 {
			limit = -1 // not the default, but out of range
		}
	}
	page, err := h.service.List(ctx, userID, filter, limit, text(p.Cursor))
	if err != nil {
		return nil, err
	}
	items := make([]generated.AuditLogEntry, len(page.Items))
	for i, entry := range page.Items {
		items[i] = generated.AuditLogEntry{
			Id: entry.ID, ActorId: entry.ActorID, ActorEmail: entry.ActorEmail, ActorName: entry.ActorName,
			Action: entry.Action, ResourceType: entry.ResourceType, ResourceId: entry.ResourceID,
			ContextType: entry.ContextType, ContextId: entry.ContextID, IpAddress: entry.IPAddress,
			UserAgent: entry.UserAgent, RequestId: entry.RequestID, Summary: entry.Summary,
			Details: entry.Details, CreatedAt: entry.CreatedAt,
		}
	}
	return generated.ListAuditLogs200JSONResponse{
		Items: items, NextCursor: page.NextCursor,
		AvailableActions: Actions(), AvailableResourceTypes: ResourceTypes(),
	}, nil
}

// ExportAuditLogs implements generated.StrictServerInterface.
func (h *Handler) ExportAuditLogs(ctx context.Context, request generated.ExportAuditLogsRequestObject) (generated.ExportAuditLogsResponseObject, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return nil, apperr.ErrUnauthorized
	}
	p := request.Params
	filter, err := parseFilter(p.Action, p.ResourceType, p.Q, p.From, p.To)
	if err != nil {
		return nil, err
	}
	filter.ActorID = p.ActorId
	export, err := h.service.Export(ctx, userID, filter)
	if err != nil {
		return nil, err
	}
	return csvResponse{export: export, logger: h.logger}, nil
}

// csvResponse streams an export. The generated response would report a failure
// half-way as a problem document in the middle of the CSV; this one breaks the
// connection off, so that nobody takes a part of the log for all of it.
type csvResponse struct {
	export *Export
	logger *slog.Logger
}

// VisitExportAuditLogsResponse implements generated.ExportAuditLogsResponseObject.
func (r csvResponse) VisitExportAuditLogsResponse(w http.ResponseWriter) error {
	header := w.Header()
	header.Set("Content-Type", "text/csv; charset=utf-8")
	header.Set("Content-Disposition", `attachment; filename="`+exportFileName+`"`)
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	if err := r.export.Write(w); err != nil {
		r.logger.Error("audit export failed", slog.Any("error", err))
		panic(http.ErrAbortHandler)
	}
	return nil
}

func parseFilter(action, resourceType, search, from, to *string) (Filter, error) {
	filter := Filter{Action: text(action), ResourceType: text(resourceType), Search: text(search)}
	invalid := map[string]string{}
	const reason = "must be a date (YYYY-MM-DD) or an RFC 3339 time"
	if raw := strings.TrimSpace(text(from)); raw != "" {
		if at, _, ok := parseTime(raw); ok {
			filter.From = &at
		} else {
			invalid["from"] = reason
		}
	}
	if raw := strings.TrimSpace(text(to)); raw != "" {
		at, wholeDay, ok := parseTime(raw)
		if !ok {
			invalid["to"] = reason
		}
		if wholeDay {
			at = at.AddDate(0, 0, 1)
		}
		filter.Before = &at
	}
	if len(invalid) > 0 {
		return Filter{}, &apperr.ValidationError{Fields: invalid}
	}
	return filter, nil
}

// parseTime reads a time, or a date in UTC, which stands for the whole day.
func parseTime(raw string) (at time.Time, wholeDay, ok bool) {
	at, err := time.Parse(time.DateOnly, raw)
	if err == nil {
		return at, true, true
	}
	at, err = time.Parse(time.RFC3339, raw)
	return at, false, err == nil
}

func text(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
