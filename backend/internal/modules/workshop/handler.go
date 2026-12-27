package workshop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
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

// Handler implements the Workshop operations of generated.StrictServerInterface.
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
		return OptionalTime{}, fmt.Errorf("workshop: %w: %w", apperr.ErrValidation, err)
	}
	return OptionalTime{Set: true, Value: &v}, nil
}

func optionalFloat(field nullable.Nullable[float64]) (OptionalFloat, error) {
	if !field.IsSpecified() {
		return OptionalFloat{}, nil
	}
	if field.IsNull() {
		return OptionalFloat{Set: true}, nil
	}
	v, err := field.Get()
	if err != nil {
		return OptionalFloat{}, fmt.Errorf("workshop: %w: %w", apperr.ErrValidation, err)
	}
	return OptionalFloat{Set: true, Value: &v}, nil
}

func optionalString(field nullable.Nullable[string]) (OptionalString, error) {
	if !field.IsSpecified() {
		return OptionalString{}, nil
	}
	if field.IsNull() {
		return OptionalString{Set: true}, nil
	}
	v, err := field.Get()
	if err != nil {
		return OptionalString{}, fmt.Errorf("workshop: %w: %w", apperr.ErrValidation, err)
	}
	return OptionalString{Set: true, Value: &v}, nil
}

func int32Ptr(v *int) *int32 {
	if v == nil {
		return nil
	}
	if *v < -2147483648 || *v > 2147483647 {
		// Let validation reject out-of-range values safely.
		clamped := int32(-1)
		if *v > 0 {
			clamped = int32(MaxPeersPerSubmission + 1)
		}
		return &clamped
	}
	val := int32(*v) // #nosec G115 -- bounds checked above
	return &val
}

// CreateWorkshop implements generated.StrictServerInterface.
func (h *Handler) CreateWorkshop(ctx context.Context, req generated.CreateWorkshopRequestObject) (generated.CreateWorkshopResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, apperr.ErrValidation
	}
	body := req.Body
	detail, err := h.service.CreateWorkshop(ctx, actorID, req.CourseId, req.SectionId, NewWorkshop{
		Title:                      body.Title,
		Summary:                    valueOr(body.Summary, ""),
		IsVisible:                  valueOr(body.IsVisible, true),
		SubmissionMaxScore:         body.SubmissionMaxScore,
		AssessmentMaxScore:         body.AssessmentMaxScore,
		PeersPerSubmission:         int32Ptr(body.PeersPerSubmission),
		AllowLateSubmissions:       body.AllowLateSubmissions,
		AnonymousPeerReview:        body.AnonymousPeerReview,
		SubmissionStartAt:          body.SubmissionStartAt,
		SubmissionEndAt:            body.SubmissionEndAt,
		AssessmentStartAt:          body.AssessmentStartAt,
		AssessmentEndAt:            body.AssessmentEndAt,
		InstructionsHTML:           valueOr(body.InstructionsHtml, ""),
		AssessmentInstructionsHTML: valueOr(body.AssessmentInstructionsHtml, ""),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateWorkshop201JSONResponse(detailResponse(detail)), nil
}

// GetWorkshop implements generated.StrictServerInterface.
func (h *Handler) GetWorkshop(ctx context.Context, req generated.GetWorkshopRequestObject) (generated.GetWorkshopResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	detail, err := h.service.GetWorkshop(ctx, userID, req.ActivityId)
	if err != nil {
		return nil, err
	}
	return generated.GetWorkshop200JSONResponse(detailResponse(detail)), nil
}

// UpdateWorkshop implements generated.StrictServerInterface.
func (h *Handler) UpdateWorkshop(ctx context.Context, req generated.UpdateWorkshopRequestObject) (generated.UpdateWorkshopResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, apperr.ErrValidation
	}
	body := req.Body
	subStart, err := optionalTime(body.SubmissionStartAt)
	if err != nil {
		return nil, err
	}
	subEnd, err := optionalTime(body.SubmissionEndAt)
	if err != nil {
		return nil, err
	}
	assStart, err := optionalTime(body.AssessmentStartAt)
	if err != nil {
		return nil, err
	}
	assEnd, err := optionalTime(body.AssessmentEndAt)
	if err != nil {
		return nil, err
	}

	detail, err := h.service.UpdateWorkshop(ctx, actorID, req.ActivityId, WorkshopChanges{
		Activity: ActivityChanges{
			Title:     body.Title,
			Summary:   body.Summary,
			IsVisible: body.IsVisible,
		},
		SubmissionMaxScore:         body.SubmissionMaxScore,
		AssessmentMaxScore:         body.AssessmentMaxScore,
		PeersPerSubmission:         int32Ptr(body.PeersPerSubmission),
		AllowLateSubmissions:       body.AllowLateSubmissions,
		AnonymousPeerReview:        body.AnonymousPeerReview,
		SubmissionStartAt:          subStart,
		SubmissionEndAt:            subEnd,
		AssessmentStartAt:          assStart,
		AssessmentEndAt:            assEnd,
		InstructionsHTML:           body.InstructionsHtml,
		AssessmentInstructionsHTML: body.AssessmentInstructionsHtml,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateWorkshop200JSONResponse(detailResponse(detail)), nil
}

// SetWorkshopPhase implements generated.StrictServerInterface.
func (h *Handler) SetWorkshopPhase(ctx context.Context, req generated.SetWorkshopPhaseRequestObject) (generated.SetWorkshopPhaseResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, apperr.ErrValidation
	}
	detail, err := h.service.SetPhase(ctx, actorID, req.ActivityId, string(req.Body.Phase))
	if err != nil {
		return nil, err
	}
	return generated.SetWorkshopPhase200JSONResponse(detailResponse(detail)), nil
}

// CreateWorkshopCriterion implements generated.StrictServerInterface.
func (h *Handler) CreateWorkshopCriterion(ctx context.Context, req generated.CreateWorkshopCriterionRequestObject) (generated.CreateWorkshopCriterionResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, apperr.ErrValidation
	}
	created, err := h.service.CreateCriterion(ctx, actorID, req.ActivityId, CriterionInput{
		Title:       req.Body.Title,
		Description: valueOr(req.Body.Description, ""),
		MaxPoints:   req.Body.MaxPoints,
		Weight:      req.Body.Weight,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateWorkshopCriterion201JSONResponse(criterionResponse(created)), nil
}

// UpdateWorkshopCriterion implements generated.StrictServerInterface.
func (h *Handler) UpdateWorkshopCriterion(ctx context.Context, req generated.UpdateWorkshopCriterionRequestObject) (generated.UpdateWorkshopCriterionResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, apperr.ErrValidation
	}
	updated, err := h.service.UpdateCriterion(ctx, actorID, req.ActivityId, req.CriterionId, CriterionInput{
		Title:       req.Body.Title,
		Description: valueOr(req.Body.Description, ""),
		MaxPoints:   req.Body.MaxPoints,
		Weight:      req.Body.Weight,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateWorkshopCriterion200JSONResponse(criterionResponse(updated)), nil
}

// DeleteWorkshopCriterion implements generated.StrictServerInterface.
func (h *Handler) DeleteWorkshopCriterion(ctx context.Context, req generated.DeleteWorkshopCriterionRequestObject) (generated.DeleteWorkshopCriterionResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeleteCriterion(ctx, actorID, req.ActivityId, req.CriterionId); err != nil {
		return nil, err
	}
	return generated.DeleteWorkshopCriterion204Response{}, nil
}

// ReorderWorkshopCriteria implements generated.StrictServerInterface.
func (h *Handler) ReorderWorkshopCriteria(ctx context.Context, req generated.ReorderWorkshopCriteriaRequestObject) (generated.ReorderWorkshopCriteriaResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, apperr.ErrValidation
	}
	items, err := h.service.ReorderCriteria(ctx, actorID, req.ActivityId, req.Body.CriterionIds)
	if err != nil {
		return nil, err
	}
	out := make([]generated.WorkshopCriterion, len(items))
	for i, c := range items {
		out[i] = criterionResponse(c)
	}
	return generated.ReorderWorkshopCriteria200JSONResponse{Items: out}, nil
}

// UpsertWorkshopSubmission implements generated.StrictServerInterface.
func (h *Handler) UpsertWorkshopSubmission(ctx context.Context, req generated.UpsertWorkshopSubmissionRequestObject) (generated.UpsertWorkshopSubmissionResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, apperr.ErrValidation
	}
	if err = h.service.CheckSubmission(ctx, userID, req.ActivityId); err != nil {
		return nil, err
	}

	form, err := req.Body.ReadForm(formMemory)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return nil, apperr.Invalid("file", "must not be larger than 25 MiB")
		}
		return nil, fmt.Errorf("workshop: read form: %w: %w", apperr.ErrValidation, err)
	}
	defer func() {
		if removeErr := form.RemoveAll(); removeErr != nil {
			h.logger.WarnContext(ctx, "remove workshop upload spool", slog.Any("error", removeErr))
		}
	}()

	input, closeFile, err := submissionInputFromForm(form)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := closeFile(); closeErr != nil {
			h.logger.WarnContext(ctx, "close workshop upload", slog.Any("error", closeErr))
		}
	}()

	saved, err := h.service.UpsertSubmission(ctx, userID, req.ActivityId, input)
	if err != nil {
		return nil, err
	}
	return generated.UpsertWorkshopSubmission200JSONResponse(submissionResponse(saved)), nil
}

func submissionInputFromForm(form *multipart.Form) (SubmissionInput, func() error, error) {
	noopClose := func() error { return nil }
	input := SubmissionInput{
		Title:            firstFormValue(form, "title"),
		ContentHTML:      firstFormValue(form, "content_html"),
		RemoveAttachment: strings.EqualFold(strings.TrimSpace(firstFormValue(form, "remove_attachment")), "true"),
	}
	files := form.File["file"]
	if len(files) > 1 {
		return SubmissionInput{}, noopClose, apperr.Invalid("file", "only one attachment may be uploaded")
	}
	if len(files) == 1 {
		header := files[0]
		f, err := header.Open()
		if err != nil {
			return SubmissionInput{}, noopClose, fmt.Errorf("workshop: open upload: %w", err)
		}
		input.File = &Upload{
			FileName:    header.Filename,
			ContentType: header.Header.Get("Content-Type"),
			Size:        header.Size,
			Content:     f,
		}
		return input, f.Close, nil
	}
	return input, noopClose, nil
}

func firstFormValue(form *multipart.Form, key string) string {
	vals := form.Value[key]
	if len(vals) == 0 {
		return ""
	}
	return vals[0]
}

// ListWorkshopSubmissions implements generated.StrictServerInterface.
func (h *Handler) ListWorkshopSubmissions(ctx context.Context, req generated.ListWorkshopSubmissionsRequestObject) (generated.ListWorkshopSubmissionsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.service.ListSubmissions(ctx, actorID, req.ActivityId)
	if err != nil {
		return nil, err
	}
	out := make([]generated.WorkshopSubmission, len(items))
	for i, sub := range items {
		out[i] = submissionResponse(sub)
	}
	return generated.ListWorkshopSubmissions200JSONResponse{Items: out}, nil
}

// GetWorkshopSubmission implements generated.StrictServerInterface.
func (h *Handler) GetWorkshopSubmission(ctx context.Context, req generated.GetWorkshopSubmissionRequestObject) (generated.GetWorkshopSubmissionResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	detail, err := h.service.GetSubmission(ctx, userID, req.ActivityId, req.SubmissionId)
	if err != nil {
		return nil, err
	}
	criteria := make([]generated.WorkshopCriterion, len(detail.Criteria))
	for i, c := range detail.Criteria {
		criteria[i] = criterionResponse(c)
	}
	assessments := make([]generated.WorkshopAssessmentSummary, len(detail.Assessments))
	for i, a := range detail.Assessments {
		assessments[i] = assessmentSummaryResponse(a)
	}
	return generated.GetWorkshopSubmission200JSONResponse{
		Submission:  submissionResponse(detail.Submission),
		Criteria:    criteria,
		Assessments: assessments,
	}, nil
}

// OverrideWorkshopSubmissionGrade implements generated.StrictServerInterface.
func (h *Handler) OverrideWorkshopSubmissionGrade(ctx context.Context, req generated.OverrideWorkshopSubmissionGradeRequestObject) (generated.OverrideWorkshopSubmissionGradeResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, apperr.ErrValidation
	}
	override, err := optionalFloat(req.Body.OverrideGrade)
	if err != nil {
		return nil, err
	}
	feedback, err := optionalString(req.Body.TeacherFeedback)
	if err != nil {
		return nil, err
	}
	saved, err := h.service.OverrideSubmissionGrade(ctx, actorID, req.ActivityId, req.SubmissionId, SubmissionGradeOverride{
		OverrideGrade:   override,
		TeacherFeedback: feedback,
	})
	if err != nil {
		return nil, err
	}
	return generated.OverrideWorkshopSubmissionGrade200JSONResponse(submissionResponse(saved)), nil
}

// ListWorkshopAllocations implements generated.StrictServerInterface.
func (h *Handler) ListWorkshopAllocations(ctx context.Context, req generated.ListWorkshopAllocationsRequestObject) (generated.ListWorkshopAllocationsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	overview, err := h.service.ListAllocations(ctx, actorID, req.ActivityId)
	if err != nil {
		return nil, err
	}
	allocs := make([]generated.WorkshopAllocation, len(overview.Allocations))
	for i, a := range overview.Allocations {
		allocs[i] = allocationResponse(a)
	}
	subs := make([]generated.WorkshopSubmission, len(overview.Submissions))
	for i, sub := range overview.Submissions {
		subs[i] = submissionResponse(sub)
	}
	reviewers := make([]generated.WorkshopPerson, len(overview.Reviewers))
	for i, r := range overview.Reviewers {
		reviewers[i] = personResponse(r)
	}
	return generated.ListWorkshopAllocations200JSONResponse{
		Allocations: allocs,
		Submissions: subs,
		Reviewers:   reviewers,
	}, nil
}

// AutoAllocateWorkshop implements generated.StrictServerInterface.
func (h *Handler) AutoAllocateWorkshop(ctx context.Context, req generated.AutoAllocateWorkshopRequestObject) (generated.AutoAllocateWorkshopResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	res, err := h.service.AutoAllocate(ctx, actorID, req.ActivityId)
	if err != nil {
		return nil, err
	}
	allocs := make([]generated.WorkshopAllocation, len(res.Allocations))
	for i, a := range res.Allocations {
		allocs[i] = allocationResponse(a)
	}
	return generated.AutoAllocateWorkshop200JSONResponse{
		CreatedCount:     res.CreatedCount,
		TotalAllocations: res.TotalAllocations,
		Allocations:      allocs,
	}, nil
}

// CreateWorkshopAllocation implements generated.StrictServerInterface.
func (h *Handler) CreateWorkshopAllocation(ctx context.Context, req generated.CreateWorkshopAllocationRequestObject) (generated.CreateWorkshopAllocationResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, apperr.ErrValidation
	}
	created, err := h.service.CreateAllocation(ctx, actorID, req.ActivityId, req.Body.SubmissionId, req.Body.ReviewerId)
	if err != nil {
		return nil, err
	}
	return generated.CreateWorkshopAllocation201JSONResponse(allocationResponse(created)), nil
}

// DeleteWorkshopAllocation implements generated.StrictServerInterface.
func (h *Handler) DeleteWorkshopAllocation(ctx context.Context, req generated.DeleteWorkshopAllocationRequestObject) (generated.DeleteWorkshopAllocationResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeleteAllocation(ctx, actorID, req.ActivityId, req.AllocationId); err != nil {
		return nil, err
	}
	return generated.DeleteWorkshopAllocation204Response{}, nil
}

// GetWorkshopAssessment implements generated.StrictServerInterface.
func (h *Handler) GetWorkshopAssessment(ctx context.Context, req generated.GetWorkshopAssessmentRequestObject) (generated.GetWorkshopAssessmentResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	detail, err := h.service.GetAssessment(ctx, userID, req.ActivityId, req.AssessmentId)
	if err != nil {
		return nil, err
	}
	return generated.GetWorkshopAssessment200JSONResponse(assessmentDetailResponse(detail)), nil
}

// SubmitWorkshopAssessment implements generated.StrictServerInterface.
func (h *Handler) SubmitWorkshopAssessment(ctx context.Context, req generated.SubmitWorkshopAssessmentRequestObject) (generated.SubmitWorkshopAssessmentResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, apperr.ErrValidation
	}
	scores := make([]ScoreInput, len(req.Body.Scores))
	for i, s := range req.Body.Scores {
		scores[i] = ScoreInput{
			CriterionID: s.CriterionId,
			Points:      s.Points,
			Comment:     s.Comment,
		}
	}
	saved, err := h.service.SubmitAssessment(ctx, userID, req.ActivityId, req.AssessmentId, SubmitAssessmentInput{
		OverallFeedback: valueOr(req.Body.OverallFeedback, ""),
		Scores:          scores,
	})
	if err != nil {
		return nil, err
	}
	return generated.SubmitWorkshopAssessment200JSONResponse(assessmentDetailResponse(saved)), nil
}

// ListWorkshopGrades implements generated.StrictServerInterface.
func (h *Handler) ListWorkshopGrades(ctx context.Context, req generated.ListWorkshopGradesRequestObject) (generated.ListWorkshopGradesResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	report, err := h.service.ListGrades(ctx, actorID, req.ActivityId)
	if err != nil {
		return nil, err
	}
	return generated.ListWorkshopGrades200JSONResponse(gradeReportResponse(report)), nil
}

// CalculateWorkshopGrades implements generated.StrictServerInterface.
func (h *Handler) CalculateWorkshopGrades(ctx context.Context, req generated.CalculateWorkshopGradesRequestObject) (generated.CalculateWorkshopGradesResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	report, err := h.service.CalculateGrades(ctx, actorID, req.ActivityId)
	if err != nil {
		return nil, err
	}
	return generated.CalculateWorkshopGrades200JSONResponse(gradeReportResponse(report)), nil
}

// OverrideWorkshopAssessmentGrade implements generated.StrictServerInterface.
func (h *Handler) OverrideWorkshopAssessmentGrade(ctx context.Context, req generated.OverrideWorkshopAssessmentGradeRequestObject) (generated.OverrideWorkshopAssessmentGradeResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, apperr.ErrValidation
	}
	override, err := optionalFloat(req.Body.OverrideGrade)
	if err != nil {
		return nil, err
	}
	row, err := h.service.OverrideAssessmentGrade(ctx, actorID, req.ActivityId, req.ReviewerId, override)
	if err != nil {
		return nil, err
	}
	return generated.OverrideWorkshopAssessmentGrade200JSONResponse(gradeRowResponse(row)), nil
}

// ExportWorkshopGradesCsv implements generated.StrictServerInterface.
func (h *Handler) ExportWorkshopGradesCsv(ctx context.Context, req generated.ExportWorkshopGradesCsvRequestObject) (generated.ExportWorkshopGradesCsvResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	exported, err := h.service.ExportGradesCSV(ctx, actorID, req.ActivityId)
	if err != nil {
		return nil, err
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": exported.Filename})
	cacheControl := "private, no-store"
	noSniff := "nosniff"
	return generated.ExportWorkshopGradesCsv200TextcsvCharsetUtf8Response{
		Body: bytes.NewReader(exported.Content),
		Headers: generated.ExportWorkshopGradesCsv200ResponseHeaders{
			ContentDisposition:  &disposition,
			CacheControl:        &cacheControl,
			XContentTypeOptions: &noSniff,
		},
		ContentLength: int64(len(exported.Content)),
	}, nil
}

// ---- Response Mappers ----

func personResponse(p Person) generated.WorkshopPerson {
	out := generated.WorkshopPerson{
		Id:       p.ID,
		FullName: p.FullName,
	}
	if p.Email != "" {
		out.Email = &p.Email
	}
	if p.AvatarURL != "" {
		out.AvatarUrl = &p.AvatarURL
	}
	return out
}

func optPersonResponse(p *Person) *generated.WorkshopPerson {
	if p == nil {
		return nil
	}
	res := personResponse(*p)
	return &res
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

func settingsResponse(s Settings) generated.WorkshopSettings {
	return generated.WorkshopSettings{
		ActivityId:                 s.ActivityID,
		Phase:                      generated.WorkshopPhase(s.Phase),
		SubmissionMaxScore:         s.SubmissionMaxScore,
		AssessmentMaxScore:         s.AssessmentMaxScore,
		PeersPerSubmission:         int(s.PeersPerSubmission),
		AllowLateSubmissions:       s.AllowLateSubmissions,
		AnonymousPeerReview:        s.AnonymousPeerReview,
		SubmissionStartAt:          s.SubmissionStartAt,
		SubmissionEndAt:            s.SubmissionEndAt,
		AssessmentStartAt:          s.AssessmentStartAt,
		AssessmentEndAt:            s.AssessmentEndAt,
		InstructionsHtml:           s.InstructionsHTML,
		AssessmentInstructionsHtml: s.AssessmentInstructionsHTML,
		CreatedAt:                  s.CreatedAt,
		UpdatedAt:                  s.UpdatedAt,
	}
}

func criterionResponse(c Criterion) generated.WorkshopCriterion {
	return generated.WorkshopCriterion{
		Id:          c.ID,
		ActivityId:  c.ActivityID,
		Position:    int(c.Position),
		Title:       c.Title,
		Description: c.Description,
		MaxPoints:   c.MaxPoints,
		Weight:      c.Weight,
		Locked:      c.Locked,
		CreatedAt:   c.CreatedAt,
		UpdatedAt:   c.UpdatedAt,
	}
}

func attachmentResponse(a *Attachment) *generated.WorkshopAttachment {
	if a == nil {
		return nil
	}
	return &generated.WorkshopAttachment{
		FileName:          a.FileName,
		FileSize:          a.FileSize,
		MimeType:          a.MimeType,
		DownloadUrl:       a.DownloadURL,
		DownloadExpiresAt: a.DownloadExpiresAt,
	}
}

func submissionResponse(sub SubmissionView) generated.WorkshopSubmission {
	return generated.WorkshopSubmission{
		Id:                   sub.ID,
		ActivityId:           sub.ActivityID,
		Author:               optPersonResponse(sub.Author),
		Title:                sub.Title,
		ContentHtml:          sub.ContentHTML,
		Attachment:           attachmentResponse(sub.Attachment),
		SubmittedAt:          sub.SubmittedAt,
		UpdatedAt:            sub.UpdatedAt,
		ComputedGrade:        sub.ComputedGrade,
		OverrideGrade:        sub.OverrideGrade,
		EffectiveGrade:       sub.EffectiveGrade(),
		TeacherFeedback:      sub.TeacherFeedback,
		GradedAt:             sub.GradedAt,
		ReviewsReceivedCount: sub.ReviewsReceivedCount,
		ReviewsAssignedCount: sub.ReviewsAssignedCount,
	}
}

func scoresResponse(scores []AssessmentScore) []generated.WorkshopAssessmentScore {
	out := make([]generated.WorkshopAssessmentScore, len(scores))
	for i, s := range scores {
		out[i] = generated.WorkshopAssessmentScore{
			CriterionId: s.CriterionID,
			Points:      s.Points,
			Comment:     s.Comment,
		}
	}
	return out
}

func assessmentSummaryResponse(a AssessmentSummary) generated.WorkshopAssessmentSummary {
	out := generated.WorkshopAssessmentSummary{
		Id:                   a.ID,
		SubmissionId:         a.SubmissionID,
		SubmissionTitle:      a.SubmissionTitle,
		Author:               optPersonResponse(a.Author),
		Reviewer:             optPersonResponse(a.Reviewer),
		Status:               generated.WorkshopAssessmentStatus(a.Status),
		OverallFeedback:      a.OverallFeedback,
		TotalScore:           a.TotalScore,
		GradingGrade:         a.GradingGrade,
		OverrideGradingGrade: a.OverrideGradingGrade,
		SubmittedAt:          a.SubmittedAt,
		CreatedAt:            a.CreatedAt,
		UpdatedAt:            a.UpdatedAt,
	}
	if len(a.Scores) > 0 {
		sc := scoresResponse(a.Scores)
		out.Scores = &sc
	}
	return out
}

func assessmentDetailResponse(d AssessmentDetail) generated.WorkshopAssessmentDetail {
	criteria := make([]generated.WorkshopCriterion, len(d.Criteria))
	for i, c := range d.Criteria {
		criteria[i] = criterionResponse(c)
	}
	return generated.WorkshopAssessmentDetail{
		Id:                  d.ID,
		ActivityId:          d.ActivityID,
		Status:              generated.WorkshopAssessmentStatus(d.Status),
		Phase:               generated.WorkshopPhase(d.Phase),
		AnonymousPeerReview: d.AnonymousPeerReview,
		CanEdit:             d.CanEdit,
		SubmissionMaxScore:  d.SubmissionMaxScore,
		Reviewer:            optPersonResponse(d.Reviewer),
		OverallFeedback:     d.OverallFeedback,
		TotalScore:          d.TotalScore,
		GradingGrade:        d.GradingGrade,
		SubmittedAt:         d.SubmittedAt,
		Submission: generated.WorkshopPeerSubmission{
			Id:          d.Submission.ID,
			Title:       d.Submission.Title,
			ContentHtml: d.Submission.ContentHTML,
			Attachment:  attachmentResponse(d.Submission.Attachment),
			Author:      optPersonResponse(d.Submission.Author),
			SubmittedAt: d.Submission.SubmittedAt,
		},
		Criteria:  criteria,
		Scores:    scoresResponse(d.Scores),
		CreatedAt: d.CreatedAt,
		UpdatedAt: d.UpdatedAt,
	}
}

func detailResponse(d Detail) generated.WorkshopDetail {
	criteria := make([]generated.WorkshopCriterion, len(d.Criteria))
	for i, c := range d.Criteria {
		criteria[i] = criterionResponse(c)
	}
	myAssessments := make([]generated.WorkshopAssessmentSummary, len(d.MyAssessments))
	for i, a := range d.MyAssessments {
		myAssessments[i] = assessmentSummaryResponse(a)
	}
	received := make([]generated.WorkshopAssessmentSummary, len(d.ReceivedAssessments))
	for i, a := range d.ReceivedAssessments {
		received[i] = assessmentSummaryResponse(a)
	}
	var mySub *generated.WorkshopSubmission
	if d.MySubmission != nil {
		mapped := submissionResponse(*d.MySubmission)
		mySub = &mapped
	}
	return generated.WorkshopDetail{
		Activity: activityResponse(d.Activity),
		Settings: settingsResponse(d.Settings),
		Criteria: criteria,
		Stats: generated.WorkshopStats{
			CriteriaCount:             d.Stats.CriteriaCount,
			SubmissionsCount:          d.Stats.SubmissionsCount,
			AllocationsCount:          d.Stats.AllocationsCount,
			AssessmentsSubmittedCount: d.Stats.AssessmentsSubmittedCount,
			GradedSubmissionsCount:    d.Stats.GradedSubmissionsCount,
		},
		MySubmission:        mySub,
		MyAssessments:       myAssessments,
		ReceivedAssessments: received,
		MyAssessmentGrade:   d.MyAssessmentGrade,
		CanManage:           d.CanManage,
		CanSubmit:           d.CanSubmit,
		CanAssess:           d.CanAssess,
		MaxUploadBytes:      d.MaxUploadBytes,
	}
}

func allocationResponse(a AllocationView) generated.WorkshopAllocation {
	return generated.WorkshopAllocation{
		Id:              a.ID,
		SubmissionId:    a.SubmissionID,
		SubmissionTitle: a.SubmissionTitle,
		Author:          personResponse(a.Author),
		Reviewer:        personResponse(a.Reviewer),
		Status:          generated.WorkshopAssessmentStatus(a.Status),
		TotalScore:      a.TotalScore,
		SubmittedAt:     a.SubmittedAt,
		CreatedAt:       a.CreatedAt,
	}
}

func gradeRowResponse(r GradeRow) generated.WorkshopGradeRow {
	out := generated.WorkshopGradeRow{
		User:                     personResponse(r.User),
		SubmissionId:             r.SubmissionID,
		SubmittedAt:              r.SubmittedAt,
		ReviewsReceivedCount:     r.ReviewsReceivedCount,
		ComputedSubmissionGrade:  r.ComputedSubmissionGrade,
		OverrideSubmissionGrade:  r.OverrideSubmissionGrade,
		EffectiveSubmissionGrade: r.EffectiveSubmissionGrade,
		AllocationsTotal:         r.AllocationsTotal,
		AllocationsCompleted:     r.AllocationsCompleted,
		ComputedAssessmentGrade:  r.ComputedAssessmentGrade,
		OverrideAssessmentGrade:  r.OverrideAssessmentGrade,
		EffectiveAssessmentGrade: r.EffectiveAssessmentGrade,
	}
	if r.SubmissionTitle != "" {
		out.SubmissionTitle = &r.SubmissionTitle
	}
	if r.TeacherFeedback != "" {
		out.TeacherFeedback = &r.TeacherFeedback
	}
	return out
}

func gradeReportResponse(r GradeReport) generated.WorkshopGradeReport {
	rows := make([]generated.WorkshopGradeRow, len(r.Rows))
	for i, row := range r.Rows {
		rows[i] = gradeRowResponse(row)
	}
	return generated.WorkshopGradeReport{
		SubmissionMaxScore: r.SubmissionMaxScore,
		AssessmentMaxScore: r.AssessmentMaxScore,
		CalculatedAt:       r.CalculatedAt,
		Rows:               rows,
	}
}
