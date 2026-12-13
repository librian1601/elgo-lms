package activity

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

// formMemory is how much of an upload is held in memory before it is spooled to
// a temporary file.
const formMemory = 1 << 20

// Handler implements the activity operations of the strict server interface.
type Handler struct {
	service *Service
	logger  *slog.Logger
}

// NewHandler creates a Handler.
func NewHandler(service *Service, logger *slog.Logger) *Handler {
	return &Handler{service: service, logger: logger}
}

func caller(ctx context.Context) (uuid.UUID, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return uuid.Nil, apperr.ErrUnauthorized
	}
	return userID, nil
}

// ListActivityModules implements generated.StrictServerInterface.
func (h *Handler) ListActivityModules(ctx context.Context, _ generated.ListActivityModulesRequestObject) (generated.ListActivityModulesResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	modules, err := h.service.ListActivityModules(ctx, userID)
	if err != nil {
		return nil, err
	}
	return generated.ListActivityModules200JSONResponse{Items: moduleResponses(modules)}, nil
}

// StarActivityModule implements generated.StrictServerInterface.
func (h *Handler) StarActivityModule(ctx context.Context, request generated.StarActivityModuleRequestObject) (generated.StarActivityModuleResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.StarActivityModule(ctx, userID, request.ModuleType); err != nil {
		return nil, err
	}
	return generated.StarActivityModule204Response{}, nil
}

// UnstarActivityModule implements generated.StrictServerInterface.
func (h *Handler) UnstarActivityModule(ctx context.Context, request generated.UnstarActivityModuleRequestObject) (generated.UnstarActivityModuleResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.UnstarActivityModule(ctx, userID, request.ModuleType); err != nil {
		return nil, err
	}
	return generated.UnstarActivityModule204Response{}, nil
}

// ListActivities implements generated.StrictServerInterface.
func (h *Handler) ListActivities(ctx context.Context, request generated.ListActivitiesRequestObject) (generated.ListActivitiesResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.service.ListActivities(ctx, userID, request.CourseId)
	if err != nil {
		return nil, err
	}
	return generated.ListActivities200JSONResponse{Items: itemResponses(items)}, nil
}

// CreateActivity implements generated.StrictServerInterface.
func (h *Handler) CreateActivity(ctx context.Context, request generated.CreateActivityRequestObject) (generated.CreateActivityResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	detail, err := h.service.CreateActivity(ctx, actorID, request.CourseId, request.SectionId, NewActivity{
		Kind: string(body.Kind), Title: body.Title, Summary: valueOr(body.Summary, ""),
		IsVisible: valueOr(body.IsVisible, true), ExternalURL: body.ExternalUrl,
		Format: (*string)(body.ContentFormat), Body: body.Body,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateActivity201JSONResponse(detailResponse(detail)), nil
}

// CreateFileActivity implements generated.StrictServerInterface.
func (h *Handler) CreateFileActivity(ctx context.Context, request generated.CreateFileActivityRequestObject) (generated.CreateFileActivityResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	// Before reading the body, so that strangers cannot fill the temporary disk.
	if err = h.service.AuthorizeSection(ctx, actorID, request.CourseId, request.SectionId); err != nil {
		return nil, err
	}

	form, err := request.Body.ReadForm(formMemory)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return nil, apperr.Invalid("file", "must not be larger than 25 MiB")
		}
		return nil, fmt.Errorf("activity: read form: %w: %w", apperr.ErrValidation, err)
	}
	defer func() {
		if removeErr := form.RemoveAll(); removeErr != nil {
			h.logger.WarnContext(ctx, "remove upload spool", slog.Any("error", removeErr))
		}
	}()

	input, closeFile, err := fileInput(form)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := closeFile(); closeErr != nil {
			h.logger.WarnContext(ctx, "close upload", slog.Any("error", closeErr))
		}
	}()

	detail, err := h.service.CreateFileActivity(ctx, actorID, request.CourseId, request.SectionId, input)
	if err != nil {
		return nil, err
	}
	return generated.CreateFileActivity201JSONResponse(detailResponse(detail)), nil
}

// fileInput reads the fields of CreateFileActivityRequest. The returned function
// closes the file.
func fileInput(form *multipart.Form) (NewFile, func() error, error) {
	field := func(name string) string {
		if values := form.Value[name]; len(values) > 0 {
			return values[0]
		}
		return ""
	}
	input := NewFile{Title: field("title"), Summary: field("summary"), IsVisible: true}
	if raw := field("is_visible"); raw != "" {
		visible, err := strconv.ParseBool(raw)
		if err != nil {
			return NewFile{}, nil, apperr.Invalid("is_visible", "must be true or false")
		}
		input.IsVisible = visible
	}
	files := form.File["file"]
	if len(files) != 1 {
		return NewFile{}, nil, apperr.Invalid("file", "exactly one file is required")
	}
	content, err := files[0].Open()
	if err != nil {
		return NewFile{}, nil, fmt.Errorf("activity: open upload: %w", err)
	}
	input.FileName = files[0].Filename
	input.ContentType = files[0].Header.Get("Content-Type")
	input.Size = files[0].Size
	input.Content = content
	return input, content.Close, nil
}

// ReorderActivities implements generated.StrictServerInterface.
func (h *Handler) ReorderActivities(ctx context.Context, request generated.ReorderActivitiesRequestObject) (generated.ReorderActivitiesResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	items, err := h.service.ReorderActivities(ctx, actorID, request.CourseId, request.SectionId, request.Body.ActivityIds)
	if err != nil {
		return nil, err
	}
	return generated.ReorderActivities200JSONResponse{Items: itemResponses(items)}, nil
}

// GetActivity implements generated.StrictServerInterface.
func (h *Handler) GetActivity(ctx context.Context, request generated.GetActivityRequestObject) (generated.GetActivityResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	detail, err := h.service.GetActivity(ctx, userID, request.Id)
	if err != nil {
		return nil, err
	}
	return generated.GetActivity200JSONResponse(detailResponse(detail)), nil
}

// UpdateActivity implements generated.StrictServerInterface.
func (h *Handler) UpdateActivity(ctx context.Context, request generated.UpdateActivityRequestObject) (generated.UpdateActivityResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	detail, err := h.service.UpdateActivity(ctx, actorID, request.Id, Changes{
		Title: body.Title, Summary: body.Summary, IsVisible: body.IsVisible,
		ExternalURL: body.ExternalUrl, Format: (*string)(body.ContentFormat), Body: body.Body,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateActivity200JSONResponse(detailResponse(detail)), nil
}

// DeleteActivity implements generated.StrictServerInterface.
func (h *Handler) DeleteActivity(ctx context.Context, request generated.DeleteActivityRequestObject) (generated.DeleteActivityResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeleteActivity(ctx, actorID, request.Id); err != nil {
		return nil, err
	}
	return generated.DeleteActivity204Response{}, nil
}

// ---- responses ----

func moduleResponses(modules []ModuleInfo) []generated.ActivityModule {
	responses := make([]generated.ActivityModule, len(modules))
	for i, m := range modules {
		responses[i] = generated.ActivityModule{
			Type:               m.Type,
			Kind:               generated.ActivityKind(m.Kind),
			Category:           generated.ActivityModuleCategory(m.Category),
			DefaultOrder:       m.DefaultOrder,
			NameKey:            m.NameKey,
			DescriptionKey:     m.DescriptionKey,
			TipsKey:            m.TipsKey,
			RequiredCapability: m.RequiredCapability,
			Starred:            m.Starred,
		}
	}
	return responses
}

func resourceResponse(resource *Resource) *generated.ActivityResource {
	if resource == nil {
		return nil
	}
	return &generated.ActivityResource{
		ResourceType: generated.ResourceType(resource.Type), ExternalUrl: resource.ExternalURL,
		FileName: resource.FileName, MimeType: resource.MimeType, FileSize: resource.FileSize,
	}
}

func itemResponses(items []Item) []generated.Activity {
	responses := make([]generated.Activity, len(items))
	for i, item := range items {
		responses[i] = generated.Activity{
			Id: item.ID, CourseId: item.CourseID, SectionId: item.SectionID,
			Kind: generated.ActivityKind(item.Kind), Title: item.Title, Summary: item.Summary,
			Position: int(item.Position), IsVisible: item.IsVisible, Resource: resourceResponse(item.Resource),
			CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt,
		}
	}
	return responses
}

func detailResponse(detail Detail) generated.ActivityDetail {
	response := generated.ActivityDetail{
		Id: detail.ID, CourseId: detail.CourseID, SectionId: detail.SectionID,
		Kind: generated.ActivityKind(detail.Kind), Title: detail.Title, Summary: detail.Summary,
		Position: int(detail.Position), IsVisible: detail.IsVisible, Resource: resourceResponse(detail.Resource),
		CreatedAt: detail.CreatedAt, UpdatedAt: detail.UpdatedAt,
	}
	if detail.Page != nil {
		response.Page = &generated.ActivityPage{
			ContentFormat: generated.ContentFormat(detail.Page.Format), Body: detail.Page.Body,
		}
	}
	if detail.DownloadURL != "" {
		response.DownloadUrl = &detail.DownloadURL
		response.DownloadExpiresAt = &detail.DownloadExpiresAt
	}
	return response
}
