package cohort

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

// Handler implements the cohort and course-cohort-sync operations of
// generated.StrictServerInterface.
type Handler struct {
	service *Service
}

// NewHandler creates a Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// ListCohorts implements generated.StrictServerInterface.
func (h *Handler) ListCohorts(ctx context.Context, request generated.ListCohortsRequestObject) (generated.ListCohortsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	params := request.Params
	filter := ListFilter{
		CategoryID:    params.CategoryId,
		CourseID:      params.CourseId,
		IncludeHidden: valueOr(params.IncludeHidden, false),
		Search:        valueOr(params.Q, ""),
		Limit:         valueOr(params.Limit, defaultPageSize),
		Offset:        valueOr(params.Offset, 0),
	}
	if params.Scope != nil {
		filter.Scope = string(*params.Scope)
	}
	cohorts, total, err := h.service.ListCohorts(ctx, actorID, filter)
	if err != nil {
		return nil, err
	}
	items := make([]generated.Cohort, len(cohorts))
	for i, c := range cohorts {
		items[i] = cohortResponse(c)
	}
	return generated.ListCohorts200JSONResponse{
		Items: items, Total: total, Limit: filter.Limit, Offset: filter.Offset,
	}, nil
}

// CreateCohort implements generated.StrictServerInterface.
func (h *Handler) CreateCohort(ctx context.Context, request generated.CreateCohortRequestObject) (generated.CreateCohortResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	created, err := h.service.CreateCohort(ctx, actorID, NewCohort{
		Name:        body.Name,
		IDNumber:    body.IdNumber,
		Description: valueOr(body.Description, ""),
		Scope:       string(body.Scope),
		CategoryID:  body.CategoryId,
		Visible:     valueOr(body.Visible, true),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateCohort201JSONResponse(cohortResponse(created)), nil
}

// GetCohort implements generated.StrictServerInterface.
func (h *Handler) GetCohort(ctx context.Context, request generated.GetCohortRequestObject) (generated.GetCohortResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	c, err := h.service.GetCohort(ctx, actorID, request.Id)
	if err != nil {
		return nil, err
	}
	return generated.GetCohort200JSONResponse(cohortResponse(c)), nil
}

// UpdateCohort implements generated.StrictServerInterface.
func (h *Handler) UpdateCohort(ctx context.Context, request generated.UpdateCohortRequestObject) (generated.UpdateCohortResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	changes := CohortChanges{
		Name:        body.Name,
		Description: body.Description,
		Visible:     body.Visible,
	}
	if body.Scope != nil {
		scope := string(*body.Scope)
		changes.Scope = &scope
	}
	var parseErr error
	if changes.IDNumber, changes.SetIDNumber, parseErr = optionalNullable("id_number", body.IdNumber); parseErr != nil {
		return nil, parseErr
	}
	if changes.CategoryID, changes.SetCategoryID, parseErr = optionalNullable("category_id", body.CategoryId); parseErr != nil {
		return nil, parseErr
	}
	updated, err := h.service.UpdateCohort(ctx, actorID, request.Id, changes)
	if err != nil {
		return nil, err
	}
	return generated.UpdateCohort200JSONResponse(cohortResponse(updated)), nil
}

// DeleteCohort implements generated.StrictServerInterface.
func (h *Handler) DeleteCohort(ctx context.Context, request generated.DeleteCohortRequestObject) (generated.DeleteCohortResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.service.DeleteCohort(ctx, actorID, request.Id); err != nil {
		return nil, err
	}
	return generated.DeleteCohort204Response{}, nil
}

// ListCohortMembers implements generated.StrictServerInterface.
func (h *Handler) ListCohortMembers(ctx context.Context, request generated.ListCohortMembersRequestObject) (generated.ListCohortMembersResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	limit := valueOr(request.Params.Limit, defaultPageSize)
	offset := valueOr(request.Params.Offset, 0)
	query := valueOr(request.Params.Q, "")
	members, total, err := h.service.ListMembers(ctx, actorID, request.Id, query, limit, offset)
	if err != nil {
		return nil, err
	}
	items := make([]generated.CohortMember, len(members))
	for i, m := range members {
		items[i] = generated.CohortMember{
			UserId:    m.UserID,
			Username:  m.Username,
			FullName:  m.FullName,
			Email:     optionalString(m.Email),
			AvatarUrl: optionalString(m.AvatarURL),
			IsActive:  m.IsActive,
			AddedAt:   m.AddedAt,
		}
	}
	return generated.ListCohortMembers200JSONResponse{
		Items: items, Total: total, Limit: limit, Offset: offset,
	}, nil
}

// AddCohortMembers implements generated.StrictServerInterface.
func (h *Handler) AddCohortMembers(ctx context.Context, request generated.AddCohortMembersRequestObject) (generated.AddCohortMembersResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	res, err := h.service.AddMembers(ctx, actorID, request.Id, request.Body.UserIds)
	if err != nil {
		return nil, err
	}
	return generated.AddCohortMembers200JSONResponse{
		AddedCount:         res.AddedCount,
		AlreadyMemberCount: res.AlreadyMemberCount,
		AddedUserIds:       res.AddedUserIDs,
	}, nil
}

// RemoveCohortMembers implements generated.StrictServerInterface.
func (h *Handler) RemoveCohortMembers(ctx context.Context, request generated.RemoveCohortMembersRequestObject) (generated.RemoveCohortMembersResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	res, err := h.service.RemoveMembers(ctx, actorID, request.Id, request.Body.UserIds)
	if err != nil {
		return nil, err
	}
	return generated.RemoveCohortMembers200JSONResponse{
		RemovedCount:   res.RemovedCount,
		RemovedUserIds: res.RemovedUserIDs,
	}, nil
}

// RemoveCohortMember implements generated.StrictServerInterface.
func (h *Handler) RemoveCohortMember(ctx context.Context, request generated.RemoveCohortMemberRequestObject) (generated.RemoveCohortMemberResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.service.RemoveMember(ctx, actorID, request.Id, request.UserId); err != nil {
		return nil, err
	}
	return generated.RemoveCohortMember204Response{}, nil
}

// SearchCohortCandidates implements generated.StrictServerInterface.
func (h *Handler) SearchCohortCandidates(ctx context.Context, request generated.SearchCohortCandidatesRequestObject) (generated.SearchCohortCandidatesResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	limit := valueOr(request.Params.Limit, maxCandidatePageSize)
	offset := valueOr(request.Params.Offset, 0)
	query := valueOr(request.Params.Q, "")
	candidates, total, err := h.service.SearchCandidates(ctx, actorID, request.Id, query, limit, offset)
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
	return generated.SearchCohortCandidates200JSONResponse{
		Items: items, Total: total, Limit: limit, Offset: offset,
	}, nil
}

// ListCourseCohortSyncs implements generated.StrictServerInterface.
func (h *Handler) ListCourseCohortSyncs(ctx context.Context, request generated.ListCourseCohortSyncsRequestObject) (generated.ListCourseCohortSyncsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	syncs, err := h.service.ListCourseCohortSyncs(ctx, actorID, request.CourseId)
	if err != nil {
		return nil, err
	}
	items := make([]generated.CourseCohortSync, len(syncs))
	for i, link := range syncs {
		items[i] = courseCohortSyncResponse(link)
	}
	return generated.ListCourseCohortSyncs200JSONResponse{Items: items}, nil
}

// CreateCourseCohortSync implements generated.StrictServerInterface.
func (h *Handler) CreateCourseCohortSync(ctx context.Context, request generated.CreateCourseCohortSyncRequestObject) (generated.CreateCourseCohortSyncResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	roleSlug := ""
	if request.Body.RoleSlug != nil {
		roleSlug = string(*request.Body.RoleSlug)
	}
	created, err := h.service.CreateCourseCohortSync(ctx, actorID, request.CourseId, request.Body.CohortId, roleSlug)
	if err != nil {
		return nil, err
	}
	return generated.CreateCourseCohortSync201JSONResponse(courseCohortSyncResponse(created)), nil
}

// DeleteCourseCohortSync implements generated.StrictServerInterface.
func (h *Handler) DeleteCourseCohortSync(ctx context.Context, request generated.DeleteCourseCohortSyncRequestObject) (generated.DeleteCourseCohortSyncResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.service.DeleteCourseCohortSync(ctx, actorID, request.CourseId, request.SyncId); err != nil {
		return nil, err
	}
	return generated.DeleteCourseCohortSync204Response{}, nil
}

func caller(ctx context.Context) (uuid.UUID, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return uuid.Nil, fmt.Errorf("cohort: anonymous request: %w", apperr.ErrUnauthorized)
	}
	return userID, nil
}

func valueOr[T any](value *T, fallback T) T {
	if value == nil {
		return fallback
	}
	return *value
}

func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func optionalNullable[T any](field string, value nullable.Nullable[T]) (*T, bool, error) {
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

func cohortResponse(c Cohort) generated.Cohort {
	return generated.Cohort{
		Id:          c.ID,
		Name:        c.Name,
		IdNumber:    c.IDNumber,
		Description: c.Description,
		Scope:       generated.CohortScope(c.Scope),
		CategoryId:  c.CategoryID,
		Visible:     c.Visible,
		MemberCount: c.MemberCount,
		CreatedBy:   c.CreatedBy,
		CreatedAt:   c.CreatedAt,
		UpdatedAt:   c.UpdatedAt,
	}
}

func courseCohortSyncResponse(s CourseCohortSync) generated.CourseCohortSync {
	return generated.CourseCohortSync{
		Id:               s.ID,
		CourseId:         s.CourseID,
		CohortId:         s.CohortID,
		CohortName:       s.CohortName,
		CohortIdNumber:   s.CohortIDNumber,
		CohortScope:      generated.CohortScope(s.CohortScope),
		CohortCategoryId: s.CohortCategoryID,
		MemberCount:      s.MemberCount,
		RoleSlug:         generated.CourseRole(s.RoleSlug),
		CreatedBy:        s.CreatedBy,
		CreatedAt:        s.CreatedAt,
	}
}
