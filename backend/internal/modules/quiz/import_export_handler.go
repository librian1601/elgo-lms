package quiz

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz/qformat"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

const (
	maxFormFieldBytes = 1024
)

// PreviewQuestionImport implements generated.StrictServerInterface.
func (h *Handler) PreviewQuestionImport(ctx context.Context, request generated.PreviewQuestionImportRequestObject) (generated.PreviewQuestionImportResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	// Check quiz:manage before reading the multipart upload body.
	if err = h.service.AuthorizeQuestionBank(ctx, actorID, request.CourseId); err != nil {
		return nil, err
	}
	input, err := readQuestionImportMultipart(request.Body)
	if err != nil {
		return nil, err
	}
	report, err := h.service.PreviewQuestionImport(ctx, actorID, request.CourseId, input)
	if err != nil {
		return nil, err
	}

	items := make([]generated.QuestionImportPreviewItem, len(report.Items))
	for i, item := range report.Items {
		mediaCount := item.MediaCount
		var optPreviews *[]string
		if len(item.OptionsPreview) > 0 {
			cp := item.OptionsPreview
			optPreviews = &cp
		}
		items[i] = generated.QuestionImportPreviewItem{
			ItemNumber:         item.ItemNumber,
			Kind:               item.Kind,
			PromptPreview:      item.PromptPreview,
			TargetCategory:     item.TargetCategory,
			Status:             generated.QuestionImportPreviewStatus(item.Status),
			ErrorCode:          optionalString(item.ErrorCode),
			Messages:           item.Messages,
			MediaCount:         &mediaCount,
			OptionsPreview:     optPreviews,
			OptionWeights:      listOf(item.OptionWeights),
			DefaultPoints:      item.DefaultPoints,
			ExplanationPreview: optionalString(item.ExplanationPreview),
		}
	}
	bundledMediaCount := report.BundledMediaCount
	return generated.PreviewQuestionImport200JSONResponse{
		Format:             generated.QuestionImportFormat(report.Format),
		TotalItems:         report.TotalItems,
		ValidItems:         report.ValidItems,
		WarningItems:       report.WarningItems,
		ErrorItems:         report.ErrorItems,
		BundledMediaCount:  &bundledMediaCount,
		CategoriesToCreate: report.CategoriesToCreate,
		Items:              items,
	}, nil
}

// ImportQuestions implements generated.StrictServerInterface.
func (h *Handler) ImportQuestions(ctx context.Context, request generated.ImportQuestionsRequestObject) (generated.ImportQuestionsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.AuthorizeQuestionBank(ctx, actorID, request.CourseId); err != nil {
		return nil, err
	}
	input, err := readQuestionImportMultipart(request.Body)
	if err != nil {
		return nil, err
	}
	report, err := h.service.ImportQuestions(ctx, actorID, request.CourseId, input)
	if err != nil {
		return nil, err
	}

	items := make([]generated.QuestionImportExecuteItem, len(report.Items))
	for i, item := range report.Items {
		mediaCount := item.MediaCount
		var optPreviews *[]string
		if len(item.OptionsPreview) > 0 {
			cp := item.OptionsPreview
			optPreviews = &cp
		}
		items[i] = generated.QuestionImportExecuteItem{
			ItemNumber:         item.ItemNumber,
			Kind:               item.Kind,
			PromptPreview:      item.PromptPreview,
			TargetCategory:     item.TargetCategory,
			Status:             generated.QuestionImportExecuteStatus(item.Status),
			QuestionId:         item.QuestionID,
			ErrorCode:          optionalString(item.ErrorCode),
			Messages:           item.Messages,
			MediaCount:         &mediaCount,
			OptionsPreview:     optPreviews,
			OptionWeights:      listOf(item.OptionWeights),
			DefaultPoints:      item.DefaultPoints,
			ExplanationPreview: optionalString(item.ExplanationPreview),
		}
	}
	cats := make([]generated.QuestionCategory, len(report.CreatedCategories))
	for i, cat := range report.CreatedCategories {
		cats[i] = questionCategoryResponse(cat)
	}
	importedMediaCount := report.ImportedMediaCount
	return generated.ImportQuestions200JSONResponse{
		Format:             generated.QuestionImportFormat(report.Format),
		TotalItems:         report.TotalItems,
		CreatedCount:       report.CreatedCount,
		SkippedCount:       report.SkippedCount,
		FailedCount:        report.FailedCount,
		ImportedMediaCount: &importedMediaCount,
		CreatedCategories:  cats,
		Items:              items,
	}, nil
}

// ExportQuestions implements generated.StrictServerInterface.
func (h *Handler) ExportQuestions(ctx context.Context, request generated.ExportQuestionsRequestObject) (generated.ExportQuestionsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	params := request.Params
	format := ""
	if params.Format != nil {
		format = string(*params.Format)
	}
	exported, err := h.service.ExportQuestions(ctx, actorID, request.CourseId, ExportQuestionsInput{
		Format:               format,
		CategoryID:           params.CategoryId,
		IncludeSubcategories: valueOr(params.IncludeSubcategories, false),
		IncludeAnswers:       valueOr(params.IncludeAnswers, false),
	})
	if err != nil {
		return nil, err
	}

	disposition := storage.ContentDisposition(exported.Filename)
	nosniff := "nosniff"
	cache := "private, no-store"
	exportedCount := strconv.Itoa(exported.ExportedCount)
	skippedCount := strconv.Itoa(exported.SkippedCount)

	headers := generated.ExportQuestions200ResponseHeaders{
		ContentDisposition:   &disposition,
		XContentTypeOptions:  &nosniff,
		CacheControl:         &cache,
		XExportExportedCount: &exportedCount,
		XExportSkippedCount:  &skippedCount,
	}

	switch exported.ContentType {
	case "application/xml; charset=utf-8":
		return generated.ExportQuestions200ApplicationxmlCharsetUtf8Response{
			Body:          bytes.NewReader(exported.Content),
			ContentLength: int64(len(exported.Content)),
			Headers:       headers,
		}, nil
	case "application/xhtml+xml; charset=utf-8":
		return generated.ExportQuestions200ApplicationxhtmlXmlCharsetUtf8Response{
			Body:          bytes.NewReader(exported.Content),
			ContentLength: int64(len(exported.Content)),
			Headers:       headers,
		}, nil
	default:
		return generated.ExportQuestions200TextplainCharsetUtf8Response{
			Body:          bytes.NewReader(exported.Content),
			ContentLength: int64(len(exported.Content)),
			Headers:       headers,
		}, nil
	}
}

func readQuestionImportMultipart(body *multipart.Reader) (ImportQuestionsInput, error) {
	if body == nil {
		return ImportQuestionsInput{}, apperr.InvalidCode(qformat.ErrCodeFileMissing,
			"a question file is required", map[string]string{"file": "is required"})
	}

	var (
		input   ImportQuestionsInput
		hasFile bool
	)
	for {
		part, err := body.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return ImportQuestionsInput{}, questionUploadError(err)
		}
		switch part.FormName() {
		case "file":
			raw, readErr := io.ReadAll(io.LimitReader(part, MaxImportSize+1))
			if readErr != nil {
				return ImportQuestionsInput{}, questionUploadError(readErr)
			}
			input.Raw = raw
			hasFile = true
		case "format":
			val, readErr := readFormValue(part)
			if readErr != nil {
				return ImportQuestionsInput{}, questionUploadError(readErr)
			}
			input.Format = strings.ToLower(strings.TrimSpace(val))
		case "category_id":
			val, readErr := readFormValue(part)
			if readErr != nil {
				return ImportQuestionsInput{}, questionUploadError(readErr)
			}
			trimmed := strings.TrimSpace(val)
			if trimmed != "" {
				parsedID, parseErr := uuid.Parse(trimmed)
				if parseErr != nil {
					return ImportQuestionsInput{}, apperr.Invalid("category_id", "must be a valid UUID")
				}
				input.CategoryID = &parsedID
			}
		case "use_file_categories":
			val, readErr := readFormValue(part)
			if readErr != nil {
				return ImportQuestionsInput{}, questionUploadError(readErr)
			}
			lower := strings.ToLower(strings.TrimSpace(val))
			input.UseFileCategories = lower == "true" || lower == "1" || lower == "yes"
		case "mcq_mapping":
			val, readErr := readFormValue(part)
			if readErr != nil {
				return ImportQuestionsInput{}, questionUploadError(readErr)
			}
			input.MCQMapping = strings.ToLower(strings.TrimSpace(val))
			if !qformat.ValidMCQMapping(input.MCQMapping) {
				return ImportQuestionsInput{}, apperr.Invalid("mcq_mapping", "must be standard, weighted_desc or weighted_asc")
			}
		}
	}

	if !hasFile {
		return ImportQuestionsInput{}, apperr.InvalidCode(qformat.ErrCodeFileMissing,
			"a question file is required", map[string]string{"file": "is required"})
	}
	if len(input.Raw) > MaxImportSize {
		return ImportQuestionsInput{}, apperr.InvalidCode(qformat.ErrCodeFileTooLarge,
			fmt.Sprintf("uploaded file must not exceed %d bytes (5 MiB)", MaxImportSize),
			map[string]string{"file": "must not be larger than 5 MiB"})
	}
	if input.Format == "" {
		return ImportQuestionsInput{}, apperr.InvalidCode(qformat.ErrCodeInvalidFormat,
			"import format is required", map[string]string{"format": "is required"})
	}
	return input, nil
}

func readFormValue(part *multipart.Part) (string, error) {
	b, err := io.ReadAll(io.LimitReader(part, maxFormFieldBytes))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func questionUploadError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return apperr.InvalidCode(qformat.ErrCodeFileTooLarge,
			fmt.Sprintf("uploaded file must not exceed %d bytes (5 MiB)", MaxImportSize),
			map[string]string{"file": "must not be larger than 5 MiB"})
	}
	return fmt.Errorf("quiz: read question import upload: %w: %w",
		apperr.InvalidCode(qformat.ErrCodeParseFailed, "failed to read multipart upload",
			map[string]string{"file": "invalid multipart upload"}), err)
}

func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
