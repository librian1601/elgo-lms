package iam

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

const userImportTemplateFilename = "user-import-template.csv"

// PreviewUserImport implements generated.StrictServerInterface.
func (h *Handler) PreviewUserImport(ctx context.Context, request generated.PreviewUserImportRequestObject) (generated.PreviewUserImportResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	// Check permission before reading the upload body.
	if err = h.service.AuthorizeUserImport(ctx, actorID); err != nil {
		return nil, err
	}
	raw, err := readCSVFilePart(request.Body)
	if err != nil {
		return nil, err
	}
	preview, err := h.service.PreviewUserImport(ctx, actorID, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	rows := make([]generated.UserImportPreviewRow, len(preview.Rows))
	for i, row := range preview.Rows {
		rows[i] = generated.UserImportPreviewRow{
			RowNumber:            row.RowNumber,
			Username:             row.Username,
			FirstName:            row.FirstName,
			LastName:             row.LastName,
			Email:                row.Email,
			Role:                 row.Role,
			Cohort:               optional(row.Cohort),
			WillGeneratePassword: row.WillGeneratePassword,
			Status:               generated.UserImportPreviewStatus(row.Status),
			ErrorCode:            optional(row.ErrorCode),
			Message:              optional(row.Message),
		}
	}
	return generated.PreviewUserImport200JSONResponse{
		TotalRows: preview.TotalRows,
		ValidRows: preview.ValidRows,
		ErrorRows: preview.ErrorRows,
		Rows:      rows,
	}, nil
}

// ImportUsers implements generated.StrictServerInterface.
func (h *Handler) ImportUsers(ctx context.Context, request generated.ImportUsersRequestObject) (generated.ImportUsersResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	// Check permission before reading the upload body.
	if err = h.service.AuthorizeUserImport(ctx, actorID); err != nil {
		return nil, err
	}
	raw, err := readCSVFilePart(request.Body)
	if err != nil {
		return nil, err
	}
	result, err := h.service.ExecuteUserImport(ctx, actorID, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	rows := make([]generated.UserImportResultRow, len(result.Rows))
	for i, row := range result.Rows {
		rows[i] = generated.UserImportResultRow{
			RowNumber:         row.RowNumber,
			Username:          row.Username,
			FirstName:         row.FirstName,
			LastName:          row.LastName,
			Email:             row.Email,
			Role:              row.Role,
			Cohort:            optional(row.Cohort),
			Status:            generated.UserImportRowStatus(row.Status),
			UserId:            row.UserID,
			PasswordGenerated: row.PasswordGenerated,
			GeneratedPassword: optional(row.GeneratedPassword),
			ErrorCode:         optional(row.ErrorCode),
			Message:           optional(row.Message),
		}
	}
	return generated.ImportUsers200JSONResponse{
		TotalRows:   result.TotalRows,
		CreatedRows: result.CreatedRows,
		SkippedRows: result.SkippedRows,
		FailedRows:  result.FailedRows,
		Rows:        rows,
		ReportCsv:   result.ReportCSV,
	}, nil
}

// ImportUsersAsync implements generated.StrictServerInterface.
func (h *Handler) ImportUsersAsync(ctx context.Context, request generated.ImportUsersAsyncRequestObject) (generated.ImportUsersAsyncResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.AuthorizeUserImport(ctx, actorID); err != nil {
		return nil, err
	}
	raw, err := readCSVFilePart(request.Body)
	if err != nil {
		return nil, err
	}
	job, err := h.service.EnqueueUserImport(ctx, actorID, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	return generated.ImportUsersAsync202JSONResponse{
		JobId:   job.ID,
		JobType: job.JobType,
		Status:  generated.BackgroundJobStatus(job.Status),
	}, nil
}

// GetUserImportTemplate implements generated.StrictServerInterface.
func (h *Handler) GetUserImportTemplate(ctx context.Context, _ generated.GetUserImportTemplateRequestObject) (generated.GetUserImportTemplateResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	content, err := h.service.UserImportTemplate(ctx, actorID)
	if err != nil {
		return nil, err
	}
	disposition := storage.ContentDisposition(userImportTemplateFilename)
	cache := "private, no-store"
	return generated.GetUserImportTemplate200TextcsvCharsetUtf8Response{
		Body:          bytes.NewReader(content),
		ContentLength: int64(len(content)),
		Headers: generated.GetUserImportTemplate200ResponseHeaders{
			ContentDisposition: &disposition,
			CacheControl:       &cache,
		},
	}, nil
}

// readCSVFilePart reads the "file" part of a multipart CSV upload up to one
// byte past MaxImportSize so the service can report file_too_large cleanly.
func readCSVFilePart(body *multipart.Reader) ([]byte, error) {
	if body == nil {
		return nil, apperr.InvalidCode(ErrCodeImportFileMissing, "a CSV file is required",
			map[string]string{importFileField: "is required"})
	}
	for {
		part, err := body.NextPart()
		if errors.Is(err, io.EOF) {
			return nil, apperr.InvalidCode(ErrCodeImportFileMissing, "a CSV file is required",
				map[string]string{importFileField: "is required"})
		}
		if err != nil {
			return nil, csvUploadError(err)
		}
		if part.FormName() != importFileField {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(part, MaxImportSize+1))
		if err != nil {
			return nil, csvUploadError(err)
		}
		return raw, nil
	}
}

func csvUploadError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return apperr.InvalidCode(ErrCodeImportFileTooLarge,
			fmt.Sprintf("CSV file must not exceed %d bytes (2 MiB)", MaxImportSize),
			map[string]string{importFileField: "must not be larger than 2 MiB"})
	}
	return fmt.Errorf("iam: read csv upload: %w: %w",
		apperr.InvalidCode(ErrCodeImportInvalidCSV, "failed to read CSV upload",
			map[string]string{importFileField: "invalid multipart upload"}), err)
}
