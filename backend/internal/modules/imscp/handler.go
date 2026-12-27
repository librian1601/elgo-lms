package imscp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imsmanifest"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
)

// formMemory is how much of an upload is kept in memory; the rest is spooled.
const formMemory = 1 << 20

// Handler implements the content package operations of generated.StrictServerInterface.
type Handler struct {
	service *Service
	logger  *slog.Logger
}

// NewHandler creates a Handler.
func NewHandler(service *Service, logger *slog.Logger) *Handler {
	return &Handler{service: service, logger: logger}
}

func caller(ctx context.Context) (uuid.UUID, error) {
	id, ok := authctx.UserID(ctx)
	if !ok {
		return uuid.Nil, apperr.ErrUnauthorized
	}
	return id, nil
}

func valueOr[T any](p *T, fallback T) T {
	if p == nil {
		return fallback
	}
	return *p
}

// form is a decoded create or update request.
type form struct {
	changes Changes
	close   func()
}

// readForm decodes the multipart body. The caller calls close when it is done
// with the upload.
func (h *Handler) readForm(ctx context.Context, reader *multipart.Reader) (form, error) {
	if reader == nil {
		return form{}, apperr.ErrValidation
	}
	parsed, err := reader.ReadForm(formMemory)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return form{}, pkgzip.Err(pkgzip.CodeTooLarge, "must not be larger than 25 MiB")
		}
		return form{}, fmt.Errorf("imscp: read form: %w: %w", apperr.ErrValidation, err)
	}
	var content multipart.File
	cleanup := func() {
		var closeErr error
		if content != nil {
			closeErr = content.Close()
		}
		if closeErr = errors.Join(closeErr, parsed.RemoveAll()); closeErr != nil {
			h.logger.WarnContext(ctx, "remove upload spool", slog.Any("error", closeErr))
		}
	}

	field := func(name string) *string {
		if values := parsed.Value[name]; len(values) > 0 {
			return &values[0]
		}
		return nil
	}
	result := form{close: cleanup}
	result.changes.Activity.Title, result.changes.Activity.Summary = field("title"), field("summary")
	if raw := field("is_visible"); raw != nil {
		visible, parseErr := strconv.ParseBool(*raw)
		if parseErr != nil {
			cleanup()
			return form{}, apperr.Invalid("is_visible", "must be true or false")
		}
		result.changes.Activity.IsVisible = &visible
	}
	switch files := parsed.File["file"]; len(files) {
	case 0:
	case 1:
		if content, err = files[0].Open(); err != nil {
			cleanup()
			return form{}, fmt.Errorf("imscp: open upload: %w", err)
		}
		result.changes.Package = &Upload{Filename: files[0].Filename, Size: files[0].Size, Content: content}
	default:
		cleanup()
		return form{}, apperr.Invalid("file", "exactly one file is required")
	}
	return result, nil
}

// CreateImscp implements generated.StrictServerInterface.
func (h *Handler) CreateImscp(ctx context.Context, request generated.CreateImscpRequestObject) (generated.CreateImscpResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	// Before reading the body, so that strangers cannot fill the temporary disk.
	if err = h.service.AuthorizeCreate(ctx, actorID, request.CourseId, request.SectionId); err != nil {
		return nil, err
	}
	input, err := h.readForm(ctx, request.Body)
	if err != nil {
		return nil, err
	}
	defer input.close()
	if input.changes.Package == nil {
		return nil, apperr.Invalid("file", "exactly one file is required")
	}
	fields := input.changes.Activity
	detail, err := h.service.Create(ctx, actorID, request.CourseId, request.SectionId, NewImscp{
		Title: valueOr(fields.Title, ""), Summary: valueOr(fields.Summary, ""),
		IsVisible: valueOr(fields.IsVisible, true), Package: *input.changes.Package,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateImscp201JSONResponse(detailResponse(detail)), nil
}

// GetImscp implements generated.StrictServerInterface.
func (h *Handler) GetImscp(ctx context.Context, request generated.GetImscpRequestObject) (generated.GetImscpResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	detail, err := h.service.Get(ctx, userID, request.ActivityId)
	if err != nil {
		return nil, err
	}
	return generated.GetImscp200JSONResponse(detailResponse(detail)), nil
}

// UpdateImscp implements generated.StrictServerInterface.
func (h *Handler) UpdateImscp(ctx context.Context, request generated.UpdateImscpRequestObject) (generated.UpdateImscpResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.AuthorizeUpdate(ctx, actorID, request.ActivityId); err != nil {
		return nil, err
	}
	input, err := h.readForm(ctx, request.Body)
	if err != nil {
		return nil, err
	}
	defer input.close()
	detail, err := h.service.Update(ctx, actorID, request.ActivityId, input.changes)
	if err != nil {
		return nil, err
	}
	return generated.UpdateImscp200JSONResponse(detailResponse(detail)), nil
}

// LaunchImscp implements generated.StrictServerInterface.
func (h *Handler) LaunchImscp(ctx context.Context, request generated.LaunchImscpRequestObject) (generated.LaunchImscpResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	launch, err := h.service.Launch(ctx, userID, request.ActivityId)
	if err != nil {
		return nil, err
	}
	return generated.LaunchImscp200JSONResponse{
		Token: launch.Token, BasePath: launch.BasePath, RevisionId: launch.RevisionID, ExpiresAt: launch.ExpiresAt,
	}, nil
}

// RecordImscpProgress implements generated.StrictServerInterface.
func (h *Handler) RecordImscpProgress(ctx context.Context, request generated.RecordImscpProgressRequestObject) (generated.RecordImscpProgressResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	progress, err := h.service.RecordProgress(ctx, userID, request.ActivityId, request.Body.ItemId)
	if err != nil {
		return nil, err
	}
	return generated.RecordImscpProgress200JSONResponse(progressResponse(progress)), nil
}

func detailResponse(d Detail) generated.ImscpDetail {
	return generated.ImscpDetail{
		Activity: generated.Activity{
			Id: d.Activity.ID, CourseId: d.Activity.CourseID, SectionId: d.Activity.SectionID,
			Kind: generated.ActivityKind(d.Activity.Kind), Title: d.Activity.Title, Summary: d.Activity.Summary,
			Position: int(d.Activity.Position), IsVisible: d.Activity.IsVisible,
			CreatedAt: d.Activity.CreatedAt, UpdatedAt: d.Activity.UpdatedAt,
		},
		Package: generated.ImscpPackage{
			RevisionId: d.Package.RevisionID, Filename: d.Package.Filename, Size: d.Package.Size,
			FileCount: int(d.Package.FileCount), TotalExtractedBytes: d.Package.TotalBytes,
			PageCount: len(pageIDs(d.Package.TOC)), ManifestTitle: d.Package.ManifestTitle,
			DefaultEntryPath: d.Package.Entry, UploadedAt: d.Package.UpdatedAt,
		},
		Toc: tocResponse(d.Package.TOC), Progress: progressResponse(d.Progress),
		CanManage: d.CanManage, MaxUploadBytes: d.MaxUploadBytes,
	}
}

func tocResponse(items []imsmanifest.Item) []generated.PackageTocItem {
	out := make([]generated.PackageTocItem, len(items))
	for i, item := range items {
		out[i] = generated.PackageTocItem{Id: item.ID, Title: item.Title, Href: nullable.NewNullNullable[string](), Items: tocResponse(item.Items)}
		if item.Href != "" {
			out[i].Href.Set(item.Href)
		}
	}
	return out
}

func progressResponse(p Progress) generated.ImscpProgress {
	response := generated.ImscpProgress{
		RevisionId: p.RevisionID, LastItemId: nullable.NewNullNullable[string](),
		VisitedItemIds: append([]string{}, p.Visited...), Completed: p.Completed,
	}
	if p.LastItemID != nil {
		response.LastItemId.Set(*p.LastItemID)
	}
	return response
}
