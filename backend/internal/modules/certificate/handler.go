package certificate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imagecheck"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

const (
	backgroundCacheControl = "private, max-age=300"
	backgroundCSP          = "default-src 'none'; sandbox"
	privateNoStore         = "private, no-store"
	publicNoStore          = "no-store"
	noSniff                = "nosniff"
)

// Handler implements the certificate operations of the strict server interface.
type Handler struct {
	service *Service
}

// NewHandler creates a Handler.
func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func caller(ctx context.Context) (uuid.UUID, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return uuid.Nil, fmt.Errorf("certificate: anonymous request: %w", apperr.ErrUnauthorized)
	}
	return userID, nil
}

// ---- template ----

// GetCertificateTemplate implements generated.StrictServerInterface.
func (h *Handler) GetCertificateTemplate(ctx context.Context, request generated.GetCertificateTemplateRequestObject) (generated.GetCertificateTemplateResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	view, err := h.service.Template(ctx, actorID, request.CourseId)
	if err != nil {
		return nil, err
	}
	return generated.GetCertificateTemplate200JSONResponse(templateResponse(view)), nil
}

// UpdateCertificateTemplate implements generated.StrictServerInterface.
func (h *Handler) UpdateCertificateTemplate(ctx context.Context, request generated.UpdateCertificateTemplateRequestObject) (generated.UpdateCertificateTemplateResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	settings, err := settingsFrom(request.Body)
	if err != nil {
		return nil, err
	}
	view, err := h.service.SaveTemplate(ctx, actorID, request.CourseId, settings)
	if err != nil {
		return nil, err
	}
	return generated.UpdateCertificateTemplate200JSONResponse(templateResponse(view)), nil
}

// PreviewCertificatePdf implements generated.StrictServerInterface.
func (h *Handler) PreviewCertificatePdf(ctx context.Context, request generated.PreviewCertificatePdfRequestObject) (generated.PreviewCertificatePdfResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	settings, err := settingsFrom(request.Body)
	if err != nil {
		return nil, err
	}
	document, err := h.service.Preview(ctx, actorID, request.CourseId, settings)
	if err != nil {
		return nil, err
	}
	disposition, cache, sniff := storage.ContentDisposition(document.Filename), privateNoStore, noSniff
	return generated.PreviewCertificatePdf200ApplicationpdfResponse{
		Body: bytes.NewReader(document.Content), ContentLength: int64(len(document.Content)),
		Headers: generated.PreviewCertificatePdf200ResponseHeaders{
			ContentDisposition: &disposition, CacheControl: &cache, XContentTypeOptions: &sniff,
		},
	}, nil
}

// ---- background ----

// UploadCertificateBackground implements generated.StrictServerInterface.
func (h *Handler) UploadCertificateBackground(ctx context.Context, request generated.UploadCertificateBackgroundRequestObject) (generated.UploadCertificateBackgroundResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.AuthorizeTemplate(ctx, actorID, request.CourseId); err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.Invalid(imagecheck.Field, "exactly one file is required")
	}
	raw, err := readFilePart(request.Body)
	if err != nil {
		return nil, err
	}
	view, err := h.service.SetBackground(ctx, actorID, request.CourseId, raw)
	if err != nil {
		return nil, err
	}
	return generated.UploadCertificateBackground201JSONResponse(templateResponse(view)), nil
}

func readFilePart(body *multipart.Reader) ([]byte, error) {
	for {
		part, err := body.NextPart()
		if errors.Is(err, io.EOF) {
			return nil, apperr.Invalid(imagecheck.Field, "exactly one file is required")
		}
		if err != nil {
			return nil, uploadError(err)
		}
		if part.FormName() != imagecheck.Field {
			continue
		}
		// One byte more than allowed, so that the size check sees the excess.
		raw, err := io.ReadAll(io.LimitReader(part, MaxBackgroundSize+1))
		if err != nil {
			return nil, uploadError(err)
		}
		return raw, nil
	}
}

func uploadError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return apperr.Invalid(imagecheck.Field, "must not be larger than 10 MiB")
	}
	return fmt.Errorf("certificate: read upload: %w: %w", apperr.ErrValidation, err)
}

// GetCertificateBackground implements generated.StrictServerInterface.
func (h *Handler) GetCertificateBackground(ctx context.Context, request generated.GetCertificateBackgroundRequestObject) (generated.GetCertificateBackgroundResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	file, err := h.service.OpenBackground(ctx, actorID, request.CourseId)
	if err != nil {
		return nil, err
	}
	cache, csp, sniff := backgroundCacheControl, backgroundCSP, noSniff
	return generated.GetCertificateBackground200ImageResponse{
		Body: file.Body, ContentType: file.ContentType, ContentLength: file.Size,
		Headers: generated.GetCertificateBackground200ResponseHeaders{
			CacheControl: &cache, ContentSecurityPolicy: &csp, XContentTypeOptions: &sniff,
		},
	}, nil
}

// DeleteCertificateBackground implements generated.StrictServerInterface.
func (h *Handler) DeleteCertificateBackground(ctx context.Context, request generated.DeleteCertificateBackgroundRequestObject) (generated.DeleteCertificateBackgroundResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.service.RemoveBackground(ctx, actorID, request.CourseId); err != nil {
		return nil, err
	}
	return generated.DeleteCertificateBackground204Response{}, nil
}

// ---- certificates ----

// ListCourseCertificates implements generated.StrictServerInterface.
func (h *Handler) ListCourseCertificates(ctx context.Context, request generated.ListCourseCertificatesRequestObject) (generated.ListCourseCertificatesResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.service.CourseCertificates(ctx, actorID, request.CourseId)
	if err != nil {
		return nil, err
	}
	return generated.ListCourseCertificates200JSONResponse{Items: h.certificateResponses(items)}, nil
}

// IssueCourseCertificates implements generated.StrictServerInterface.
func (h *Handler) IssueCourseCertificates(ctx context.Context, request generated.IssueCourseCertificatesRequestObject) (generated.IssueCourseCertificatesResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	var ids []uuid.UUID
	if request.Body.UserId != nil {
		ids = append(ids, *request.Body.UserId)
	}
	if request.Body.UserIds != nil {
		ids = append(ids, *request.Body.UserIds...)
	}
	result, err := h.service.Issue(ctx, actorID, request.CourseId, ids)
	if err != nil {
		return nil, err
	}
	return generated.IssueCourseCertificates200JSONResponse{
		Items: h.certificateResponses(result.Certificates), IssuedCount: result.Issued,
		ReinstatedCount: result.Reinstated, ExistingCount: result.Existing,
	}, nil
}

// RevokeCertificate implements generated.StrictServerInterface.
func (h *Handler) RevokeCertificate(ctx context.Context, request generated.RevokeCertificateRequestObject) (generated.RevokeCertificateResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	c, err := h.service.Revoke(ctx, actorID, request.Id, request.Body.Reason)
	if err != nil {
		return nil, err
	}
	return generated.RevokeCertificate200JSONResponse(h.certificateResponse(c)), nil
}

// ReinstateCertificate implements generated.StrictServerInterface.
func (h *Handler) ReinstateCertificate(ctx context.Context, request generated.ReinstateCertificateRequestObject) (generated.ReinstateCertificateResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	c, err := h.service.Reinstate(ctx, actorID, request.Id)
	if err != nil {
		return nil, err
	}
	return generated.ReinstateCertificate200JSONResponse(h.certificateResponse(c)), nil
}

// ListMyCertificates implements generated.StrictServerInterface.
func (h *Handler) ListMyCertificates(ctx context.Context, _ generated.ListMyCertificatesRequestObject) (generated.ListMyCertificatesResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.service.MyCertificates(ctx, userID)
	if err != nil {
		return nil, err
	}
	return generated.ListMyCertificates200JSONResponse{Items: h.certificateResponses(items)}, nil
}

// GetMyCourseCertificate implements generated.StrictServerInterface.
func (h *Handler) GetMyCourseCertificate(ctx context.Context, request generated.GetMyCourseCertificateRequestObject) (generated.GetMyCourseCertificateResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	status, err := h.service.MyCourseCertificate(ctx, userID, request.CourseId)
	if err != nil {
		return nil, err
	}
	response := generated.GetMyCourseCertificate200JSONResponse{CourseId: status.CourseID, Enabled: status.Enabled}
	if status.Certificate != nil {
		mine := h.certificateResponse(*status.Certificate)
		response.Certificate = &mine
	}
	return response, nil
}

// DownloadCertificate implements generated.StrictServerInterface.
func (h *Handler) DownloadCertificate(ctx context.Context, request generated.DownloadCertificateRequestObject) (generated.DownloadCertificateResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	document, err := h.service.Download(ctx, actorID, request.Id)
	if err != nil {
		return nil, err
	}
	disposition, cache, sniff := storage.ContentDisposition(document.Filename), privateNoStore, noSniff
	return generated.DownloadCertificate200ApplicationpdfResponse{
		Body: bytes.NewReader(document.Content), ContentLength: int64(len(document.Content)),
		Headers: generated.DownloadCertificate200ResponseHeaders{
			ContentDisposition: &disposition, CacheControl: &cache, XContentTypeOptions: &sniff,
		},
	}, nil
}

// VerifyCertificate implements generated.StrictServerInterface. It is public:
// the response has only what the document itself states, and never the holder's
// id, username, email address or grade.
func (h *Handler) VerifyCertificate(ctx context.Context, request generated.VerifyCertificateRequestObject) (generated.VerifyCertificateResponseObject, error) {
	c, err := h.service.Verify(ctx, request.Code)
	if err != nil {
		return nil, err
	}
	body := generated.CertificateVerification{
		Code: c.Code, Status: statusOf(c), RecipientName: c.RecipientName, CourseTitle: c.CourseTitle,
		InstitutionName: c.InstitutionName, CompletionDate: openapi_types.Date{Time: c.CompletionDay()},
		IssuedAt: c.IssuedAt, RevokedAt: c.RevokedAt,
	}
	if c.Revoked() {
		body.RevokeReason = &c.RevokeReason
	}
	cache := publicNoStore
	return generated.VerifyCertificate200JSONResponse{
		Body: body, Headers: generated.VerifyCertificate200ResponseHeaders{CacheControl: &cache},
	}, nil
}

// ---- mapping ----

func statusOf(c Certificate) generated.CertificateStatus {
	if c.Revoked() {
		return generated.CertificateStatusRevoked
	}
	return generated.CertificateStatusValid
}

func (h *Handler) certificateResponse(c Certificate) generated.Certificate {
	out := generated.Certificate{
		Id: c.ID, CourseId: c.CourseID, UserId: c.UserID, Code: c.Code, Status: statusOf(c),
		RecipientName: c.RecipientName, CourseTitle: c.CourseTitle, InstitutionName: c.InstitutionName,
		CompletionDate: openapi_types.Date{Time: c.CompletionDay()}, FinalGrade: c.FinalGrade,
		AutoIssued: c.Print.Automatic, IssuedAt: c.IssuedAt, RevokedAt: c.RevokedAt,
		VerificationUrl: h.service.VerifyURL(c.Code),
	}
	if c.Revoked() {
		out.RevokeReason = &c.RevokeReason
	}
	return out
}

func (h *Handler) certificateResponses(items []Certificate) []generated.Certificate {
	out := make([]generated.Certificate, len(items))
	for i, c := range items {
		out[i] = h.certificateResponse(c)
	}
	return out
}

func settingsFrom(body *generated.CertificateTemplateInput) (TemplateSettings, error) {
	if body == nil {
		return TemplateSettings{}, apperr.ErrValidation
	}
	if body.Elements == nil {
		return TemplateSettings{}, apperr.Invalid("elements", "is required")
	}
	elements := make([]Element, len(body.Elements))
	for i, e := range body.Elements {
		elements[i] = Element{
			ID: e.Id, Key: Key(e.Key), XPct: e.XPct, YPct: e.YPct, WidthPct: e.WidthPct, HeightPct: e.HeightPct,
			Font: Font(e.FontFamily), FontSize: e.FontSize, Color: e.Color, Align: Align(e.Align), Visible: e.Visible,
		}
		if e.Label != nil {
			elements[i].Label = *e.Label
		}
		if e.StaticText != nil {
			elements[i].StaticText = *e.StaticText
		}
	}
	return TemplateSettings{
		Title: body.Title, Enabled: body.IsEnabled, AutoIssue: body.AutoIssueOnCompletion,
		Orientation: Orientation(body.Orientation), CodePrefix: body.CodePrefix, Elements: elements,
		Transcript: transcriptFrom(body.TranscriptConfig),
	}, nil
}

func transcriptFrom(body generated.CertificateTranscriptConfig) TranscriptConfig {
	scale := make(GradeScale, len(body.GradeScale))
	for i, band := range body.GradeScale {
		scale[i] = GradeBand{MinScore: band.MinScore, Letter: band.Letter, Predicate: band.Predicate}
	}
	return TranscriptConfig{
		Enabled: body.Enabled, Mode: TranscriptMode(body.Mode), Title: body.Title, ShowLetterGrade: body.ShowLetterGrade,
		ShowPredicate: body.ShowPredicate, ShowItemWeights: body.ShowItemWeights, GradeScale: scale,
	}
}

func transcriptResponse(c TranscriptConfig) generated.CertificateTranscriptConfig {
	return generated.CertificateTranscriptConfig{
		Enabled: c.Enabled, Mode: generated.CertificateTranscriptMode(c.Mode), Title: c.Title, ShowLetterGrade: c.ShowLetterGrade,
		ShowPredicate: c.ShowPredicate, ShowItemWeights: c.ShowItemWeights, GradeScale: scaleResponse(c.GradeScale),
	}
}

func scaleResponse(scale GradeScale) []generated.CertificateGradeBand {
	out := make([]generated.CertificateGradeBand, len(scale))
	for i, band := range scale {
		out[i] = generated.CertificateGradeBand{MinScore: band.MinScore, Letter: band.Letter, Predicate: band.Predicate}
	}
	return out
}

func templateResponse(view TemplateView) generated.CertificateTemplate {
	out := generated.CertificateTemplate{
		CourseId: view.CourseID, IsConfigured: view.Configured(), Title: view.Title, IsEnabled: view.Enabled,
		AutoIssueOnCompletion: view.AutoIssue, Orientation: generated.CertificateOrientation(view.Orientation),
		CodePrefix: view.CodePrefix, Elements: elementResponses(view.Elements), HasBackground: view.Background != nil,
		TranscriptConfig: transcriptResponse(view.Transcript), DefaultGradeScale: scaleResponse(view.DefaultScale),
		DefaultLayouts: generated.CertificateLayouts{
			Landscape: elementResponses(view.Defaults.Landscape), Portrait: elementResponses(view.Defaults.Portrait),
		},
	}
	if view.Configured() {
		out.UpdatedAt = &view.UpdatedAt
	}
	if view.Background != nil {
		version := view.Background.version()
		out.BackgroundWidth, out.BackgroundHeight = &view.Background.Width, &view.Background.Height
		out.BackgroundVersion = &version
	}
	return out
}

func elementResponses(elements []Element) []generated.CertificateElement {
	out := make([]generated.CertificateElement, len(elements))
	for i, e := range elements {
		out[i] = generated.CertificateElement{
			Id: e.ID, Key: generated.CertificateElementKey(e.Key),
			XPct: e.XPct, YPct: e.YPct, WidthPct: e.WidthPct, HeightPct: e.HeightPct,
			FontFamily: generated.CertificateFontFamily(e.Font), FontSize: e.FontSize, Color: e.Color,
			Align: generated.CertificateTextAlign(e.Align), Visible: e.Visible,
		}
		if e.Label != "" {
			out[i].Label = &e.Label
		}
		if e.StaticText != "" {
			out[i].StaticText = &e.StaticText
		}
	}
	return out
}
