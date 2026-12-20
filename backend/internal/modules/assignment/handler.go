package assignment

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"mime/multipart"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

const (
	// formMemory is how much of an upload is held in memory before it is spooled
	// to a temporary file.
	formMemory = 1 << 20

	defaultPageSize = 20
	maxPageSize     = 100
)

// Handler implements the assignment operations of the strict server interface.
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

// CreateAssignment implements generated.StrictServerInterface.
func (h *Handler) CreateAssignment(ctx context.Context, request generated.CreateAssignmentRequestObject) (generated.CreateAssignmentResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	detail, err := h.service.Create(ctx, actorID, request.CourseId, request.SectionId, NewAssignment{
		Title: body.Title, Summary: valueOr(body.Summary, ""), IsVisible: valueOr(body.IsVisible, true),
		Instructions: valueOr(body.Instructions, ""), SubmissionType: (*string)(body.SubmissionType),
		MaxScore: body.MaxScore, DueAt: body.DueAt, AllowLate: body.AllowLate,
		LateCutoffAt: body.LateCutoffAt, MaxFileSizeBytes: body.MaxFileSizeBytes,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateAssignment201JSONResponse(detailResponse(detail)), nil
}

// GetAssignment implements generated.StrictServerInterface.
func (h *Handler) GetAssignment(ctx context.Context, request generated.GetAssignmentRequestObject) (generated.GetAssignmentResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	detail, err := h.service.Get(ctx, userID, request.Id)
	if err != nil {
		return nil, err
	}
	return generated.GetAssignment200JSONResponse(detailResponse(detail)), nil
}

// optionalTime reads a field that can be omitted, null or a time.
func optionalTime(field nullable.Nullable[time.Time]) (OptionalTime, error) {
	if !field.IsSpecified() {
		return OptionalTime{}, nil
	}
	if field.IsNull() {
		return OptionalTime{Set: true}, nil
	}
	value, err := field.Get()
	if err != nil {
		return OptionalTime{}, fmt.Errorf("assignment: %w: %w", apperr.ErrValidation, err)
	}
	return OptionalTime{Set: true, Value: &value}, nil
}

// UpdateAssignment implements generated.StrictServerInterface.
func (h *Handler) UpdateAssignment(ctx context.Context, request generated.UpdateAssignmentRequestObject) (generated.UpdateAssignmentResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	dueAt, err := optionalTime(body.DueAt)
	if err != nil {
		return nil, err
	}
	cutoffAt, err := optionalTime(body.LateCutoffAt)
	if err != nil {
		return nil, err
	}
	detail, err := h.service.Update(ctx, actorID, request.Id, Changes{
		Activity:     ActivityChanges{Title: body.Title, Summary: body.Summary, IsVisible: body.IsVisible},
		Instructions: body.Instructions, SubmissionType: (*string)(body.SubmissionType),
		MaxScore: body.MaxScore, DueAt: dueAt, AllowLate: body.AllowLate, LateCutoffAt: cutoffAt,
		MaxFileSizeBytes: body.MaxFileSizeBytes,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateAssignment200JSONResponse(detailResponse(detail)), nil
}

// GetMySubmission implements generated.StrictServerInterface.
func (h *Handler) GetMySubmission(ctx context.Context, request generated.GetMySubmissionRequestObject) (generated.GetMySubmissionResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	detail, err := h.service.MySubmission(ctx, userID, request.Id)
	if err != nil {
		return nil, err
	}
	return generated.GetMySubmission200JSONResponse(submissionResponse(detail)), nil
}

// SubmitAssignment implements generated.StrictServerInterface.
func (h *Handler) SubmitAssignment(ctx context.Context, request generated.SubmitAssignmentRequestObject) (generated.SubmitAssignmentResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	// Before reading the body, so that strangers cannot fill the temporary disk.
	if err = h.service.CheckSubmission(ctx, userID, request.Id); err != nil {
		return nil, err
	}

	form, err := request.Body.ReadForm(formMemory)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return nil, apperr.Invalid("file", "must not be larger than 25 MiB")
		}
		return nil, fmt.Errorf("assignment: read form: %w: %w", apperr.ErrValidation, err)
	}
	defer func() {
		if removeErr := form.RemoveAll(); removeErr != nil {
			h.logger.WarnContext(ctx, "remove upload spool", slog.Any("error", removeErr))
		}
	}()

	work, closeFile, err := workFrom(form)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := closeFile(); closeErr != nil {
			h.logger.WarnContext(ctx, "close upload", slog.Any("error", closeErr))
		}
	}()

	detail, err := h.service.Submit(ctx, userID, request.Id, work)
	if err != nil {
		return nil, err
	}
	return generated.SubmitAssignment200JSONResponse(submissionResponse(detail)), nil
}

// workFrom reads the fields of SubmitAssignmentRequest. The returned function
// closes the file.
func workFrom(form *multipart.Form) (Work, func() error, error) {
	var work Work
	noFile := func() error { return nil }
	if values := form.Value["text_content"]; len(values) > 0 {
		work.Text = values[0]
	}
	files := form.File["file"]
	if len(files) == 0 {
		return work, noFile, nil
	}
	if len(files) > 1 {
		return Work{}, nil, apperr.Invalid("file", "only one file can be submitted")
	}
	content, err := files[0].Open()
	if err != nil {
		return Work{}, nil, fmt.Errorf("assignment: open upload: %w", err)
	}
	work.File = &Upload{
		FileName: files[0].Filename, ContentType: files[0].Header.Get("Content-Type"),
		Size: files[0].Size, Content: content,
	}
	return work, content.Close, nil
}

// pageFrom applies the defaults and limits of the paging parameters.
func pageFrom(limit, offset *int) (Page, error) {
	size, skip := valueOr(limit, defaultPageSize), valueOr(offset, 0)
	if size < 1 || size > maxPageSize {
		return Page{}, apperr.Invalid("limit", "must be between 1 and 100")
	}
	if skip < 0 || skip > math.MaxInt32 {
		return Page{}, apperr.Invalid("offset", "is out of range")
	}
	return Page{Limit: int32(size), Offset: int32(skip)}, nil // #nosec G115 -- range checked above
}

// ListSubmissions implements generated.StrictServerInterface.
func (h *Handler) ListSubmissions(ctx context.Context, request generated.ListSubmissionsRequestObject) (generated.ListSubmissionsResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	page, err := pageFrom(request.Params.Limit, request.Params.Offset)
	if err != nil {
		return nil, err
	}
	status := ""
	if request.Params.Status != nil {
		status = string(*request.Params.Status)
	}
	found, err := h.service.ListSubmissions(ctx, userID, request.Id, status, request.Params.GroupId, page)
	if err != nil {
		return nil, err
	}
	items := make([]generated.Submission, len(found.Items))
	for i, item := range found.Items {
		items[i] = submissionResponse(item)
	}
	return generated.ListSubmissions200JSONResponse{
		Items: items, Total: found.Total, Limit: int(found.Page.Limit), Offset: int(found.Page.Offset),
	}, nil
}

// GradeSubmission implements generated.StrictServerInterface.
func (h *Handler) GradeSubmission(ctx context.Context, request generated.GradeSubmissionRequestObject) (generated.GradeSubmissionResponseObject, error) {
	graderID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	if body.Score == nil {
		return nil, apperr.Invalid("score", "is required")
	}
	detail, err := h.service.GradeSubmission(ctx, graderID, request.Id, request.SubmissionId, Grade{
		Score: *body.Score, Feedback: valueOr(body.Feedback, ""), SubmittedAt: body.SubmittedAt,
	})
	if err != nil {
		return nil, err
	}
	return generated.GradeSubmission200JSONResponse(submissionResponse(detail)), nil
}

// ---- responses ----

func detailResponse(detail Detail) generated.AssignmentDetail {
	activity, settings := detail.Activity, detail.Settings
	response := generated.AssignmentDetail{
		Id: activity.ID, CourseId: activity.CourseID, SectionId: activity.SectionID,
		Title: activity.Title, Summary: activity.Summary, Position: int(activity.Position),
		IsVisible: activity.IsVisible, Instructions: settings.Instructions,
		SubmissionType: generated.SubmissionType(settings.SubmissionType), MaxScore: settings.MaxScore,
		DueAt: settings.DueAt, AllowLate: settings.AllowLate, LateCutoffAt: settings.LateCutoffAt,
		MaxFileSizeBytes: settings.MaxFileSizeBytes, CreatedAt: activity.CreatedAt,
		UpdatedAt: latest(activity.UpdatedAt, settings.UpdatedAt),
	}
	if mine := detail.MySubmission; mine != nil {
		response.MySubmission = &generated.SubmissionSummary{
			Id: mine.ID, Status: generated.SubmissionStatus(mine.Status),
			SubmittedAt: mine.SubmittedAt, IsLate: mine.IsLate, Score: mine.Score,
		}
	}
	return response
}

func latest(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func submissionResponse(detail SubmissionDetail) generated.Submission {
	response := generated.Submission{
		Id: detail.ID, AssignmentId: detail.AssignmentID, UserId: detail.UserID,
		Status: generated.SubmissionStatus(detail.Status), TextContent: detail.TextContent,
		FileName: detail.FileName, MimeType: detail.MimeType, FileSize: detail.FileSize,
		SubmittedAt: detail.SubmittedAt, IsLate: detail.IsLate, Score: detail.Score,
		Feedback: detail.Feedback, GradedBy: detail.GradedBy, GradedAt: detail.GradedAt,
	}
	if detail.DownloadURL != "" {
		response.DownloadUrl = &detail.DownloadURL
		response.DownloadExpiresAt = &detail.DownloadExpiresAt
	}
	if user := detail.User; user != nil {
		response.User = &generated.Participant{
			Id: user.ID, Username: user.Username, FullName: user.FullName, Email: participantEmail(user.Email),
		}
	}
	return response
}

// participantEmail is the email of a participant, left out when its user
// hides it from the caller (iam gives it empty then).
func participantEmail(email string) *string {
	if email == "" {
		return nil
	}
	return &email
}
