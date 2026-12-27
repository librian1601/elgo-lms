package database

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

const formMemory = 1 << 20

// Handler implements the Database operations of generated.StrictServerInterface.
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

func valueOr[T any](p *T, fallback T) T {
	if p == nil {
		return fallback
	}
	return *p
}

func optionalTime(field nullable.Nullable[time.Time]) (OptionalTime, error) {
	if !field.IsSpecified() {
		return OptionalTime{}, nil
	}
	if field.IsNull() {
		return OptionalTime{Set: true}, nil
	}
	v, err := field.Get()
	if err != nil {
		return OptionalTime{}, fmt.Errorf("database: %w: %w", apperr.ErrValidation, err)
	}
	return OptionalTime{Set: true, Value: &v}, nil
}

func optionalInt32(field nullable.Nullable[int]) (OptionalInt32, error) {
	if !field.IsSpecified() {
		return OptionalInt32{}, nil
	}
	if field.IsNull() {
		return OptionalInt32{Set: true}, nil
	}
	v, err := field.Get()
	if err != nil {
		return OptionalInt32{}, fmt.Errorf("database: %w: %w", apperr.ErrValidation, err)
	}
	clamped := clampIntToInt32(v)
	return OptionalInt32{Set: true, Value: &clamped}, nil
}

func clampIntToInt32(v int) int32 {
	if v < -2147483648 {
		return -1
	}
	if v > 2147483647 {
		return MaxEntriesPerUserLimit + 1
	}
	return int32(v) // #nosec G115 -- bounds checked above
}

func nullableIntPtr(field nullable.Nullable[int]) (*int32, error) {
	opt, err := optionalInt32(field)
	if err != nil {
		return nil, err
	}
	return opt.Value, nil
}

// CreateDatabase implements generated.StrictServerInterface.
func (h *Handler) CreateDatabase(ctx context.Context, req generated.CreateDatabaseRequestObject) (generated.CreateDatabaseResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, apperr.ErrValidation
	}
	maxEntries, err := nullableIntPtr(req.Body.MaxEntriesPerUser)
	if err != nil {
		return nil, err
	}
	detail, err := h.service.CreateDatabase(ctx, actorID, req.CourseId, req.SectionId, NewDatabase{
		Title:               req.Body.Title,
		Summary:             valueOr(req.Body.Summary, ""),
		IsVisible:           valueOr(req.Body.IsVisible, true),
		RequireApproval:     req.Body.RequireApproval,
		AllowStudentEntries: req.Body.AllowStudentEntries,
		MaxEntriesPerUser:   maxEntries,
		OpenAt:              req.Body.OpenAt,
		CloseAt:             req.Body.CloseAt,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateDatabase201JSONResponse(detailResponse(detail)), nil
}

// GetDatabase implements generated.StrictServerInterface.
func (h *Handler) GetDatabase(ctx context.Context, req generated.GetDatabaseRequestObject) (generated.GetDatabaseResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	detail, err := h.service.GetDatabase(ctx, userID, req.ActivityId)
	if err != nil {
		return nil, err
	}
	return generated.GetDatabase200JSONResponse(detailResponse(detail)), nil
}

// UpdateDatabase implements generated.StrictServerInterface.
func (h *Handler) UpdateDatabase(ctx context.Context, req generated.UpdateDatabaseRequestObject) (generated.UpdateDatabaseResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, apperr.ErrValidation
	}
	maxEntries, err := optionalInt32(req.Body.MaxEntriesPerUser)
	if err != nil {
		return nil, err
	}
	openAt, err := optionalTime(req.Body.OpenAt)
	if err != nil {
		return nil, err
	}
	closeAt, err := optionalTime(req.Body.CloseAt)
	if err != nil {
		return nil, err
	}
	detail, err := h.service.UpdateDatabase(ctx, actorID, req.ActivityId, DatabaseChanges{
		Activity: ActivityChanges{
			Title:     req.Body.Title,
			Summary:   req.Body.Summary,
			IsVisible: req.Body.IsVisible,
		},
		RequireApproval:     req.Body.RequireApproval,
		AllowStudentEntries: req.Body.AllowStudentEntries,
		MaxEntriesPerUser:   maxEntries,
		OpenAt:              openAt,
		CloseAt:             closeAt,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateDatabase200JSONResponse(detailResponse(detail)), nil
}

// CreateDatabaseField implements generated.StrictServerInterface.
func (h *Handler) CreateDatabaseField(ctx context.Context, req generated.CreateDatabaseFieldRequestObject) (generated.CreateDatabaseFieldResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, apperr.ErrValidation
	}
	field, err := h.service.CreateField(ctx, actorID, req.ActivityId, FieldInput{
		Name:        req.Body.Name,
		FieldType:   string(req.Body.FieldType),
		Description: valueOr(req.Body.Description, ""),
		Required:    valueOr(req.Body.Required, false),
		ShowInList:  valueOr(req.Body.ShowInList, true),
		Options:     valueOr(req.Body.Options, []string{}),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateDatabaseField201JSONResponse(fieldResponse(field)), nil
}

// UpdateDatabaseField implements generated.StrictServerInterface.
func (h *Handler) UpdateDatabaseField(ctx context.Context, req generated.UpdateDatabaseFieldRequestObject) (generated.UpdateDatabaseFieldResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, apperr.ErrValidation
	}
	field, err := h.service.UpdateField(ctx, actorID, req.ActivityId, req.FieldId, FieldInput{
		Name:        req.Body.Name,
		FieldType:   string(req.Body.FieldType),
		Description: valueOr(req.Body.Description, ""),
		Required:    valueOr(req.Body.Required, false),
		ShowInList:  valueOr(req.Body.ShowInList, true),
		Options:     valueOr(req.Body.Options, []string{}),
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateDatabaseField200JSONResponse(fieldResponse(field)), nil
}

// DeleteDatabaseField implements generated.StrictServerInterface.
func (h *Handler) DeleteDatabaseField(ctx context.Context, req generated.DeleteDatabaseFieldRequestObject) (generated.DeleteDatabaseFieldResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.service.DeleteField(ctx, actorID, req.ActivityId, req.FieldId); err != nil {
		return nil, err
	}
	return generated.DeleteDatabaseField204Response{}, nil
}

// ReorderDatabaseFields implements generated.StrictServerInterface.
func (h *Handler) ReorderDatabaseFields(ctx context.Context, req generated.ReorderDatabaseFieldsRequestObject) (generated.ReorderDatabaseFieldsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, apperr.ErrValidation
	}
	fields, err := h.service.ReorderFields(ctx, actorID, req.ActivityId, req.Body.FieldIds)
	if err != nil {
		return nil, err
	}
	items := make([]generated.DatabaseField, len(fields))
	for i, f := range fields {
		items[i] = fieldResponse(f)
	}
	return generated.ReorderDatabaseFields200JSONResponse{Items: items}, nil
}

// ListDatabaseEntries implements generated.StrictServerInterface.
func (h *Handler) ListDatabaseEntries(ctx context.Context, req generated.ListDatabaseEntriesRequestObject) (generated.ListDatabaseEntriesResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	p := req.Params
	status := ""
	if p.Status != nil {
		status = string(*p.Status)
	}
	sortMode := ""
	if p.Sort != nil {
		sortMode = string(*p.Sort)
	}
	sortDir := ""
	if p.SortDir != nil {
		sortDir = string(*p.SortDir)
	}
	page, err := h.service.ListEntries(ctx, userID, req.ActivityId, ListQuery{
		Q:             valueOr(p.Q, ""),
		Status:        status,
		FilterFieldID: p.FilterFieldId,
		FilterValue:   valueOr(p.FilterValue, ""),
		Sort:          sortMode,
		SortFieldID:   p.SortFieldId,
		SortDir:       sortDir,
		Limit:         valueOr(p.Limit, DefaultPageLimit),
		Offset:        valueOr(p.Offset, 0),
	})
	if err != nil {
		return nil, err
	}
	items := make([]generated.DatabaseEntry, len(page.Items))
	for i, e := range page.Items {
		items[i] = entryResponse(e)
	}
	return generated.ListDatabaseEntries200JSONResponse{
		Items:  items,
		Total:  page.Total,
		Limit:  page.Limit,
		Offset: page.Offset,
	}, nil
}

// GetDatabaseEntry implements generated.StrictServerInterface.
func (h *Handler) GetDatabaseEntry(ctx context.Context, req generated.GetDatabaseEntryRequestObject) (generated.GetDatabaseEntryResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	detail, err := h.service.GetEntry(ctx, userID, req.ActivityId, req.EntryId)
	if err != nil {
		return nil, err
	}
	fields := make([]generated.DatabaseField, len(detail.Fields))
	for i, f := range detail.Fields {
		fields[i] = fieldResponse(f)
	}
	return generated.GetDatabaseEntry200JSONResponse{
		Entry:           entryResponse(detail.Entry),
		Fields:          fields,
		PreviousEntryId: detail.PreviousEntryID,
		NextEntryId:     detail.NextEntryID,
	}, nil
}

// CreateDatabaseEntry implements generated.StrictServerInterface.
func (h *Handler) CreateDatabaseEntry(ctx context.Context, req generated.CreateDatabaseEntryRequestObject) (generated.CreateDatabaseEntryResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	input, err := h.parseMultipartEntry(ctx, req.Body)
	if err != nil {
		return nil, err
	}
	created, err := h.service.CreateEntry(ctx, userID, req.ActivityId, input)
	if err != nil {
		return nil, err
	}
	return generated.CreateDatabaseEntry201JSONResponse(entryResponse(created)), nil
}

// UpdateDatabaseEntry implements generated.StrictServerInterface.
func (h *Handler) UpdateDatabaseEntry(ctx context.Context, req generated.UpdateDatabaseEntryRequestObject) (generated.UpdateDatabaseEntryResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	input, err := h.parseMultipartEntry(ctx, req.Body)
	if err != nil {
		return nil, err
	}
	updated, err := h.service.UpdateEntry(ctx, userID, req.ActivityId, req.EntryId, input)
	if err != nil {
		return nil, err
	}
	return generated.UpdateDatabaseEntry200JSONResponse(entryResponse(updated)), nil
}

// DeleteDatabaseEntry implements generated.StrictServerInterface.
func (h *Handler) DeleteDatabaseEntry(ctx context.Context, req generated.DeleteDatabaseEntryRequestObject) (generated.DeleteDatabaseEntryResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.service.DeleteEntry(ctx, userID, req.ActivityId, req.EntryId); err != nil {
		return nil, err
	}
	return generated.DeleteDatabaseEntry204Response{}, nil
}

// ApproveDatabaseEntry implements generated.StrictServerInterface.
func (h *Handler) ApproveDatabaseEntry(ctx context.Context, req generated.ApproveDatabaseEntryRequestObject) (generated.ApproveDatabaseEntryResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	approved, err := h.service.ApproveEntry(ctx, actorID, req.ActivityId, req.EntryId)
	if err != nil {
		return nil, err
	}
	return generated.ApproveDatabaseEntry200JSONResponse(entryResponse(approved)), nil
}

// ExportDatabaseEntriesCsv implements generated.StrictServerInterface.
func (h *Handler) ExportDatabaseEntriesCsv(ctx context.Context, req generated.ExportDatabaseEntriesCsvRequestObject) (generated.ExportDatabaseEntriesCsvResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	data, filename, err := h.service.ExportCSV(ctx, actorID, req.ActivityId)
	if err != nil {
		return nil, err
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": filename})
	cache := "private, no-store"
	nosniff := "nosniff"
	return generated.ExportDatabaseEntriesCsv200TextcsvCharsetUtf8Response{
		Body:          bytes.NewReader(data),
		ContentLength: int64(len(data)),
		Headers: generated.ExportDatabaseEntriesCsv200ResponseHeaders{
			ContentDisposition:  &disposition,
			CacheControl:        &cache,
			XContentTypeOptions: &nosniff,
		},
	}, nil
}

func (h *Handler) parseMultipartEntry(ctx context.Context, reader *multipart.Reader) (EntryInput, error) {
	if reader == nil {
		return EntryInput{}, apperr.Invalid("payload", "is required")
	}
	form, err := reader.ReadForm(formMemory)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return EntryInput{}, fmt.Errorf("database.parseMultipartEntry: %w", err)
		}
		return EntryInput{}, apperr.Invalid("payload", "invalid multipart form data")
	}
	defer func() {
		if remErr := form.RemoveAll(); remErr != nil {
			h.logger.DebugContext(ctx, "database multipart cleanup failed", slog.Any("error", remErr))
		}
	}()

	payloads := form.Value["payload"]
	if len(payloads) == 0 || strings.TrimSpace(payloads[0]) == "" {
		return EntryInput{}, apperr.Invalid("payload", "is required")
	}
	type entryValueDTO struct {
		FieldID      uuid.UUID `json:"field_id"`
		ValueText    *string   `json:"value_text"`
		ValueNumber  *float64  `json:"value_number"`
		ValueBool    *bool     `json:"value_bool"`
		ValueDate    *string   `json:"value_date"`
		ValueOptions []string  `json:"value_options"`
		RemoveFile   bool      `json:"remove_file"`
	}
	type entryPayloadDTO struct {
		Values []entryValueDTO `json:"values"`
	}
	var dto entryPayloadDTO
	if decErr := json.Unmarshal([]byte(payloads[0]), &dto); decErr != nil {
		return EntryInput{}, apperr.Invalid("payload", "must be valid JSON")
	}

	values := make([]EntryValueInput, len(dto.Values))
	for i, v := range dto.Values {
		values[i] = EntryValueInput(v)
	}

	files := make(map[uuid.UUID]UploadedFile)
	for formKey, headers := range form.File {
		if len(headers) == 0 {
			continue
		}
		if !strings.HasPrefix(formKey, "file_") {
			return EntryInput{}, apperr.Invalid(formKey, "unexpected file field name")
		}
		if len(headers) > 1 {
			return EntryInput{}, apperr.Invalid(formKey, "only one file per field is allowed")
		}
		fieldID, parseErr := uuid.Parse(strings.TrimPrefix(formKey, "file_"))
		if parseErr != nil {
			return EntryInput{}, apperr.Invalid(formKey, "invalid field id")
		}
		if len(files) >= MaxFilesPerEntry {
			return EntryInput{}, apperr.Invalid("file", "too many files in one entry")
		}
		fh := headers[0]
		if fh.Size > MaxFileSize {
			return EntryInput{}, apperr.Invalid(formKey, "exceeds maximum file size")
		}
		f, openErr := fh.Open()
		if openErr != nil {
			return EntryInput{}, apperr.Invalid(formKey, "could not read uploaded file")
		}
		data, readErr := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
		closeErr := f.Close()
		if readErr != nil || closeErr != nil {
			return EntryInput{}, apperr.Invalid(formKey, "could not read uploaded file")
		}
		if int64(len(data)) > MaxFileSize {
			return EntryInput{}, apperr.Invalid(formKey, "exceeds maximum file size")
		}
		files[fieldID] = UploadedFile{
			FieldID:     fieldID,
			FileName:    fh.Filename,
			ContentType: fh.Header.Get("Content-Type"),
			Data:        data,
		}
	}

	return EntryInput{Values: values, Files: files}, nil
}

// ---- Response mappers ----

func personResponse(p Person) generated.DatabasePerson {
	out := generated.DatabasePerson{
		Id:       p.ID,
		FullName: p.FullName,
	}
	if p.Email != "" {
		e := p.Email
		out.Email = &e
	}
	if p.AvatarURL != "" {
		u := p.AvatarURL
		out.AvatarUrl = &u
	}
	return out
}

func activityResponse(a Activity) generated.Activity {
	return generated.Activity{
		Id:        a.ID,
		CourseId:  a.CourseID,
		SectionId: a.SectionID,
		Kind:      generated.ActivityKind(a.Kind),
		Title:     a.Title,
		Summary:   a.Summary,
		Position:  int(a.Position),
		IsVisible: a.IsVisible,
		CreatedAt: a.CreatedAt,
		UpdatedAt: a.UpdatedAt,
	}
}

func settingsResponse(s Settings) generated.DatabaseSettings {
	var maxEnt nullable.Nullable[int]
	if s.MaxEntriesPerUser != nil {
		maxEnt = nullable.NewNullableWithValue(int(*s.MaxEntriesPerUser))
	} else {
		maxEnt = nullable.NewNullNullable[int]()
	}
	return generated.DatabaseSettings{
		ActivityId:          s.ActivityID,
		RequireApproval:     s.RequireApproval,
		AllowStudentEntries: s.AllowStudentEntries,
		MaxEntriesPerUser:   maxEnt,
		OpenAt:              s.OpenAt,
		CloseAt:             s.CloseAt,
		CreatedAt:           s.CreatedAt,
		UpdatedAt:           s.UpdatedAt,
	}
}

func fieldResponse(f Field) generated.DatabaseField {
	opts := f.Options
	if opts == nil {
		opts = []string{}
	}
	return generated.DatabaseField{
		Id:          f.ID,
		ActivityId:  f.ActivityID,
		Position:    int(f.Position),
		Name:        f.Name,
		FieldType:   generated.DatabaseFieldType(f.FieldType),
		Description: f.Description,
		Required:    f.Required,
		ShowInList:  f.ShowInList,
		Options:     opts,
		Locked:      f.Locked,
		CreatedAt:   f.CreatedAt,
		UpdatedAt:   f.UpdatedAt,
	}
}

func detailResponse(d Detail) generated.DatabaseDetail {
	fields := make([]generated.DatabaseField, len(d.Fields))
	for i, f := range d.Fields {
		fields[i] = fieldResponse(f)
	}
	return generated.DatabaseDetail{
		Activity: activityResponse(d.Activity),
		Settings: settingsResponse(d.Settings),
		Fields:   fields,
		Counts: generated.DatabaseCounts{
			ApprovedCount:  d.Counts.ApprovedCount,
			PendingCount:   d.Counts.PendingCount,
			MyEntriesCount: d.Counts.MyEntriesCount,
		},
		CanManage:      d.CanManage,
		CanAddEntry:    d.CanAddEntry,
		WindowStatus:   generated.DatabaseWindowStatus(d.WindowStatus),
		MaxUploadBytes: d.MaxUploadBytes,
		MaxImageBytes:  d.MaxImageBytes,
	}
}

func entryResponse(e Entry) generated.DatabaseEntry {
	vals := make([]generated.DatabaseEntryValue, len(e.Values))
	for i, v := range e.Values {
		dto := generated.DatabaseEntryValue{
			FieldId:     v.FieldID,
			FieldType:   generated.DatabaseFieldType(v.FieldType),
			ValueText:   v.ValueText,
			ValueNumber: v.ValueNumber,
			ValueBool:   v.ValueBool,
			ValueDate:   v.ValueDate,
		}
		if len(v.ValueOptions) > 0 {
			opts := append([]string(nil), v.ValueOptions...)
			dto.ValueOptions = &opts
		}
		if v.File != nil {
			dto.File = &generated.DatabaseFileValue{
				FileName:          v.File.FileName,
				FileSize:          v.File.FileSize,
				MimeType:          v.File.MimeType,
				DownloadUrl:       v.File.DownloadURL,
				DownloadExpiresAt: v.File.DownloadExpiresAt,
			}
		}
		vals[i] = dto
	}
	out := generated.DatabaseEntry{
		Id:         e.ID,
		ActivityId: e.ActivityID,
		Author:     personResponse(e.Author),
		Status:     generated.DatabaseEntryStatus(e.Status),
		ApprovedAt: e.ApprovedAt,
		CreatedAt:  e.CreatedAt,
		UpdatedAt:  e.UpdatedAt,
		CanEdit:    e.CanEdit,
		CanDelete:  e.CanDelete,
		CanApprove: e.CanApprove,
		Values:     vals,
	}
	if e.Approver != nil {
		ap := personResponse(*e.Approver)
		out.ApprovedBy = &ap
	}
	return out
}
