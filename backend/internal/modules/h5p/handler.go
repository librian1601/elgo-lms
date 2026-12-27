package h5p

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// formMemory is how much of an upload is kept in memory; the rest is spooled.
const formMemory = 1 << 20

// Handler implements the H5P operations of generated.StrictServerInterface.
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

// ---- requests ----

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
		return form{}, fmt.Errorf("h5p: read form: %w: %w", apperr.ErrValidation, err)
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
	changes, err := readFields(parsed.Value)
	if err != nil {
		cleanup()
		return form{}, err
	}
	switch files := parsed.File["file"]; len(files) {
	case 0:
	case 1:
		if content, err = files[0].Open(); err != nil {
			cleanup()
			return form{}, fmt.Errorf("h5p: open upload: %w", err)
		}
		changes.Package = &Upload{Filename: files[0].Filename, Size: files[0].Size, Content: content}
	default:
		cleanup()
		return form{}, apperr.Invalid("file", "exactly one file is required")
	}
	return form{changes: changes, close: cleanup}, nil
}

func readFields(values map[string][]string) (Changes, error) {
	field := func(name string) *string {
		if given := values[name]; len(given) > 0 {
			return &given[0]
		}
		return nil
	}
	changes := Changes{
		Activity: ActivityChanges{Title: field("title"), Summary: field("summary")},
	}
	if raw := field("is_visible"); raw != nil {
		visible, err := strconv.ParseBool(*raw)
		if err != nil {
			return Changes{}, apperr.Invalid("is_visible", "must be true or false")
		}
		changes.Activity.IsVisible = &visible
	}
	var err error
	instant := func(raw string) (time.Time, error) { return time.Parse(time.RFC3339, raw) }
	if changes.OpenAt, err = clearable("open_at", field("open_at"), "must be an RFC 3339 time", instant); err != nil {
		return Changes{}, err
	}
	if changes.CloseAt, err = clearable("close_at", field("close_at"), "must be an RFC 3339 time", instant); err != nil {
		return Changes{}, err
	}
	return changes, nil
}

// clearable reads a setting that an empty form field removes: a form has no
// other way to say null.
func clearable[T any](name string, raw *string, problem string, parse func(string) (T, error)) (Optional[T], error) {
	if raw == nil {
		return Optional[T]{}, nil
	}
	text := strings.TrimSpace(*raw)
	if text == "" {
		return Optional[T]{Set: true}, nil
	}
	value, err := parse(text)
	if err != nil {
		return Optional[T]{}, apperr.Invalid(name, problem)
	}
	return Optional[T]{Set: true, Value: &value}, nil
}

// ---- operations ----

// CreateH5p implements generated.StrictServerInterface.
func (h *Handler) CreateH5p(ctx context.Context, request generated.CreateH5pRequestObject) (generated.CreateH5pResponseObject, error) {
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
	detail, err := h.service.Create(ctx, actorID, request.CourseId, request.SectionId, input.changes)
	if err != nil {
		return nil, err
	}
	return generated.CreateH5p201JSONResponse(detailResponse(detail)), nil
}

// GetH5p implements generated.StrictServerInterface.
func (h *Handler) GetH5p(ctx context.Context, request generated.GetH5pRequestObject) (generated.GetH5pResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	detail, err := h.service.Get(ctx, userID, request.ActivityId)
	if err != nil {
		return nil, err
	}
	return generated.GetH5p200JSONResponse(detailResponse(detail)), nil
}

// UpdateH5p implements generated.StrictServerInterface.
func (h *Handler) UpdateH5p(ctx context.Context, request generated.UpdateH5pRequestObject) (generated.UpdateH5pResponseObject, error) {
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
	return generated.UpdateH5p200JSONResponse(detailResponse(detail)), nil
}

// LaunchH5p implements generated.StrictServerInterface.
func (h *Handler) LaunchH5p(ctx context.Context, request generated.LaunchH5pRequestObject) (generated.LaunchH5pResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	launch, err := h.service.Launch(ctx, userID, request.ActivityId)
	if err != nil {
		return nil, err
	}
	return generated.LaunchH5p200JSONResponse{
		Token: launch.Token, BasePath: launch.BasePath, Href: launch.Href, Nonce: launch.Nonce,
		RevisionId: launch.RevisionID, ExpiresAt: launch.ExpiresAt, Mode: generated.H5pMode(launch.Mode),
	}, nil
}

// RecordH5pStatements implements generated.StrictServerInterface.
func (h *Handler) RecordH5pStatements(ctx context.Context, request generated.RecordH5pStatementsRequestObject) (generated.RecordH5pStatementsResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	report := Report{Session: request.Body.Session, Statements: make([]Statement, len(request.Body.Statements))}
	for i, given := range request.Body.Statements {
		report.Statements[i] = statementOf(given)
	}
	result, err := h.service.Record(ctx, userID, request.ActivityId, report)
	if err != nil {
		return nil, err
	}
	return generated.RecordH5pStatements200JSONResponse(resultResponse(result)), nil
}

// ListH5pResults implements generated.StrictServerInterface.
func (h *Handler) ListH5pResults(ctx context.Context, request generated.ListH5pResultsRequestObject) (generated.ListH5pResultsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	page, err := h.service.ListResults(ctx, actorID, request.ActivityId, Paging{
		Limit:  valueOr(request.Params.Limit, DefaultPageSize),
		Offset: valueOr(request.Params.Offset, 0),
	})
	if err != nil {
		return nil, err
	}
	items := make([]generated.H5pResultRow, len(page.Items))
	for i, row := range page.Items {
		items[i] = generated.H5pResultRow{Result: resultResponse(row.Result), Participant: participantResponse(row.Participant)}
	}
	return generated.ListH5pResults200JSONResponse{
		Items: items, Total: page.Stats.Participants, Limit: page.Paging.Limit, Offset: page.Paging.Offset,
		Stats: generated.H5pResultStats{
			ParticipantCount: page.Stats.Participants, CompletedCount: page.Stats.Completed, PassedCount: page.Stats.Passed,
		},
	}, nil
}

// ExportH5pResultsCsv implements generated.StrictServerInterface.
func (h *Handler) ExportH5pResultsCsv(ctx context.Context, request generated.ExportH5pResultsCsvRequestObject) (generated.ExportH5pResultsCsvResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	export, err := h.service.ExportCSV(ctx, actorID, request.ActivityId)
	if err != nil {
		return nil, err
	}
	disposition := storage.ContentDisposition(export.Filename)
	cache := "private, no-store"
	return generated.ExportH5pResultsCsv200TextcsvCharsetUtf8Response{
		Body:          bytes.NewReader(export.Content),
		ContentLength: int64(len(export.Content)),
		Headers: generated.ExportH5pResultsCsv200ResponseHeaders{
			ContentDisposition: &disposition,
			CacheControl:       &cache,
		},
	}, nil
}

func statementOf(given generated.H5pStatement) Statement {
	statement := Statement{Sequence: given.Sequence, Verb: given.Verb, Root: given.IsRoot}
	if given.Result == nil {
		return statement
	}
	statement.Completion, statement.Success = given.Result.Completion, given.Result.Success
	statement.Duration = valueOr(given.Result.Duration, "")
	if score := given.Result.Score; score != nil {
		statement.Score = Score{Raw: score.Raw, Min: score.Min, Max: score.Max, Scaled: score.Scaled}
	}
	return statement
}

// ---- responses ----

func nullableOf[T any](value *T) nullable.Nullable[T] {
	if value == nil {
		return nullable.NewNullNullable[T]()
	}
	return nullable.NewNullableWithValue(*value)
}

func detailResponse(d Detail) generated.H5pDetail {
	response := generated.H5pDetail{
		Activity: generated.Activity{
			Id: d.Activity.ID, CourseId: d.Activity.CourseID, SectionId: d.Activity.SectionID,
			Kind: generated.ActivityKind(d.Activity.Kind), Title: d.Activity.Title, Summary: d.Activity.Summary,
			Position: int(d.Activity.Position), IsVisible: d.Activity.IsVisible,
			CreatedAt: d.Activity.CreatedAt, UpdatedAt: d.Activity.UpdatedAt,
		},
		Package: generated.H5pPackage{
			RevisionId: d.Package.RevisionID, Filename: d.Package.Filename, Size: d.Package.Size,
			FileCount: int(d.Package.FileCount), TotalExtractedBytes: d.Package.TotalBytes, Title: d.Package.Title,
			MainLibrary: d.Package.MainLibrary, MainLibraryVersion: d.Package.MainLibraryVersion, UploadedAt: d.Package.UpdatedAt,
		},
		OpenAt: nullableOf(d.Package.Window.OpenAt), CloseAt: nullableOf(d.Package.Window.CloseAt),
		IsOpen: d.IsOpen, CanManage: d.CanManage, CanStart: d.CanStart, Result: nullable.NewNullNullable[generated.H5pResult](),
		ResultCount: d.ResultCount, MaxUploadBytes: d.MaxUploadBytes,
	}
	if d.Result != nil {
		response.Result.Set(resultResponse(*d.Result))
	}
	return response
}

func resultResponse(r Result) generated.H5pResult {
	return generated.H5pResult{
		Status: generated.H5pStatus(r.Status), Completed: r.Completed, Success: nullableOf(r.Success),
		ScoreRaw: nullableOf(r.Score.Raw), ScoreMin: nullableOf(r.Score.Min), ScoreMax: nullableOf(r.Score.Max),
		ScoreScaled: nullableOf(r.Score.Scaled), DurationSeconds: int(r.DurationSeconds), StatementCount: int(r.StatementCount),
		LastVerb: nullableOf(r.LastVerb), FirstInteractedAt: r.FirstInteractedAt, CompletedAt: nullableOf(r.CompletedAt),
		UpdatedAt: r.UpdatedAt,
	}
}

func participantResponse(p Person) generated.H5pParticipant {
	response := generated.H5pParticipant{UserId: p.ID, FullName: p.FullName}
	if p.Email != "" {
		response.Email = &p.Email
	}
	if p.AvatarURL != "" {
		response.AvatarUrl = &p.AvatarURL
	}
	return response
}
