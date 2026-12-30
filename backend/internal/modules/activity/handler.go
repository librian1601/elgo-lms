package activity

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imagecheck"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// formMemory is how much of an upload is held in memory before it is spooled to
// a temporary file.
const (
	formMemory                  = 1 << 20
	courseMediaOpenCacheControl = "public, max-age=3600"
	courseMediaPrivCacheControl = "private, no-store"
	mediaCSP                    = "default-src 'none'; sandbox"
	mediaNoSniff                = "nosniff"
)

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

func viewer(ctx context.Context) *uuid.UUID {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return nil
	}
	return &userID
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

// MoveActivity implements generated.StrictServerInterface.
func (h *Handler) MoveActivity(ctx context.Context, request generated.MoveActivityRequestObject) (generated.MoveActivityResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	item, err := h.service.MoveActivity(ctx, actorID, request.Id, request.Body.TargetSectionId, request.Body.TargetPosition)
	if err != nil {
		return nil, err
	}
	return generated.MoveActivity200JSONResponse(itemResponse(item)), nil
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

// ---- safe inline course media ----

// UploadCourseMedia implements generated.StrictServerInterface.
func (h *Handler) UploadCourseMedia(ctx context.Context, request generated.UploadCourseMediaRequestObject) (generated.UploadCourseMediaResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.AuthorizeCourseMediaUpload(ctx, actorID, request.CourseId); err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.Invalid(imagecheck.Field, "exactly one file is required")
	}
	raw, err := readMediaImagePart(request.Body)
	if err != nil {
		return nil, err
	}
	uploaded, err := h.service.UploadCourseMedia(ctx, actorID, request.CourseId, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	return generated.UploadCourseMedia201JSONResponse{
		Id: uploaded.ID, Url: uploaded.URL, ContentType: uploaded.ContentType,
		FileSize: uploaded.Size, Width: uploaded.Width, Height: uploaded.Height,
	}, nil
}

// GetCourseMedia implements generated.StrictServerInterface.
func (h *Handler) GetCourseMedia(ctx context.Context, request generated.GetCourseMediaRequestObject) (generated.GetCourseMediaResponseObject, error) {
	media, err := h.service.OpenCourseMedia(ctx, viewer(ctx), request.Filename)
	if err != nil {
		return nil, err
	}
	cacheControl := courseMediaPrivCacheControl
	if media.Open {
		cacheControl = courseMediaOpenCacheControl
	}
	csp, noSniff := mediaCSP, mediaNoSniff
	return generated.GetCourseMedia200AsteriskResponse{
		Body:          media.Body,
		ContentType:   media.ContentType,
		ContentLength: media.Size,
		Headers: generated.GetCourseMedia200ResponseHeaders{
			CacheControl: &cacheControl, ContentSecurityPolicy: &csp, XContentTypeOptions: &noSniff,
		},
	}, nil
}

func readMediaImagePart(body *multipart.Reader) ([]byte, error) {
	for {
		part, err := body.NextPart()
		if errors.Is(err, io.EOF) {
			return nil, apperr.Invalid(imagecheck.Field, "exactly one file is required")
		}
		if err != nil {
			return nil, mediaUploadError(err)
		}
		if part.FormName() != imagecheck.Field {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(part, MaxInlineMediaSize+1))
		if err != nil {
			return nil, mediaUploadError(err)
		}
		return raw, nil
	}
}

func mediaUploadError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return apperr.Invalid(imagecheck.Field, "must not be larger than 2 MiB")
	}
	return fmt.Errorf("activity: read media upload: %w: %w", apperr.ErrValidation, err)
}

// ---- folder files ----

// ListFolderFiles implements generated.StrictServerInterface.
func (h *Handler) ListFolderFiles(ctx context.Context, request generated.ListFolderFilesRequestObject) (generated.ListFolderFilesResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	files, err := h.service.ListFolderFiles(ctx, userID, request.Id)
	if err != nil {
		return nil, err
	}
	return generated.ListFolderFiles200JSONResponse{Items: folderFileResponses(files)}, nil
}

// UploadFolderFiles implements generated.StrictServerInterface.
func (h *Handler) UploadFolderFiles(ctx context.Context, request generated.UploadFolderFilesRequestObject) (generated.UploadFolderFilesResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	if err = h.service.AuthorizeFolderManage(ctx, actorID, request.Id); err != nil {
		return nil, err
	}

	form, err := request.Body.ReadForm(formMemory)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return nil, apperr.Invalid("file", "folder exceeds the 100 MiB total size limit")
		}
		return nil, fmt.Errorf("activity: read folder form: %w: %w", apperr.ErrValidation, err)
	}
	defer func() {
		if removeErr := form.RemoveAll(); removeErr != nil {
			h.logger.WarnContext(ctx, "remove folder upload spool", slog.Any("error", removeErr))
		}
	}()

	headers := form.File["file"]
	if len(headers) == 0 {
		return nil, apperr.Invalid("file", "at least one file is required")
	}
	if len(headers) > MaxFolderUploadBatch {
		return nil, apperr.Invalid("file", fmt.Sprintf("at most %d files can be uploaded at once", MaxFolderUploadBatch))
	}

	inputs := make([]NewFolderFile, 0, len(headers))
	closers := make([]io.Closer, 0, len(headers))
	defer func() {
		for _, c := range closers {
			if closeErr := c.Close(); closeErr != nil {
				h.logger.WarnContext(ctx, "close folder upload part", slog.Any("error", closeErr))
			}
		}
	}()

	for _, fh := range headers {
		part, openErr := fh.Open()
		if openErr != nil {
			return nil, fmt.Errorf("activity: open folder upload: %w", openErr)
		}
		closers = append(closers, part)
		inputs = append(inputs, NewFolderFile{
			FileName:    fh.Filename,
			ContentType: fh.Header.Get("Content-Type"),
			Size:        fh.Size,
			Content:     part,
		})
	}

	created, err := h.service.AddFolderFiles(ctx, actorID, request.Id, inputs)
	if err != nil {
		return nil, err
	}
	return generated.UploadFolderFiles201JSONResponse{Items: folderFileResponses(created)}, nil
}

// DeleteFolderFile implements generated.StrictServerInterface.
func (h *Handler) DeleteFolderFile(ctx context.Context, request generated.DeleteFolderFileRequestObject) (generated.DeleteFolderFileResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeleteFolderFile(ctx, actorID, request.Id, request.FileId); err != nil {
		return nil, err
	}
	return generated.DeleteFolderFile204Response{}, nil
}

// ReorderFolderFiles implements generated.StrictServerInterface.
func (h *Handler) ReorderFolderFiles(ctx context.Context, request generated.ReorderFolderFilesRequestObject) (generated.ReorderFolderFilesResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	reordered, err := h.service.ReorderFolderFiles(ctx, actorID, request.Id, request.Body.FileIds)
	if err != nil {
		return nil, err
	}
	return generated.ReorderFolderFiles200JSONResponse{Items: folderFileResponses(reordered)}, nil
}

// DownloadFolderZip implements generated.StrictServerInterface.
func (h *Handler) DownloadFolderZip(ctx context.Context, request generated.DownloadFolderZipRequestObject) (generated.DownloadFolderZipResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	archive, err := h.service.StreamFolderZip(ctx, userID, request.Id)
	if err != nil {
		return nil, err
	}
	disposition := storage.ContentDisposition(archive.FileName)
	cache, csp, noSniff := courseMediaPrivCacheControl, mediaCSP, mediaNoSniff
	return generated.DownloadFolderZip200ApplicationzipResponse{
		Body: archive.Body,
		Headers: generated.DownloadFolderZip200ResponseHeaders{
			ContentDisposition:    &disposition,
			CacheControl:          &cache,
			ContentSecurityPolicy: &csp,
			XContentTypeOptions:   &noSniff,
		},
	}, nil
}

// ---- book chapters ----

// ListBookChapters implements generated.StrictServerInterface.
func (h *Handler) ListBookChapters(ctx context.Context, request generated.ListBookChaptersRequestObject) (generated.ListBookChaptersResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	chapters, err := h.service.ListBookChapters(ctx, userID, request.Id)
	if err != nil {
		return nil, err
	}
	return generated.ListBookChapters200JSONResponse{Items: bookChapterResponses(chapters)}, nil
}

// CreateBookChapter implements generated.StrictServerInterface.
func (h *Handler) CreateBookChapter(ctx context.Context, request generated.CreateBookChapterRequestObject) (generated.CreateBookChapterResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	created, err := h.service.CreateBookChapter(ctx, actorID, request.Id, NewBookChapter{
		Title:        body.Title,
		ContentHTML:  valueOr(body.ContentHtml, ""),
		IsSubchapter: valueOr(body.IsSubchapter, false),
		Hidden:       valueOr(body.Hidden, false),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateBookChapter201JSONResponse(bookChapterResponse(created)), nil
}

// UpdateBookChapter implements generated.StrictServerInterface.
func (h *Handler) UpdateBookChapter(ctx context.Context, request generated.UpdateBookChapterRequestObject) (generated.UpdateBookChapterResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	updated, err := h.service.UpdateBookChapter(ctx, actorID, request.Id, request.ChapterId, BookChapterChanges{
		Title:        body.Title,
		ContentHTML:  body.ContentHtml,
		IsSubchapter: body.IsSubchapter,
		Hidden:       body.Hidden,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateBookChapter200JSONResponse(bookChapterResponse(updated)), nil
}

// DeleteBookChapter implements generated.StrictServerInterface.
func (h *Handler) DeleteBookChapter(ctx context.Context, request generated.DeleteBookChapterRequestObject) (generated.DeleteBookChapterResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeleteBookChapter(ctx, actorID, request.Id, request.ChapterId); err != nil {
		return nil, err
	}
	return generated.DeleteBookChapter204Response{}, nil
}

// ReorderBookChapters implements generated.StrictServerInterface.
func (h *Handler) ReorderBookChapters(ctx context.Context, request generated.ReorderBookChaptersRequestObject) (generated.ReorderBookChaptersResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	reordered, err := h.service.ReorderBookChapters(ctx, actorID, request.Id, request.Body.ChapterIds)
	if err != nil {
		return nil, err
	}
	return generated.ReorderBookChapters200JSONResponse{Items: bookChapterResponses(reordered)}, nil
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

func textMediaResponse(tm *TextMedia) *generated.ActivityTextMedia {
	if tm == nil {
		return nil
	}
	return &generated.ActivityTextMedia{ContentHtml: tm.ContentHTML}
}

func folderFileResponses(files []FolderFileItem) []generated.FolderFile {
	responses := make([]generated.FolderFile, len(files))
	for i, f := range files {
		responses[i] = generated.FolderFile{
			Id: f.ID, ActivityId: f.ActivityID, OriginalFilename: f.OriginalFilename,
			ContentType: f.ContentType, SizeBytes: f.SizeBytes, Position: int(f.Position),
			DownloadUrl: f.DownloadURL, DownloadExpiresAt: f.DownloadExpiresAt, CreatedAt: f.CreatedAt,
		}
	}
	return responses
}

func bookChapterResponse(ch BookChapter) generated.BookChapter {
	return generated.BookChapter{
		Id: ch.ID, ActivityId: ch.ActivityID, Title: ch.Title, ContentHtml: ch.ContentHTML,
		IsSubchapter: ch.IsSubchapter, Position: int(ch.Position), Hidden: ch.Hidden,
		CreatedAt: ch.CreatedAt, UpdatedAt: ch.UpdatedAt,
	}
}

func bookChapterResponses(chapters []BookChapter) []generated.BookChapter {
	responses := make([]generated.BookChapter, len(chapters))
	for i, ch := range chapters {
		responses[i] = bookChapterResponse(ch)
	}
	return responses
}

func itemResponses(items []Item) []generated.Activity {
	responses := make([]generated.Activity, len(items))
	for i, item := range items {
		responses[i] = itemResponse(item)
	}
	return responses
}

func itemResponse(item Item) generated.Activity {
	return generated.Activity{
		Id: item.ID, CourseId: item.CourseID, SectionId: item.SectionID,
		Kind: generated.ActivityKind(item.Kind), Title: item.Title, Summary: item.Summary,
		Position: int(item.Position), IsVisible: item.IsVisible, Resource: resourceResponse(item.Resource),
		TextMedia: textMediaResponse(item.TextMedia),
		CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt,
	}
}

func detailResponse(detail Detail) generated.ActivityDetail {
	response := generated.ActivityDetail{
		Id: detail.ID, CourseId: detail.CourseID, SectionId: detail.SectionID,
		Kind: generated.ActivityKind(detail.Kind), Title: detail.Title, Summary: detail.Summary,
		Position: int(detail.Position), IsVisible: detail.IsVisible, Resource: resourceResponse(detail.Resource),
		TextMedia: textMediaResponse(detail.TextMedia),
		CreatedAt: detail.CreatedAt, UpdatedAt: detail.UpdatedAt,
	}
	if detail.Page != nil {
		response.Page = &generated.ActivityPage{
			ContentFormat: generated.ContentFormat(detail.Page.Format), Body: detail.Page.Body,
		}
	}
	if detail.FolderFiles != nil {
		files := folderFileResponses(detail.FolderFiles)
		response.FolderFiles = &files
	}
	if detail.BookChapters != nil {
		chapters := bookChapterResponses(detail.BookChapters)
		response.BookChapters = &chapters
	}
	if detail.DownloadURL != "" {
		response.DownloadUrl = &detail.DownloadURL
		response.DownloadExpiresAt = &detail.DownloadExpiresAt
	}
	return response
}
