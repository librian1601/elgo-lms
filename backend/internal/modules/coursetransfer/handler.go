package coursetransfer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

const (
	backupNoSniff      = "nosniff"
	backupCacheControl = "private, no-store"
	maxFormFieldBytes  = 4 << 10
)

// Handler implements the course clone, backup, and restore endpoints of
// generated.StrictServerInterface.
type Handler struct {
	service *Service
	logger  *slog.Logger
}

// NewHandler creates a Handler.
func NewHandler(service *Service, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Handler{service: service, logger: logger}
}

func caller(ctx context.Context) (uuid.UUID, error) {
	id, ok := authctx.UserID(ctx)
	if !ok {
		return uuid.Nil, apperr.ErrUnauthorized
	}
	return id, nil
}

// CloneCourse implements generated.StrictServerInterface.
func (h *Handler) CloneCourse(ctx context.Context, request generated.CloneCourseRequestObject) (generated.CloneCourseResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	input := CloneInput{
		Title:      body.Title,
		ShortName:  body.ShortName,
		Code:       body.Code,
		CategoryID: body.CategoryId,
		Visible:    body.Visible,
	}
	if body.Status != nil {
		s := string(*body.Status)
		input.Status = &s
	}
	if body.Visibility != nil {
		v := string(*body.Visibility)
		input.Visibility = &v
	}
	res, err := h.service.Clone(ctx, actorID, request.Id, input)
	if err != nil {
		return nil, err
	}
	return generated.CloneCourse201JSONResponse(course.CourseDetailResponse(res.Course, res.Sections)), nil
}

// ExportCourseBackup implements generated.StrictServerInterface.
func (h *Handler) ExportCourseBackup(ctx context.Context, request generated.ExportCourseBackupRequestObject) (generated.ExportCourseBackupResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	stream, err := h.service.ExportBackup(ctx, actorID, request.Id)
	if err != nil {
		return nil, err
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": stream.Filename})
	noSniff := backupNoSniff
	cacheControl := backupCacheControl
	return generated.ExportCourseBackup200ApplicationzipResponse{
		Body:          stream.Body,
		ContentLength: stream.Size,
		Headers: generated.ExportCourseBackup200ResponseHeaders{
			CacheControl:        &cacheControl,
			ContentDisposition:  &disposition,
			XContentTypeOptions: &noSniff,
		},
	}, nil
}

// RestoreCourseBackup implements generated.StrictServerInterface.
func (h *Handler) RestoreCourseBackup(ctx context.Context, request generated.RestoreCourseBackupRequestObject) (generated.RestoreCourseBackupResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.AuthorizeRestore(ctx, actorID); err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.Invalid("file", "is required")
	}

	input, tmpFile, err := h.readRestoreMultipart(ctx, request.Body)
	if tmpFile != nil {
		defer func() {
			if closeErr := errors.Join(tmpFile.Close(), os.Remove(tmpFile.Name())); closeErr != nil {
				h.logger.WarnContext(ctx, "remove temporary restore upload", slog.Any("error", closeErr))
			}
		}()
	}
	if err != nil {
		return nil, err
	}

	res, err := h.service.RestoreBackup(ctx, actorID, input)
	if err != nil {
		return nil, err
	}
	return generated.RestoreCourseBackup201JSONResponse(course.CourseDetailResponse(res.Course, res.Sections)), nil
}

func (h *Handler) readRestoreMultipart(ctx context.Context, reader *multipart.Reader) (RestoreInput, *os.File, error) {
	var input RestoreInput
	var tmpFile *os.File
	var hasFile bool

	cleanupTmp := func() {
		if tmpFile != nil {
			if rmErr := errors.Join(tmpFile.Close(), os.Remove(tmpFile.Name())); rmErr != nil {
				h.logger.WarnContext(ctx, "remove failed restore upload temp file", slog.Any("error", rmErr))
			}
			tmpFile = nil
		}
	}
	closePart := func(p *multipart.Part) {
		if closeErr := p.Close(); closeErr != nil {
			h.logger.WarnContext(ctx, "close multipart part", slog.Any("error", closeErr))
		}
	}

	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			cleanupTmp()
			var maxBytesErr *http.MaxBytesError
			if errors.As(err, &maxBytesErr) {
				return RestoreInput{}, nil, backupErr(CodeBackupTooLarge, fmt.Sprintf("backup file exceeds %d MiB limit", MaxBackupBytes>>20))
			}
			return RestoreInput{}, nil, apperr.Invalid("file", "could not read multipart form")
		}

		name := part.FormName()
		switch name {
		case "file":
			if hasFile {
				closePart(part)
				cleanupTmp()
				return RestoreInput{}, nil, apperr.Invalid("file", "only one backup file may be uploaded")
			}
			tmp, err := os.CreateTemp("", "elgo-restore-upload-*.elgo")
			if err != nil {
				closePart(part)
				cleanupTmp()
				return RestoreInput{}, nil, fmt.Errorf("coursetransfer.readRestoreMultipart: %w", err)
			}
			tmpFile = tmp
			n, copyErr := io.Copy(tmp, io.LimitReader(part, MaxBackupBytes+1))
			closeErr := part.Close()
			if copyErr != nil {
				cleanupTmp()
				var maxBytesErr *http.MaxBytesError
				if errors.As(copyErr, &maxBytesErr) {
					return RestoreInput{}, nil, backupErr(CodeBackupTooLarge, fmt.Sprintf("backup file exceeds %d MiB limit", MaxBackupBytes>>20))
				}
				return RestoreInput{}, nil, apperr.Invalid("file", "failed to read uploaded file")
			}
			if closeErr != nil {
				cleanupTmp()
				return RestoreInput{}, nil, apperr.Invalid("file", "failed to close uploaded file part")
			}
			if n > MaxBackupBytes {
				cleanupTmp()
				return RestoreInput{}, nil, backupErr(CodeBackupTooLarge, fmt.Sprintf("backup file exceeds %d MiB limit", MaxBackupBytes>>20))
			}
			if _, seekErr := tmp.Seek(0, io.SeekStart); seekErr != nil {
				cleanupTmp()
				return RestoreInput{}, nil, fmt.Errorf("coursetransfer.readRestoreMultipart: seek: %w", seekErr)
			}
			input.Archive = tmp
			input.Size = n
			input.Filename = part.FileName()
			hasFile = true

		case "category_id", "title", "short_name", "code", "status", "visibility", "visible":
			raw, readErr := readSmallField(part)
			if readErr != nil {
				cleanupTmp()
				return RestoreInput{}, nil, apperr.Invalid(name, "is too long")
			}
			val := strings.TrimSpace(raw)
			if val == "" {
				continue
			}
			switch name {
			case "category_id":
				parsedID, parseErr := uuid.Parse(val)
				if parseErr != nil {
					cleanupTmp()
					return RestoreInput{}, nil, apperr.Invalid("category_id", "must be a valid UUID")
				}
				input.CategoryID = &parsedID
			case "title":
				input.Title = &val
			case "short_name":
				input.ShortName = &val
			case "code":
				input.Code = &val
			case "status":
				input.Status = &val
			case "visibility":
				input.Visibility = &val
			case "visible":
				b, parseErr := strconv.ParseBool(val)
				if parseErr != nil {
					cleanupTmp()
					return RestoreInput{}, nil, apperr.Invalid("visible", "must be true or false")
				}
				input.Visible = &b
			}
		default:
			closePart(part)
		}
	}

	if !hasFile {
		cleanupTmp()
		return RestoreInput{}, nil, apperr.Invalid("file", "is required")
	}
	return input, tmpFile, nil
}

func readSmallField(part *multipart.Part) (string, error) {
	data, err := io.ReadAll(io.LimitReader(part, maxFormFieldBytes+1))
	closeErr := part.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if len(data) > maxFormFieldBytes {
		return "", apperr.ErrValidation
	}
	return string(data), nil
}
