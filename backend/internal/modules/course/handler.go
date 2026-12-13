package course

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imagecheck"
)

const (
	defaultPageSize              = 20
	courseImageOpenCacheControl  = "private, max-age=31536000, immutable"
	courseImageDraftCacheControl = "private, no-store"
	courseImageCSP               = "default-src 'none'; sandbox"
	courseImageNoSniff           = "nosniff"
)

// Handler implements the course operations of the strict server interface.
type Handler struct {
	service *Service
}

// NewHandler creates a Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// ---- categories ----

// ListCategories implements generated.StrictServerInterface.
func (h *Handler) ListCategories(ctx context.Context, request generated.ListCategoriesRequestObject) (generated.ListCategoriesResponseObject, error) {
	includeHidden := request.Params.IncludeHidden != nil && *request.Params.IncludeHidden
	categories, err := h.service.ListCategories(ctx, viewer(ctx), includeHidden)
	if err != nil {
		return nil, err
	}
	items := make([]generated.Category, len(categories))
	for i, category := range categories {
		items[i] = categoryResponse(category)
	}
	return generated.ListCategories200JSONResponse{Items: items}, nil
}

// CreateCategory implements generated.StrictServerInterface.
func (h *Handler) CreateCategory(ctx context.Context, request generated.CreateCategoryRequestObject) (generated.CreateCategoryResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	category, err := h.service.CreateCategory(ctx, actorID, NewCategory{
		ParentID: body.ParentId, Name: body.Name, Slug: body.Slug,
		Description: valueOr(body.Description, ""), SortOrder: valueOr(body.SortOrder, 0),
		IsVisible: valueOr(body.IsVisible, true),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateCategory201JSONResponse(categoryResponse(category)), nil
}

// UpdateCategory implements generated.StrictServerInterface.
func (h *Handler) UpdateCategory(ctx context.Context, request generated.UpdateCategoryRequestObject) (generated.UpdateCategoryResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	parentID, move, err := optional("parent_id", body.ParentId)
	if err != nil {
		return nil, err
	}
	category, err := h.service.UpdateCategory(ctx, actorID, request.Id, CategoryChanges{
		Move: move, ParentID: parentID, Name: body.Name, Slug: body.Slug,
		Description: body.Description, SortOrder: body.SortOrder, IsVisible: body.IsVisible,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateCategory200JSONResponse(categoryResponse(category)), nil
}

// DeleteCategory implements generated.StrictServerInterface.
func (h *Handler) DeleteCategory(ctx context.Context, request generated.DeleteCategoryRequestObject) (generated.DeleteCategoryResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.service.DeleteCategory(ctx, actorID, request.Id); err != nil {
		return nil, err
	}
	return generated.DeleteCategory204Response{}, nil
}

// ---- courses ----

// ListCourses implements generated.StrictServerInterface.
func (h *Handler) ListCourses(ctx context.Context, request generated.ListCoursesRequestObject) (generated.ListCoursesResponseObject, error) {
	params := request.Params
	filter := CatalogFilter{
		CategoryID: params.CategoryId, Search: valueOr(params.Search, ""),
		Limit: valueOr(params.Limit, defaultPageSize), Offset: valueOr(params.Offset, 0),
	}
	if params.Status != nil {
		filter.Status = string(*params.Status)
	}
	courses, total, err := h.service.ListCourses(ctx, viewer(ctx), filter)
	if err != nil {
		return nil, err
	}
	return generated.ListCourses200JSONResponse{
		Items: courseResponses(courses), Total: total, Limit: filter.Limit, Offset: filter.Offset,
	}, nil
}

// ListMyCourses implements generated.StrictServerInterface.
func (h *Handler) ListMyCourses(ctx context.Context, request generated.ListMyCoursesRequestObject) (generated.ListMyCoursesResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	limit := valueOr(request.Params.Limit, defaultPageSize)
	offset := valueOr(request.Params.Offset, 0)
	courses, total, err := h.service.ListMyCourses(ctx, userID, limit, offset)
	if err != nil {
		return nil, err
	}
	return generated.ListMyCourses200JSONResponse{
		Items: courseResponses(courses), Total: total, Limit: limit, Offset: offset,
	}, nil
}

// CreateCourse implements generated.StrictServerInterface.
func (h *Handler) CreateCourse(ctx context.Context, request generated.CreateCourseRequestObject) (generated.CreateCourseResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	var tags []string
	if body.Tags != nil {
		tags = *body.Tags
	}
	course, err := h.service.CreateCourse(ctx, actorID, NewCourse{
		CategoryID:               body.CategoryId,
		Code:                     body.Code,
		IDNumber:                 body.IdNumber,
		Title:                    body.Title,
		ShortName:                valueOr(body.ShortName, ""),
		Summary:                  valueOr(body.Summary, ""),
		Visibility:               string(valueOr(body.Visibility, "")),
		Visible:                  body.Visible,
		StartDate:                body.StartDate,
		EndDate:                  body.EndDate,
		CourseFormat:             string(valueOr(body.CourseFormat, "")),
		HiddenSections:           string(valueOr(body.HiddenSections, "")),
		CourseLayout:             string(valueOr(body.CourseLayout, "")),
		ForceLanguage:            string(valueOr(body.ForceLanguage, "")),
		AnnouncementsCount:       body.AnnouncementsCount,
		ShowGrades:               body.ShowGrades,
		ShowActivityDates:        body.ShowActivityDates,
		MaxUploadBytes:           body.MaxUploadBytes,
		CompletionEnabled:        body.CompletionEnabled,
		ShowCompletionConditions: body.ShowCompletionConditions,
		GroupMode:                string(valueOr(body.GroupMode, "")),
		ForceGroupMode:           body.ForceGroupMode,
		Tags:                     tags,
		SelfEnrolEnabled:         valueOr(body.SelfEnrolEnabled, false),
		EnrollmentKey:            body.EnrollmentKey,
		MaxStudents:              body.MaxStudents,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateCourse201JSONResponse(courseDetail(course, nil)), nil
}

// GetCourse implements generated.StrictServerInterface.
func (h *Handler) GetCourse(ctx context.Context, request generated.GetCourseRequestObject) (generated.GetCourseResponseObject, error) {
	course, sections, err := h.service.GetCourse(ctx, viewer(ctx), request.Id)
	if err != nil {
		return nil, err
	}
	return generated.GetCourse200JSONResponse(courseDetail(course, sections)), nil
}

// UpdateCourse implements generated.StrictServerInterface.
func (h *Handler) UpdateCourse(ctx context.Context, request generated.UpdateCourseRequestObject) (generated.UpdateCourseResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	changes := CourseChanges{
		CategoryID:               body.CategoryId,
		Code:                     body.Code,
		SetIDNumber:              body.IdNumber.IsSpecified(),
		Title:                    body.Title,
		ShortName:                body.ShortName,
		Summary:                  body.Summary,
		Visible:                  body.Visible,
		SetStartDate:             body.StartDate.IsSpecified(),
		SetEndDate:               body.EndDate.IsSpecified(),
		AnnouncementsCount:       body.AnnouncementsCount,
		ShowGrades:               body.ShowGrades,
		ShowActivityDates:        body.ShowActivityDates,
		MaxUploadBytes:           body.MaxUploadBytes,
		CompletionEnabled:        body.CompletionEnabled,
		ShowCompletionConditions: body.ShowCompletionConditions,
		ForceGroupMode:           body.ForceGroupMode,
		SelfEnrolEnabled:         body.SelfEnrolEnabled,
		SetEnrollmentKey:         body.EnrollmentKey.IsSpecified(),
		SetMaxStudents:           body.MaxStudents.IsSpecified(),
	}
	if body.Visibility != nil {
		visibility := string(*body.Visibility)
		changes.Visibility = &visibility
	}
	if body.CourseFormat != nil {
		v := string(*body.CourseFormat)
		changes.CourseFormat = &v
	}
	if body.HiddenSections != nil {
		v := string(*body.HiddenSections)
		changes.HiddenSections = &v
	}
	if body.CourseLayout != nil {
		v := string(*body.CourseLayout)
		changes.CourseLayout = &v
	}
	if body.ForceLanguage != nil {
		v := string(*body.ForceLanguage)
		changes.ForceLanguage = &v
	}
	if body.GroupMode != nil {
		v := string(*body.GroupMode)
		changes.GroupMode = &v
	}
	if body.Tags != nil {
		changes.SetTags = true
		changes.Tags = *body.Tags
	}
	if changes.IDNumber, _, err = optional("id_number", body.IdNumber); err != nil {
		return nil, err
	}
	if changes.StartDate, _, err = optional("start_date", body.StartDate); err != nil {
		return nil, err
	}
	if changes.EndDate, _, err = optional("end_date", body.EndDate); err != nil {
		return nil, err
	}
	if changes.EnrollmentKey, _, err = optional("enrollment_key", body.EnrollmentKey); err != nil {
		return nil, err
	}
	if changes.MaxStudents, _, err = optional("max_students", body.MaxStudents); err != nil {
		return nil, err
	}
	course, err := h.service.UpdateCourse(ctx, actorID, request.Id, changes)
	if err != nil {
		return nil, err
	}
	return generated.UpdateCourse200JSONResponse(courseResponse(course)), nil
}

// DeleteCourse implements generated.StrictServerInterface.
func (h *Handler) DeleteCourse(ctx context.Context, request generated.DeleteCourseRequestObject) (generated.DeleteCourseResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.service.DeleteCourse(ctx, actorID, request.Id); err != nil {
		return nil, err
	}
	return generated.DeleteCourse204Response{}, nil
}

// PublishCourse implements generated.StrictServerInterface.
func (h *Handler) PublishCourse(ctx context.Context, request generated.PublishCourseRequestObject) (generated.PublishCourseResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	course, err := h.service.PublishCourse(ctx, actorID, request.Id)
	if err != nil {
		return nil, err
	}
	return generated.PublishCourse200JSONResponse(courseResponse(course)), nil
}

// ArchiveCourse implements generated.StrictServerInterface.
func (h *Handler) ArchiveCourse(ctx context.Context, request generated.ArchiveCourseRequestObject) (generated.ArchiveCourseResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	course, err := h.service.ArchiveCourse(ctx, actorID, request.Id)
	if err != nil {
		return nil, err
	}
	return generated.ArchiveCourse200JSONResponse(courseResponse(course)), nil
}

// ---- course images & tags ----

// UploadCourseImage implements generated.StrictServerInterface.
func (h *Handler) UploadCourseImage(ctx context.Context, request generated.UploadCourseImageRequestObject) (generated.UploadCourseImageResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.AuthorizeCourseImage(ctx, actorID, request.CourseId); err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.Invalid(imagecheck.Field, "exactly one file is required")
	}
	raw, err := readImageFilePart(request.Body)
	if err != nil {
		return nil, err
	}
	uploaded, err := h.service.SetCourseImage(ctx, actorID, request.CourseId, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	return generated.UploadCourseImage201JSONResponse{
		ImageUrl: uploaded.URL, ContentType: uploaded.ContentType, FileSize: uploaded.Size,
	}, nil
}

// DeleteCourseImage implements generated.StrictServerInterface.
func (h *Handler) DeleteCourseImage(ctx context.Context, request generated.DeleteCourseImageRequestObject) (generated.DeleteCourseImageResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.service.DeleteCourseImage(ctx, actorID, request.CourseId); err != nil {
		return nil, err
	}
	return generated.DeleteCourseImage204Response{}, nil
}

// GetCourseImage implements generated.StrictServerInterface.
func (h *Handler) GetCourseImage(ctx context.Context, request generated.GetCourseImageRequestObject) (generated.GetCourseImageResponseObject, error) {
	img, err := h.service.OpenCourseImage(ctx, viewer(ctx), request.Filename)
	if err != nil {
		return nil, err
	}
	cacheControl := courseImageDraftCacheControl
	if img.Open {
		cacheControl = courseImageOpenCacheControl
	}
	csp, noSniff := courseImageCSP, courseImageNoSniff
	return generated.GetCourseImage200AsteriskResponse{
		Body:          img.Body,
		ContentType:   img.ContentType,
		ContentLength: img.Size,
		Headers: generated.GetCourseImage200ResponseHeaders{
			CacheControl: &cacheControl, ContentSecurityPolicy: &csp, XContentTypeOptions: &noSniff,
		},
	}, nil
}

// ListCourseTags implements generated.StrictServerInterface.
func (h *Handler) ListCourseTags(ctx context.Context, request generated.ListCourseTagsRequestObject) (generated.ListCourseTagsResponseObject, error) {
	if _, err := caller(ctx); err != nil {
		return nil, err
	}
	names, err := h.service.SearchCourseTags(ctx, valueOr(request.Params.Q, ""))
	if err != nil {
		return nil, err
	}
	if names == nil {
		names = []string{}
	}
	return generated.ListCourseTags200JSONResponse{Items: names}, nil
}

func readImageFilePart(body *multipart.Reader) ([]byte, error) {
	for {
		part, err := body.NextPart()
		if errors.Is(err, io.EOF) {
			return nil, apperr.Invalid(imagecheck.Field, "exactly one file is required")
		}
		if err != nil {
			return nil, imageUploadError(err)
		}
		if part.FormName() != imagecheck.Field {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(part, MaxImageSize+1))
		if err != nil {
			return nil, imageUploadError(err)
		}
		return raw, nil
	}
}

func imageUploadError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return apperr.Invalid(imagecheck.Field, "must not be larger than 2 MiB")
	}
	return fmt.Errorf("course: read upload: %w: %w", apperr.ErrValidation, err)
}

// ---- sections ----

// CreateSection implements generated.StrictServerInterface.
func (h *Handler) CreateSection(ctx context.Context, request generated.CreateSectionRequestObject) (generated.CreateSectionResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	section, err := h.service.CreateSection(ctx, actorID, request.Id, NewSection{
		Title: body.Title, Summary: valueOr(body.Summary, ""), IsVisible: valueOr(body.IsVisible, true),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateSection201JSONResponse(sectionResponse(section)), nil
}

// UpdateSection implements generated.StrictServerInterface.
func (h *Handler) UpdateSection(ctx context.Context, request generated.UpdateSectionRequestObject) (generated.UpdateSectionResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	section, err := h.service.UpdateSection(ctx, actorID, request.Id, request.SectionId, SectionChanges{
		Title: body.Title, Summary: body.Summary, IsVisible: body.IsVisible,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateSection200JSONResponse(sectionResponse(section)), nil
}

// DeleteSection implements generated.StrictServerInterface.
func (h *Handler) DeleteSection(ctx context.Context, request generated.DeleteSectionRequestObject) (generated.DeleteSectionResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.service.DeleteSection(ctx, actorID, request.Id, request.SectionId); err != nil {
		return nil, err
	}
	return generated.DeleteSection204Response{}, nil
}

// ReorderSections implements generated.StrictServerInterface.
func (h *Handler) ReorderSections(ctx context.Context, request generated.ReorderSectionsRequestObject) (generated.ReorderSectionsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	sections, err := h.service.ReorderSections(ctx, actorID, request.Id, request.Body.SectionIds)
	if err != nil {
		return nil, err
	}
	return generated.ReorderSections200JSONResponse{Items: sectionResponses(sections)}, nil
}

// ---- enrolments ----

// ListEnrollments implements generated.StrictServerInterface.
func (h *Handler) ListEnrollments(ctx context.Context, request generated.ListEnrollmentsRequestObject) (generated.ListEnrollmentsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	limit := valueOr(request.Params.Limit, defaultPageSize)
	offset := valueOr(request.Params.Offset, 0)
	enrollments, total, err := h.service.ListEnrollments(ctx, actorID, request.Id, limit, offset)
	if err != nil {
		return nil, err
	}
	items := make([]generated.Enrollment, len(enrollments))
	for i, enrollment := range enrollments {
		items[i] = enrollmentResponse(enrollment)
	}
	return generated.ListEnrollments200JSONResponse{Items: items, Total: total, Limit: limit, Offset: offset}, nil
}

// CreateEnrollment implements generated.StrictServerInterface.
func (h *Handler) CreateEnrollment(ctx context.Context, request generated.CreateEnrollmentRequestObject) (generated.CreateEnrollmentResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	enrollment, err := h.service.CreateEnrollment(ctx, actorID, request.Id, body.UserId, string(valueOr(body.RoleSlug, "")))
	if err != nil {
		return nil, err
	}
	return generated.CreateEnrollment201JSONResponse(enrollmentResponse(enrollment)), nil
}

// SelfEnrol implements generated.StrictServerInterface.
func (h *Handler) SelfEnrol(ctx context.Context, request generated.SelfEnrolRequestObject) (generated.SelfEnrolResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	key := ""
	if request.Body != nil {
		key = valueOr(request.Body.EnrollmentKey, "")
	}
	enrollment, err := h.service.SelfEnrol(ctx, userID, request.Id, key)
	if err != nil {
		return nil, err
	}
	return generated.SelfEnrol201JSONResponse(enrollmentResponse(enrollment)), nil
}

// UpdateEnrollment implements generated.StrictServerInterface.
func (h *Handler) UpdateEnrollment(ctx context.Context, request generated.UpdateEnrollmentRequestObject) (generated.UpdateEnrollmentResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	var changes EnrollmentChanges
	if body.RoleSlug != nil {
		role := string(*body.RoleSlug)
		changes.RoleSlug = &role
	}
	if body.Status != nil {
		status := string(*body.Status)
		changes.Status = &status
	}
	enrollment, err := h.service.UpdateEnrollment(ctx, actorID, request.Id, request.EnrollmentId, changes)
	if err != nil {
		return nil, err
	}
	return generated.UpdateEnrollment200JSONResponse(enrollmentResponse(enrollment)), nil
}

// DeleteEnrollment implements generated.StrictServerInterface.
func (h *Handler) DeleteEnrollment(ctx context.Context, request generated.DeleteEnrollmentRequestObject) (generated.DeleteEnrollmentResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.service.DeleteEnrollment(ctx, actorID, request.Id, request.EnrollmentId); err != nil {
		return nil, err
	}
	return generated.DeleteEnrollment204Response{}, nil
}

// SearchEnrollmentCandidates implements generated.StrictServerInterface.
func (h *Handler) SearchEnrollmentCandidates(ctx context.Context, request generated.SearchEnrollmentCandidatesRequestObject) (generated.SearchEnrollmentCandidatesResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	limit := valueOr(request.Params.Limit, maxCandidatePageSize)
	offset := valueOr(request.Params.Offset, 0)
	query := valueOr(request.Params.Q, "")
	candidates, total, err := h.service.SearchEnrollmentCandidates(ctx, actorID, request.CourseId, query, limit, offset)
	if err != nil {
		return nil, err
	}
	items := make([]generated.UserCandidate, len(candidates))
	for i, c := range candidates {
		items[i] = generated.UserCandidate{
			Id:        c.ID,
			Username:  c.Username,
			FullName:  c.FullName,
			Email:     optionalString(c.Email),
			AvatarUrl: optionalString(c.AvatarURL),
		}
	}
	return generated.SearchEnrollmentCandidates200JSONResponse{
		Items: items, Total: total, Limit: limit, Offset: offset,
	}, nil
}

// ---- helpers ----

func caller(ctx context.Context) (uuid.UUID, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return uuid.Nil, fmt.Errorf("course: anonymous request: %w", apperr.ErrUnauthorized)
	}
	return userID, nil
}

// viewer is the caller of an operation that also serves anonymous requests.
func viewer(ctx context.Context) *uuid.UUID {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return nil
	}
	return &userID
}

func valueOr[T any](value *T, fallback T) T {
	if value == nil {
		return fallback
	}
	return *value
}

// optional unpacks a PATCH field: whether it was sent, and its value, which is
// nil for an explicit null.
func optional[T any](field string, value nullable.Nullable[T]) (*T, bool, error) {
	if !value.IsSpecified() {
		return nil, false, nil
	}
	if value.IsNull() {
		return nil, true, nil
	}
	set, err := value.Get()
	if err != nil {
		return nil, false, apperr.Invalid(field, "is invalid")
	}
	return &set, true, nil
}

func categoryResponse(c Category) generated.Category {
	return generated.Category{
		Id: c.ID, ParentId: c.ParentID, Name: c.Name, Slug: c.Slug, Description: c.Description,
		SortOrder: int(c.SortOrder), IsVisible: c.IsVisible, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

// courseResponse is the only conversion of a course: it never includes the key
// or raw storage key.
func courseResponse(c Course) generated.Course {
	tags := c.Tags
	if tags == nil {
		tags = []string{}
	}
	response := generated.Course{
		Id:                       c.ID,
		CategoryId:               c.CategoryID,
		Code:                     c.Code,
		IdNumber:                 c.IDNumber,
		Title:                    c.Title,
		ShortName:                c.ShortName,
		Summary:                  c.Summary,
		Status:                   generated.CourseStatus(c.Status),
		Visibility:               generated.CourseVisibility(c.Visibility),
		Visible:                  c.Visible,
		StartDate:                c.StartDate,
		EndDate:                  c.EndDate,
		ImageUrl:                 optionalString(ImageURL(c.ImageStorageKey)),
		CourseFormat:             generated.CourseFormat(c.CourseFormat),
		HiddenSections:           generated.CourseHiddenSections(c.HiddenSections),
		CourseLayout:             generated.CourseLayout(c.CourseLayout),
		ForceLanguage:            generated.CourseForceLanguage(c.ForceLanguage),
		AnnouncementsCount:       int(c.AnnouncementsCount),
		ShowGrades:               c.ShowGrades,
		ShowActivityDates:        c.ShowActivityDates,
		MaxUploadBytes:           c.MaxUploadBytes,
		CompletionEnabled:        c.CompletionEnabled,
		ShowCompletionConditions: c.ShowCompletionConditions,
		GroupMode:                generated.CourseGroupMode(c.GroupMode),
		ForceGroupMode:           c.ForceGroupMode,
		Tags:                     tags,
		SelfEnrolEnabled:         c.SelfEnrolEnabled,
		HasEnrollmentKey:         c.EnrollmentKey != nil,
		CreatedBy:                c.CreatedBy,
		CreatedAt:                c.CreatedAt,
		UpdatedAt:                c.UpdatedAt,
	}
	if c.MaxStudents != nil {
		limit := int(*c.MaxStudents)
		response.MaxStudents = &limit
	}
	return response
}

func courseResponses(courses []Course) []generated.Course {
	items := make([]generated.Course, len(courses))
	for i, course := range courses {
		items[i] = courseResponse(course)
	}
	return items
}

func courseDetail(course Course, sections []Section) generated.CourseDetail {
	c := courseResponse(course)
	return generated.CourseDetail{
		Id:                       c.Id,
		CategoryId:               c.CategoryId,
		Code:                     c.Code,
		IdNumber:                 c.IdNumber,
		Title:                    c.Title,
		ShortName:                c.ShortName,
		Summary:                  c.Summary,
		Status:                   c.Status,
		Visibility:               c.Visibility,
		Visible:                  c.Visible,
		StartDate:                c.StartDate,
		EndDate:                  c.EndDate,
		ImageUrl:                 c.ImageUrl,
		CourseFormat:             c.CourseFormat,
		HiddenSections:           c.HiddenSections,
		CourseLayout:             c.CourseLayout,
		ForceLanguage:            c.ForceLanguage,
		AnnouncementsCount:       c.AnnouncementsCount,
		ShowGrades:               c.ShowGrades,
		ShowActivityDates:        c.ShowActivityDates,
		MaxUploadBytes:           c.MaxUploadBytes,
		CompletionEnabled:        c.CompletionEnabled,
		ShowCompletionConditions: c.ShowCompletionConditions,
		GroupMode:                c.GroupMode,
		ForceGroupMode:           c.ForceGroupMode,
		Tags:                     c.Tags,
		SelfEnrolEnabled:         c.SelfEnrolEnabled,
		HasEnrollmentKey:         c.HasEnrollmentKey,
		MaxStudents:              c.MaxStudents,
		CreatedBy:                c.CreatedBy,
		CreatedAt:                c.CreatedAt,
		UpdatedAt:                c.UpdatedAt,
		Sections:                 sectionResponses(sections),
	}
}

func sectionResponse(s Section) generated.Section {
	return generated.Section{
		Id: s.ID, CourseId: s.CourseID, Title: s.Title, Summary: s.Summary, Position: int(s.Position),
		IsVisible: s.IsVisible, CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
}

func sectionResponses(sections []Section) []generated.Section {
	items := make([]generated.Section, len(sections))
	for i, section := range sections {
		items[i] = sectionResponse(section)
	}
	return items
}

func enrollmentResponse(e EnrollmentDetail) generated.Enrollment {
	response := generated.Enrollment{
		Id: e.ID, CourseId: e.CourseID, UserId: e.UserID,
		RoleSlug: generated.CourseRole(e.RoleSlug), Status: generated.EnrollmentStatus(e.Status),
		EnrolMethod: generated.EnrolMethod(e.EnrolMethod), CohortSyncId: e.CohortSyncID,
		EnrolledBy: e.EnrolledBy, CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
	}
	if e.User != nil {
		response.User = &generated.Participant{
			Id: e.User.ID, Username: e.User.Username, FullName: e.User.FullName,
			Email: optionalString(e.User.Email), AvatarUrl: optionalString(e.User.AvatarURL),
		}
	}
	return response
}

func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
