package iam

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

const (
	refreshCookieName = "elgo_refresh_token"
	refreshCookiePath = "/api/v1/auth"
	defaultPageSize   = 20
)

// Handler implements the IAM operations of the strict server interface.
type Handler struct {
	service      *Service
	secureCookie bool
}

// NewHandler creates a Handler. secureCookie must be true in production.
func NewHandler(service *Service, secureCookie bool) *Handler {
	return &Handler{service: service, secureCookie: secureCookie}
}

// Login implements generated.StrictServerInterface.
func (h *Handler) Login(ctx context.Context, request generated.LoginRequestObject) (generated.LoginResponseObject, error) {
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	session, err := h.service.Login(ctx, request.Body.Login, request.Body.Password, clientInfo(ctx))
	if err != nil {
		return nil, err
	}
	cookie := h.sessionCookie(session)
	return generated.Login200JSONResponse{
		Body:    sessionResponse(session),
		Headers: generated.Login200ResponseHeaders{SetCookie: &cookie},
	}, nil
}

// RefreshSession implements generated.StrictServerInterface.
func (h *Handler) RefreshSession(ctx context.Context, request generated.RefreshSessionRequestObject) (generated.RefreshSessionResponseObject, error) {
	session, err := h.service.Refresh(ctx, deref(request.Params.ElgoRefreshToken), clientInfo(ctx))
	if errors.Is(err, apperr.ErrUnauthorized) {
		problem := httpserver.ProblemFor(apperr.ErrUnauthorized)
		cookie := h.clearedCookie()
		return generated.RefreshSession401ApplicationProblemPlusJSONResponse{
			Body:    generated.ProblemDetail{Code: problem.Code, Message: problem.Message},
			Headers: generated.RefreshSession401ResponseHeaders{SetCookie: &cookie},
		}, nil
	}
	if err != nil {
		return nil, err
	}
	cookie := h.sessionCookie(session)
	return generated.RefreshSession200JSONResponse{
		Body:    sessionResponse(session),
		Headers: generated.RefreshSession200ResponseHeaders{SetCookie: &cookie},
	}, nil
}

// Logout implements generated.StrictServerInterface.
func (h *Handler) Logout(ctx context.Context, request generated.LogoutRequestObject) (generated.LogoutResponseObject, error) {
	if err := h.service.Logout(ctx, deref(request.Params.ElgoRefreshToken)); err != nil {
		return nil, err
	}
	cookie := h.clearedCookie()
	return generated.Logout204Response{Headers: generated.Logout204ResponseHeaders{SetCookie: &cookie}}, nil
}

// GetMe implements generated.StrictServerInterface.
func (h *Handler) GetMe(ctx context.Context, _ generated.GetMeRequestObject) (generated.GetMeResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	profile, err := h.service.Me(ctx, userID)
	if err != nil {
		return nil, err
	}
	detail := userDetail(profile)
	return generated.GetMe200JSONResponse{
		Id: detail.Id, Email: detail.Email, Username: detail.Username, FullName: detail.FullName,
		IsActive: detail.IsActive, CreatedAt: detail.CreatedAt, UpdatedAt: detail.UpdatedAt,
		Roles: detail.Roles, Capabilities: append([]string{}, profile.Capabilities...),
	}, nil
}

// ListUsers implements generated.StrictServerInterface.
func (h *Handler) ListUsers(ctx context.Context, request generated.ListUsersRequestObject) (generated.ListUsersResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	limit, offset, search := defaultPageSize, 0, ""
	if request.Params.Limit != nil {
		limit = *request.Params.Limit
	}
	if request.Params.Offset != nil {
		offset = *request.Params.Offset
	}
	if request.Params.Search != nil {
		search = *request.Params.Search
	}
	users, total, err := h.service.ListUsers(ctx, actorID, search, limit, offset)
	if err != nil {
		return nil, err
	}
	items := make([]generated.User, len(users))
	for i, user := range users {
		items[i] = userResponse(user)
	}
	return generated.ListUsers200JSONResponse{Items: items, Total: total, Limit: limit, Offset: offset}, nil
}

// CreateUser implements generated.StrictServerInterface.
func (h *Handler) CreateUser(ctx context.Context, request generated.CreateUserRequestObject) (generated.CreateUserResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	profile, err := h.service.CreateUser(ctx, actorID, NewUser{
		Email: request.Body.Email, Username: request.Body.Username, FullName: request.Body.FullName,
		Password: request.Body.Password, RoleSlug: deref(request.Body.RoleSlug),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateUser201JSONResponse(userDetail(profile)), nil
}

// GetUser implements generated.StrictServerInterface.
func (h *Handler) GetUser(ctx context.Context, request generated.GetUserRequestObject) (generated.GetUserResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	profile, err := h.service.GetUser(ctx, actorID, request.Id)
	if err != nil {
		return nil, err
	}
	return generated.GetUser200JSONResponse(userDetail(profile)), nil
}

// UpdateUser implements generated.StrictServerInterface.
func (h *Handler) UpdateUser(ctx context.Context, request generated.UpdateUserRequestObject) (generated.UpdateUserResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	profile, err := h.service.UpdateUser(ctx, actorID, request.Id, UserChanges{
		Email: request.Body.Email, FullName: request.Body.FullName,
		IsActive: request.Body.IsActive, Password: request.Body.Password,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateUser200JSONResponse(userDetail(profile)), nil
}

// DeleteUser implements generated.StrictServerInterface.
func (h *Handler) DeleteUser(ctx context.Context, request generated.DeleteUserRequestObject) (generated.DeleteUserResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.service.DeleteUser(ctx, actorID, request.Id); err != nil {
		return nil, err
	}
	return generated.DeleteUser204Response{}, nil
}

// ListRoles implements generated.StrictServerInterface.
func (h *Handler) ListRoles(ctx context.Context, _ generated.ListRolesRequestObject) (generated.ListRolesResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	roles, err := h.service.ListRoles(ctx, actorID)
	if err != nil {
		return nil, err
	}
	items := make([]generated.Role, len(roles))
	for i, role := range roles {
		items[i] = generated.Role{
			Id: role.ID, Slug: role.Slug, Name: role.Name,
			Description: role.Description, IsSystem: role.IsSystem,
		}
	}
	return generated.ListRoles200JSONResponse{Items: items}, nil
}

// AssignRole implements generated.StrictServerInterface.
func (h *Handler) AssignRole(ctx context.Context, request generated.AssignRoleRequestObject) (generated.AssignRoleResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	contextType := rbac.ContextSystem
	if request.Body.ContextType != nil {
		contextType = rbac.ContextType(*request.Body.ContextType)
	}
	assignment, err := h.service.AssignRole(ctx, actorID, request.Id,
		request.Body.RoleSlug, contextType, request.Body.ContextId)
	if err != nil {
		return nil, err
	}
	return generated.AssignRole201JSONResponse(assignmentResponse(assignment)), nil
}

// RevokeRole implements generated.StrictServerInterface.
func (h *Handler) RevokeRole(ctx context.Context, request generated.RevokeRoleRequestObject) (generated.RevokeRoleResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.service.RevokeRole(ctx, actorID, request.Id, request.AssignmentId); err != nil {
		return nil, err
	}
	return generated.RevokeRole204Response{}, nil
}

func (h *Handler) sessionCookie(session Session) string {
	maxAge := int(session.RefreshExpiresAt.Sub(h.service.now()).Round(time.Second).Seconds())
	return h.cookie(session.RefreshToken, maxAge, session.RefreshExpiresAt)
}

func (h *Handler) clearedCookie() string {
	return h.cookie("", -1, time.Time{})
}

// cookie is the only place that builds the refresh token cookie.
func (h *Handler) cookie(value string, maxAge int, expires time.Time) string {
	cookie := http.Cookie{ //nolint:gosec // G124: Secure is off only outside production, which is plain HTTP
		Name: refreshCookieName, Value: value, Path: refreshCookiePath,
		MaxAge: maxAge, Expires: expires,
		HttpOnly: true, Secure: h.secureCookie, SameSite: http.SameSiteLaxMode,
	}
	return cookie.String()
}

func caller(ctx context.Context) (uuid.UUID, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return uuid.Nil, fmt.Errorf("iam: anonymous request: %w", apperr.ErrUnauthorized)
	}
	return userID, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func sessionResponse(session Session) generated.SessionResponse {
	return generated.SessionResponse{
		AccessToken: session.AccessToken,
		ExpiresIn:   int(session.ExpiresIn.Seconds()),
		User:        userResponse(session.User),
	}
}

func userResponse(user User) generated.User {
	return generated.User{
		Id: user.ID, Email: user.Email, Username: user.Username, FullName: user.FullName,
		IsActive: user.IsActive, CreatedAt: user.CreatedAt, UpdatedAt: user.UpdatedAt,
	}
}

func userDetail(profile Profile) generated.UserDetail {
	roles := make([]generated.RoleAssignment, len(profile.Roles))
	for i, assignment := range profile.Roles {
		roles[i] = assignmentResponse(assignment)
	}
	user := profile.User
	return generated.UserDetail{
		Id: user.ID, Email: user.Email, Username: user.Username, FullName: user.FullName,
		IsActive: user.IsActive, CreatedAt: user.CreatedAt, UpdatedAt: user.UpdatedAt, Roles: roles,
	}
}

func assignmentResponse(a RoleAssignment) generated.RoleAssignment {
	return generated.RoleAssignment{
		Id: a.ID, RoleId: a.RoleID, RoleSlug: a.RoleSlug, RoleName: a.RoleName,
		ContextType: generated.ContextType(a.ContextType), ContextId: a.ContextID, CreatedAt: a.CreatedAt,
	}
}
