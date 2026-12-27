package scorm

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
	"github.com/librian1601/elgo-lms/backend/internal/platform/imsmanifest"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// formMemory is how much of an upload is kept in memory; the rest is spooled.
const formMemory = 1 << 20

// Handler implements the SCORM operations of generated.StrictServerInterface.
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
		return form{}, fmt.Errorf("scorm: read form: %w: %w", apperr.ErrValidation, err)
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
			return form{}, fmt.Errorf("scorm: open upload: %w", err)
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
		Activity:      ActivityChanges{Title: field("title"), Summary: field("summary")},
		GradingMethod: field("grading_method"),
	}
	if raw := field("is_visible"); raw != nil {
		visible, err := strconv.ParseBool(*raw)
		if err != nil {
			return Changes{}, apperr.Invalid("is_visible", "must be true or false")
		}
		changes.Activity.IsVisible = &visible
	}
	if raw := field("max_score"); raw != nil {
		score, err := strconv.ParseFloat(strings.TrimSpace(*raw), 64)
		if err != nil {
			return Changes{}, apperr.Invalid("max_score", "must be a number")
		}
		changes.MaxScore = &score
	}
	var err error
	if changes.MaxAttempts, err = clearable("max_attempts", field("max_attempts"), "must be a whole number", func(raw string) (int32, error) {
		n, parseErr := strconv.ParseInt(raw, 10, 32)
		return int32(n), parseErr // #nosec G115 -- parsed as 32 bits
	}); err != nil {
		return Changes{}, err
	}
	if changes.PassingScore, err = clearable("passing_score", field("passing_score"), "must be a number", func(raw string) (float64, error) {
		return strconv.ParseFloat(raw, 64)
	}); err != nil {
		return Changes{}, err
	}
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

// CreateScorm implements generated.StrictServerInterface.
func (h *Handler) CreateScorm(ctx context.Context, request generated.CreateScormRequestObject) (generated.CreateScormResponseObject, error) {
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
	return generated.CreateScorm201JSONResponse(detailResponse(detail)), nil
}

// GetScorm implements generated.StrictServerInterface.
func (h *Handler) GetScorm(ctx context.Context, request generated.GetScormRequestObject) (generated.GetScormResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	detail, err := h.service.Get(ctx, userID, request.ActivityId)
	if err != nil {
		return nil, err
	}
	return generated.GetScorm200JSONResponse(detailResponse(detail)), nil
}

// UpdateScorm implements generated.StrictServerInterface.
func (h *Handler) UpdateScorm(ctx context.Context, request generated.UpdateScormRequestObject) (generated.UpdateScormResponseObject, error) {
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
	return generated.UpdateScorm200JSONResponse(detailResponse(detail)), nil
}

// LaunchScorm implements generated.StrictServerInterface.
func (h *Handler) LaunchScorm(ctx context.Context, request generated.LaunchScormRequestObject) (generated.LaunchScormResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	launch, err := h.service.Launch(ctx, userID, request.ActivityId, request.Body.ScoId)
	if err != nil {
		return nil, err
	}
	response := generated.LaunchScorm200JSONResponse{
		Token: launch.Token, BasePath: launch.BasePath, Href: launch.Href, Nonce: launch.Nonce,
		RevisionId: launch.RevisionID, ExpiresAt: launch.ExpiresAt, ScoId: launch.SCOID,
		Mode: generated.ScormMode(launch.Mode), Attempt: nullable.NewNullNullable[generated.ScormAttempt](),
	}
	if launch.Attempt != nil {
		response.Attempt.Set(attemptResponse(launch.Settings, *launch.Attempt))
	}
	return response, nil
}

// CommitScormAttempt implements generated.StrictServerInterface.
func (h *Handler) CommitScormAttempt(ctx context.Context, request generated.CommitScormAttemptRequestObject) (generated.CommitScormAttemptResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	attempt, settings, err := h.service.Track(ctx, userID, request.ActivityId, request.AttemptId, Report{
		SCOID: request.Body.ScoId, Values: request.Body.Values,
	})
	if err != nil {
		return nil, err
	}
	return generated.CommitScormAttempt200JSONResponse(attemptResponse(settings, attempt)), nil
}

// TerminateScormAttempt implements generated.StrictServerInterface.
func (h *Handler) TerminateScormAttempt(ctx context.Context, request generated.TerminateScormAttemptRequestObject) (generated.TerminateScormAttemptResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	attempt, settings, err := h.service.Track(ctx, userID, request.ActivityId, request.AttemptId, Report{
		SCOID: request.Body.ScoId, Values: valueOr(request.Body.Values, nil),
		Terminate: true, BySCO: valueOr(request.Body.TerminatedBySco, false),
	})
	if err != nil {
		return nil, err
	}
	return generated.TerminateScormAttempt200JSONResponse(attemptResponse(settings, attempt)), nil
}

// ListScormAttempts implements generated.StrictServerInterface.
func (h *Handler) ListScormAttempts(ctx context.Context, request generated.ListScormAttemptsRequestObject) (generated.ListScormAttemptsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	page, err := h.service.ListAttempts(ctx, actorID, request.ActivityId, Paging{
		Limit:  valueOr(request.Params.Limit, DefaultPageSize),
		Offset: valueOr(request.Params.Offset, 0),
	})
	if err != nil {
		return nil, err
	}
	items := make([]generated.ScormAttemptRow, len(page.Items))
	for i, row := range page.Items {
		items[i] = generated.ScormAttemptRow{
			Attempt: attemptResponse(page.Settings, row.Attempt), Participant: participantResponse(row.Participant),
			FinalScore: nullableOf(row.FinalScore),
		}
	}
	return generated.ListScormAttempts200JSONResponse{
		Items: items, Total: page.Stats.Attempts, Limit: page.Paging.Limit, Offset: page.Paging.Offset,
		Stats: generated.ScormAttemptStats{
			ParticipantCount: page.Stats.Participants, AttemptCount: page.Stats.Attempts, CompletedCount: page.Stats.Completed,
		},
	}, nil
}

// ExportScormAttemptsCsv implements generated.StrictServerInterface.
func (h *Handler) ExportScormAttemptsCsv(ctx context.Context, request generated.ExportScormAttemptsCsvRequestObject) (generated.ExportScormAttemptsCsvResponseObject, error) {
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
	return generated.ExportScormAttemptsCsv200TextcsvCharsetUtf8Response{
		Body:          bytes.NewReader(export.Content),
		ContentLength: int64(len(export.Content)),
		Headers: generated.ExportScormAttemptsCsv200ResponseHeaders{
			ContentDisposition: &disposition,
			CacheControl:       &cache,
		},
	}, nil
}

// ---- responses ----

func nullableOf[T any](value *T) nullable.Nullable[T] {
	if value == nil {
		return nullable.NewNullNullable[T]()
	}
	return nullable.NewNullableWithValue(*value)
}

func detailResponse(d Detail) generated.ScormDetail {
	settings := d.Package.Settings
	response := generated.ScormDetail{
		Activity: generated.Activity{
			Id: d.Activity.ID, CourseId: d.Activity.CourseID, SectionId: d.Activity.SectionID,
			Kind: generated.ActivityKind(d.Activity.Kind), Title: d.Activity.Title, Summary: d.Activity.Summary,
			Position: int(d.Activity.Position), IsVisible: d.Activity.IsVisible,
			CreatedAt: d.Activity.CreatedAt, UpdatedAt: d.Activity.UpdatedAt,
		},
		Package: generated.ScormPackage{
			RevisionId: d.Package.RevisionID, Version: generated.ScormVersion(d.Package.Version), Filename: d.Package.Filename,
			Size: d.Package.Size, FileCount: int(d.Package.FileCount), TotalExtractedBytes: d.Package.TotalBytes,
			ScoCount: len(imsmanifest.SCOs(d.Package.Items)), ManifestTitle: d.Package.ManifestTitle,
			DefaultScoId: d.Package.DefaultSCO, UploadedAt: d.Package.UpdatedAt,
		},
		Scos: itemsResponse(d.Package.Items),
		Settings: generated.ScormSettings{
			MaxScore: settings.MaxScore, MaxAttempts: nullable.NewNullNullable[int](),
			GradingMethod: generated.ScormGradingMethod(settings.GradingMethod), PassingScore: nullableOf(settings.PassingScore),
			OpenAt: nullableOf(settings.OpenAt), CloseAt: nullableOf(settings.CloseAt),
		},
		IsOpen: d.IsOpen, CanManage: d.CanManage, CanStart: d.CanStart, AttemptsLeft: nullableOf(d.AttemptsLeft),
		OpenAttemptId: nullable.NewNullNullable[uuid.UUID](), FinalScore: nullableOf(d.FinalScore),
		Attempts: make([]generated.ScormAttempt, len(d.Attempts)), ScoStates: make([]generated.ScormScoState, len(d.States)),
		AttemptCount: d.AttemptCount, MaxUploadBytes: d.MaxUploadBytes,
	}
	if settings.MaxAttempts != nil {
		response.Settings.MaxAttempts.Set(int(*settings.MaxAttempts))
	}
	if open := openAttempt(d.Attempts); open != nil {
		response.OpenAttemptId.Set(open.ID)
	}
	for i, attempt := range d.Attempts {
		response.Attempts[i] = attemptResponse(settings, attempt)
	}
	for i, state := range d.States {
		response.ScoStates[i] = generated.ScormScoState{
			ScoId: state.SCOID, CompletionStatus: generated.ScormCompletionStatus(state.Completion),
			SuccessStatus: generated.ScormSuccessStatus(state.Success), Score: scoreOf(state.Score),
		}
	}
	return response
}

func itemsResponse(items []imsmanifest.SCORMItem) []generated.ScormItem {
	out := make([]generated.ScormItem, len(items))
	for i, item := range items {
		out[i] = generated.ScormItem{
			Id: item.ID, Title: item.Title, Launchable: item.Href != "", IsSco: item.SCO != nil, Items: itemsResponse(item.Items),
		}
	}
	return out
}

// scoreOf rounds a score like the grade that follows from it.
func scoreOf(score *float64) nullable.Nullable[float64] {
	if score == nil {
		return nullable.NewNullNullable[float64]()
	}
	return nullable.NewNullableWithValue(round2(*score))
}

func attemptResponse(settings Settings, a Attempt) generated.ScormAttempt {
	return generated.ScormAttempt{
		Id: a.ID, AttemptNumber: int(a.Number), Status: generated.ScormAttemptStatus(a.Status),
		CompletionStatus: generated.ScormCompletionStatus(a.Completion),
		SuccessStatus:    generated.ScormSuccessStatus(settings.success(a)),
		Score:            scoreOf(a.Score), ScoreRaw: nullableOf(a.Raw), ScoreMin: nullableOf(a.Min), ScoreMax: nullableOf(a.Max),
		ScoreScaled: nullableOf(a.Scaled), TotalTimeSeconds: int(a.TotalTimeSeconds),
		StartedAt: a.StartedAt, LastAccessedAt: a.LastAccessedAt, CompletedAt: nullableOf(a.CompletedAt),
	}
}

func participantResponse(p Person) generated.ScormParticipant {
	response := generated.ScormParticipant{UserId: p.ID, FullName: p.FullName}
	if p.Email != "" {
		response.Email = &p.Email
	}
	if p.AvatarURL != "" {
		response.AvatarUrl = &p.AvatarURL
	}
	return response
}
