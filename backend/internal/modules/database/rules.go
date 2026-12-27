package database

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imagecheck"
	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

func normalizeTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	utc := t.UTC().Truncate(time.Microsecond)
	return &utc
}

func checkFieldType(fieldType string) error {
	switch fieldType {
	case FieldText, FieldTextarea, FieldNumber, FieldDate, FieldURL,
		FieldSelect, FieldMultiselect, FieldCheckbox, FieldFile, FieldImage:
		return nil
	default:
		return apperr.Invalid("field_type",
			"must be text, textarea, number, date, url, select, multiselect, checkbox, file, or image")
	}
}

func validateSettings(s Settings) error {
	if s.MaxEntriesPerUser != nil {
		if *s.MaxEntriesPerUser < 1 || *s.MaxEntriesPerUser > MaxEntriesPerUserLimit {
			return apperr.Invalid("max_entries_per_user", "must be between 1 and 1000")
		}
	}
	if s.OpenAt != nil && s.CloseAt != nil && !s.CloseAt.After(*s.OpenAt) {
		return apperr.Invalid("close_at", "must be after open_at")
	}
	return nil
}

func computeWindowStatus(s Settings, now time.Time) string {
	if s.OpenAt != nil && now.Before(*s.OpenAt) {
		return WindowNotOpen
	}
	if s.CloseAt != nil && !now.Before(*s.CloseAt) {
		return WindowClosed
	}
	return WindowOpen
}

func validateActivityTitle(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	switch {
	case trimmed == "":
		return "", apperr.Invalid("title", "is required")
	case !utf8.ValidString(trimmed):
		return "", apperr.Invalid("title", "must be valid UTF-8")
	case strings.ContainsFunc(trimmed, unicode.IsControl):
		return "", apperr.Invalid("title", "must not contain control characters")
	case utf8.RuneCountInString(trimmed) > MaxTitleLen:
		return "", apperr.Invalid("title", "must be at most 200 characters")
	}
	return trimmed, nil
}

func validateFieldInput(in FieldInput) (FieldInput, error) {
	name := strings.TrimSpace(in.Name)
	switch {
	case name == "":
		return FieldInput{}, apperr.Invalid("name", "is required")
	case !utf8.ValidString(name):
		return FieldInput{}, apperr.Invalid("name", "must be valid UTF-8")
	case strings.ContainsFunc(name, unicode.IsControl):
		return FieldInput{}, apperr.Invalid("name", "must not contain control characters")
	case utf8.RuneCountInString(name) > MaxFieldNameLen:
		return FieldInput{}, apperr.Invalid("name", "must be at most 120 characters")
	}
	if err := checkFieldType(in.FieldType); err != nil {
		return FieldInput{}, err
	}
	desc := strings.TrimSpace(in.Description)
	if !utf8.ValidString(desc) {
		return FieldInput{}, apperr.Invalid("description", "must be valid UTF-8")
	}
	if utf8.RuneCountInString(desc) > MaxFieldDescLen {
		return FieldInput{}, apperr.Invalid("description", "must be at most 500 characters")
	}

	var cleanOptions []string
	if in.FieldType == FieldSelect || in.FieldType == FieldMultiselect {
		if len(in.Options) == 0 {
			return FieldInput{}, apperr.Invalid("options", "must include at least one option")
		}
		if len(in.Options) > MaxOptionsPerField {
			return FieldInput{}, apperr.Invalid("options", "must include at most 100 options")
		}
		seen := make(map[string]struct{}, len(in.Options))
		cleanOptions = make([]string, 0, len(in.Options))
		for _, raw := range in.Options {
			opt := strings.TrimSpace(raw)
			if opt == "" {
				return FieldInput{}, apperr.Invalid("options", "options must not be empty")
			}
			if !utf8.ValidString(opt) || strings.ContainsFunc(opt, unicode.IsControl) {
				return FieldInput{}, apperr.Invalid("options", "contains invalid characters")
			}
			if utf8.RuneCountInString(opt) > MaxOptionLen {
				return FieldInput{}, apperr.Invalid("options", "each option must be at most 200 characters")
			}
			lower := strings.ToLower(opt)
			if _, dup := seen[lower]; dup {
				return FieldInput{}, apperr.Invalid("options", "must not repeat an option")
			}
			seen[lower] = struct{}{}
			cleanOptions = append(cleanOptions, opt)
		}
	} else {
		cleanOptions = []string{}
	}

	return FieldInput{
		Name:        name,
		FieldType:   in.FieldType,
		Description: desc,
		Required:    in.Required,
		ShowInList:  in.ShowInList,
		Options:     cleanOptions,
	}, nil
}

func cleanFileName(raw string) (string, error) {
	base := strings.TrimSpace(path.Base(strings.ReplaceAll(raw, "\\", "/")))
	if base == "" || base == "." || base == "/" {
		return "", apperr.Invalid("file", "needs a file name")
	}
	if !utf8.ValidString(base) || strings.ContainsFunc(base, unicode.IsControl) {
		return "", apperr.Invalid("file", "contains invalid characters")
	}
	if utf8.RuneCountInString(base) > MaxFileNameLen {
		runes := []rune(base)
		base = string(runes[:MaxFileNameLen])
	}
	return base, nil
}

func validateHTTPURL(fieldKey, raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if !utf8.ValidString(trimmed) || strings.ContainsFunc(trimmed, unicode.IsControl) {
		return "", apperr.Invalid(fieldKey, "contains invalid characters")
	}
	if utf8.RuneCountInString(trimmed) > MaxURLLen {
		return "", apperr.Invalid(fieldKey, "is too long")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", apperr.Invalid(fieldKey, "must be an http or https URL")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if (scheme != "http" && scheme != "https") || parsed.Host == "" {
		return "", apperr.Invalid(fieldKey, "must be an http or https URL")
	}
	return trimmed, nil
}

type preparedUpload struct {
	FieldID     uuid.UUID
	FileName    string
	ContentType string
	Data        []byte
	Ext         string
}

type validatedValue struct {
	Field        Field
	Empty        bool
	ValueText    *string
	ValueNumber  *float64
	ValueBool    *bool
	ValueDate    *time.Time
	ValueOptions []string
	KeepFile     *FileValue
	Upload       *preparedUpload
	ReplacedKey  string
}

// validateEntryValues validates every submitted field value and uploaded file
// against the active database schema.
func validateEntryValues(
	fields []Field,
	input EntryInput,
	existing map[uuid.UUID]EntryValue,
	maxUploadBytes int64,
	maxImageBytes int64,
) ([]validatedValue, error) {
	fieldByID := make(map[uuid.UUID]Field, len(fields))
	for _, f := range fields {
		fieldByID[f.ID] = f
	}

	inputByField := make(map[uuid.UUID]EntryValueInput, len(input.Values))
	for _, v := range input.Values {
		if _, ok := fieldByID[v.FieldID]; !ok {
			return nil, apperr.Invalid("values", "references an unknown field")
		}
		if _, dup := inputByField[v.FieldID]; dup {
			return nil, apperr.Invalid("values", "contains duplicate field entries")
		}
		inputByField[v.FieldID] = v
	}

	for fid := range input.Files {
		f, ok := fieldByID[fid]
		if !ok {
			return nil, apperr.Invalid("file", "references an unknown field")
		}
		if f.FieldType != FieldFile && f.FieldType != FieldImage {
			return nil, apperr.Invalid("file_"+fid.String(), "does not accept a file upload")
		}
	}

	results := make([]validatedValue, 0, len(fields))
	for _, f := range fields {
		raw := inputByField[f.ID]
		prev, hasPrev := existing[f.ID]
		up, hasUp := input.Files[f.ID]
		val, err := validateSingleValue(f, raw, prev, hasPrev, up, hasUp, maxUploadBytes, maxImageBytes)
		if err != nil {
			return nil, err
		}
		results = append(results, val)
	}
	return results, nil
}

func validateSingleValue(
	f Field,
	raw EntryValueInput,
	prev EntryValue,
	hasPrev bool,
	upload UploadedFile,
	hasUpload bool,
	maxUploadBytes int64,
	maxImageBytes int64,
) (validatedValue, error) {
	key := "field_" + f.ID.String()
	res := validatedValue{Field: f}

	switch f.FieldType {
	case FieldText:
		if raw.ValueText == nil || strings.TrimSpace(*raw.ValueText) == "" {
			if f.Required {
				return res, apperr.Invalid(key, "is required")
			}
			res.Empty = true
			return res, nil
		}
		s := strings.TrimSpace(*raw.ValueText)
		if !utf8.ValidString(s) {
			return res, apperr.Invalid(key, "must be valid UTF-8")
		}
		if utf8.RuneCountInString(s) > MaxTextLen {
			return res, apperr.Invalid(key, "is too long")
		}
		res.ValueText = &s
		return res, nil

	case FieldTextarea:
		if raw.ValueText == nil {
			if f.Required {
				return res, apperr.Invalid(key, "is required")
			}
			res.Empty = true
			return res, nil
		}
		if !utf8.ValidString(*raw.ValueText) {
			return res, apperr.Invalid(key, "must be valid UTF-8")
		}
		if utf8.RuneCountInString(*raw.ValueText) > MaxTextareaLen {
			return res, apperr.Invalid(key, "is too long")
		}
		clean := sanitize.HTML(*raw.ValueText)
		if sanitize.IsBlank(clean) {
			if f.Required {
				return res, apperr.Invalid(key, "is required")
			}
			res.Empty = true
			return res, nil
		}
		res.ValueText = &clean
		return res, nil

	case FieldNumber:
		if raw.ValueNumber == nil {
			if f.Required {
				return res, apperr.Invalid(key, "is required")
			}
			res.Empty = true
			return res, nil
		}
		n := *raw.ValueNumber
		if math.IsNaN(n) || math.IsInf(n, 0) || math.Abs(n) > MaxNumberAbs {
			return res, apperr.Invalid(key, "is out of range")
		}
		rounded := math.Round(n*10000) / 10000
		if rounded == 0 {
			rounded = 0
		}
		res.ValueNumber = &rounded
		return res, nil

	case FieldDate:
		if raw.ValueDate == nil || strings.TrimSpace(*raw.ValueDate) == "" {
			if f.Required {
				return res, apperr.Invalid(key, "is required")
			}
			res.Empty = true
			return res, nil
		}
		trimmed := strings.TrimSpace(*raw.ValueDate)
		parsed, err := time.Parse("2006-01-02", trimmed)
		if err != nil {
			return res, apperr.Invalid(key, "must be a valid YYYY-MM-DD date")
		}
		utc := parsed.UTC()
		res.ValueDate = &utc
		return res, nil

	case FieldURL:
		if raw.ValueText == nil || strings.TrimSpace(*raw.ValueText) == "" {
			if f.Required {
				return res, apperr.Invalid(key, "is required")
			}
			res.Empty = true
			return res, nil
		}
		validated, err := validateHTTPURL(key, *raw.ValueText)
		if err != nil {
			return res, err
		}
		res.ValueText = &validated
		return res, nil

	case FieldSelect:
		if raw.ValueText == nil || strings.TrimSpace(*raw.ValueText) == "" {
			if f.Required {
				return res, apperr.Invalid(key, "is required")
			}
			res.Empty = true
			return res, nil
		}
		chosen := strings.TrimSpace(*raw.ValueText)
		matched, ok := matchAllowedOption(chosen, f.Options)
		if !ok {
			return res, apperr.Invalid(key, "contains an unknown option")
		}
		res.ValueText = &matched
		return res, nil

	case FieldMultiselect:
		if len(raw.ValueOptions) == 0 {
			if f.Required {
				return res, apperr.Invalid(key, "is required")
			}
			res.Empty = true
			return res, nil
		}
		seen := make(map[string]struct{}, len(raw.ValueOptions))
		chosen := make([]string, 0, len(raw.ValueOptions))
		for _, item := range raw.ValueOptions {
			trimmed := strings.TrimSpace(item)
			if trimmed == "" {
				continue
			}
			matched, ok := matchAllowedOption(trimmed, f.Options)
			if !ok {
				return res, apperr.Invalid(key, "contains an unknown option")
			}
			if _, dup := seen[matched]; dup {
				continue
			}
			seen[matched] = struct{}{}
			chosen = append(chosen, matched)
		}
		if len(chosen) == 0 {
			if f.Required {
				return res, apperr.Invalid(key, "is required")
			}
			res.Empty = true
			return res, nil
		}
		res.ValueOptions = chosen
		return res, nil

	case FieldCheckbox:
		checked := raw.ValueBool != nil && *raw.ValueBool
		if f.Required && !checked {
			return res, apperr.Invalid(key, "is required")
		}
		res.ValueBool = &checked
		return res, nil

	case FieldFile:
		return validateFileValue(key, f, raw, prev, hasPrev, upload, hasUpload, maxUploadBytes)

	case FieldImage:
		return validateImageValue(key, f, raw, prev, hasPrev, upload, hasUpload, maxImageBytes)

	default:
		return res, apperr.Invalid(key, "unsupported field type")
	}
}

func validateFileValue(
	key string,
	f Field,
	raw EntryValueInput,
	prev EntryValue,
	hasPrev bool,
	upload UploadedFile,
	hasUpload bool,
	maxUploadBytes int64,
) (validatedValue, error) {
	res := validatedValue{Field: f}
	if hasUpload {
		if len(upload.Data) == 0 {
			return res, apperr.Invalid(key, "is empty")
		}
		if int64(len(upload.Data)) > maxUploadBytes {
			return res, apperr.Invalid(key, "exceeds the course upload limit")
		}
		name, err := cleanFileName(upload.FileName)
		if err != nil {
			return res, apperr.Invalid(key, "needs a file name")
		}
		ct := strings.TrimSpace(upload.ContentType)
		if ct == "" {
			ct = "application/octet-stream"
		}
		res.Upload = &preparedUpload{
			FieldID:     f.ID,
			FileName:    name,
			ContentType: ct,
			Data:        upload.Data,
		}
		if hasPrev && prev.File != nil && prev.File.Key != "" {
			res.ReplacedKey = prev.File.Key
		}
		return res, nil
	}

	if raw.RemoveFile {
		if f.Required {
			return res, apperr.Invalid(key, "is required")
		}
		res.Empty = true
		if hasPrev && prev.File != nil && prev.File.Key != "" {
			res.ReplacedKey = prev.File.Key
		}
		return res, nil
	}

	if hasPrev && prev.File != nil && prev.File.Key != "" {
		copied := *prev.File
		res.KeepFile = &copied
		return res, nil
	}
	if f.Required {
		return res, apperr.Invalid(key, "is required")
	}
	res.Empty = true
	return res, nil
}

func validateImageValue(
	key string,
	f Field,
	raw EntryValueInput,
	prev EntryValue,
	hasPrev bool,
	upload UploadedFile,
	hasUpload bool,
	maxImageBytes int64,
) (validatedValue, error) {
	res := validatedValue{Field: f}
	if hasUpload {
		img, err := imagecheck.Validate(upload.Data, imagecheck.Limits{
			MaxBytes:     int(maxImageBytes),
			MaxDimension: MaxImageDimension,
		})
		if err != nil {
			// Re-key imagecheck's "file" field error to this field's key while preserving message.
			return res, rekeyValidationError(err, key)
		}
		name, err := cleanFileName(upload.FileName)
		if err != nil {
			name = "image." + img.Ext
		}
		res.Upload = &preparedUpload{
			FieldID:     f.ID,
			FileName:    name,
			ContentType: img.ContentType,
			Data:        img.Data,
			Ext:         "." + img.Ext,
		}
		if hasPrev && prev.File != nil && prev.File.Key != "" {
			res.ReplacedKey = prev.File.Key
		}
		return res, nil
	}

	if raw.RemoveFile {
		if f.Required {
			return res, apperr.Invalid(key, "is required")
		}
		res.Empty = true
		if hasPrev && prev.File != nil && prev.File.Key != "" {
			res.ReplacedKey = prev.File.Key
		}
		return res, nil
	}

	if hasPrev && prev.File != nil && prev.File.Key != "" {
		copied := *prev.File
		res.KeepFile = &copied
		return res, nil
	}
	if f.Required {
		return res, apperr.Invalid(key, "is required")
	}
	res.Empty = true
	return res, nil
}

func rekeyValidationError(err error, key string) error {
	var vErr *apperr.ValidationError
	if errors.As(err, &vErr) && vErr != nil {
		for _, msg := range vErr.Fields {
			return apperr.Invalid(key, msg)
		}
	}
	return apperr.Invalid(key, err.Error())
}

func matchAllowedOption(value string, allowed []string) (string, bool) {
	for _, opt := range allowed {
		if opt == value {
			return opt, true
		}
	}
	return "", false
}

// resolveListFilter normalizes search, status, field filter, sort, and pagination.
func resolveListFilter(
	activityID uuid.UUID,
	viewerID uuid.UUID,
	canManage bool,
	fields []Field,
	q ListQuery,
) (ListFilter, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = DefaultPageLimit
	}
	if limit > MaxPageLimit {
		limit = MaxPageLimit
	}
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}

	var statusFilter string
	switch q.Status {
	case "", StatusFilterAll:
		statusFilter = ""
	case StatusFilterApproved:
		statusFilter = StatusApproved
	case StatusFilterPending:
		statusFilter = StatusPending
	default:
		return ListFilter{}, apperr.Invalid("status", "must be all, approved, or pending")
	}

	fieldByID := make(map[uuid.UUID]Field, len(fields))
	for _, f := range fields {
		fieldByID[f.ID] = f
	}

	filterFieldID := uuid.Nil
	filterValue := strings.TrimSpace(q.FilterValue)
	if q.FilterFieldID != nil && *q.FilterFieldID != uuid.Nil && filterValue != "" {
		f, ok := fieldByID[*q.FilterFieldID]
		if !ok {
			return ListFilter{}, apperr.Invalid("filter_field_id", "unknown field")
		}
		if f.FieldType != FieldSelect && f.FieldType != FieldMultiselect && f.FieldType != FieldCheckbox {
			return ListFilter{}, apperr.Invalid("filter_field_id", "filtering is supported on select, multiselect, or checkbox fields")
		}
		if f.FieldType == FieldCheckbox {
			lower := strings.ToLower(filterValue)
			if lower != "true" && lower != "false" {
				return ListFilter{}, apperr.Invalid("filter_value", "must be true or false for checkbox fields")
			}
			filterValue = lower
		}
		filterFieldID = f.ID
	}

	sortFieldID := uuid.Nil
	var sortMode string
	switch q.Sort {
	case "", SortNewest:
		sortMode = SortNewest
	case SortOldest:
		sortMode = SortOldest
	case SortField:
		if q.SortFieldID == nil || *q.SortFieldID == uuid.Nil {
			return ListFilter{}, apperr.Invalid("sort_field_id", "is required when sort is field")
		}
		f, ok := fieldByID[*q.SortFieldID]
		if !ok {
			return ListFilter{}, apperr.Invalid("sort_field_id", "unknown field")
		}
		var dir string
		switch q.SortDir {
		case "", SortDirAsc:
			dir = SortDirAsc
		case SortDirDesc:
			dir = SortDirDesc
		default:
			return ListFilter{}, apperr.Invalid("sort_dir", "must be asc or desc")
		}
		switch f.FieldType {
		case FieldText, FieldURL, FieldSelect:
			sortMode = "field_text_" + dir
		case FieldNumber:
			sortMode = "field_number_" + dir
		case FieldDate:
			sortMode = "field_date_" + dir
		default:
			return ListFilter{}, apperr.Invalid("sort_field_id", "sorting is supported on text, url, select, number, or date fields")
		}
		sortFieldID = f.ID
	default:
		return ListFilter{}, apperr.Invalid("sort", "must be newest, oldest, or field")
	}

	searchPattern := ""
	if trimmed := strings.TrimSpace(q.Q); trimmed != "" {
		searchPattern = "%" + escapeLike(trimmed) + "%"
	}

	return ListFilter{
		ActivityID:        activityID,
		IncludeAllPending: canManage,
		ViewerID:          viewerID,
		StatusFilter:      statusFilter,
		SearchPattern:     searchPattern,
		FilterFieldID:     filterFieldID,
		FilterValue:       filterValue,
		SortFieldID:       sortFieldID,
		SortMode:          sortMode,
		Limit:             int32(limit),  // #nosec G115 -- clamped to MaxPageLimit (100)
		Offset:            int32(offset), // #nosec G115 -- validated non-negative page offset
	}, nil
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func clampUploadLimit(courseLimit int64) int64 {
	if courseLimit <= 0 || courseLimit > MaxFileSize {
		return MaxFileSize
	}
	return courseLimit
}

func clampImageLimit(courseLimit int64) int64 {
	uploadLimit := clampUploadLimit(courseLimit)
	if uploadLimit < MaxImageSize {
		return uploadLimit
	}
	return MaxImageSize
}

func checkReorderFieldIDs(existing []Field, requested []uuid.UUID) error {
	if len(requested) != len(existing) {
		return apperr.Invalid("field_ids", "must list every field of this database exactly once")
	}
	valid := make(map[uuid.UUID]struct{}, len(existing))
	for _, f := range existing {
		valid[f.ID] = struct{}{}
	}
	seen := make(map[uuid.UUID]struct{}, len(requested))
	for _, id := range requested {
		if _, ok := valid[id]; !ok {
			return apperr.Invalid("field_ids", fmt.Sprintf("unknown field %s", id))
		}
		if _, dup := seen[id]; dup {
			return apperr.Invalid("field_ids", "must not repeat a field")
		}
		seen[id] = struct{}{}
	}
	return nil
}
