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
		// Keeps the code of an account that may no longer sign in.
		problem := httpserver.ProblemFor(err)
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
	u := userResponse(profile.User)
	var preferredLanguage *generated.SiteLocale
	if profile.Details.PreferredLanguage != "" {
		locale := profile.Details.PreferredLanguage
		preferredLanguage = &locale
	}
	return generated.GetMe200JSONResponse{
		Id: u.Id, Email: u.Email, Username: u.Username, FirstName: u.FirstName, LastName: u.LastName,
		FullName: u.FullName, AuthMethod: u.AuthMethod, Suspended: u.Suspended, IsActive: u.IsActive,
		ForcePasswordChange: u.ForcePasswordChange, EmailVisibility: u.EmailVisibility,
		EmailVerified: u.EmailVerified, ApprovalStatus: u.ApprovalStatus, RejectionReason: u.RejectionReason,
		AvatarUrl: u.AvatarUrl, AvatarDescription: u.AvatarDescription,
		CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
		Roles: assignmentsResponse(profile.Roles), Capabilities: append([]string{}, profile.Capabilities...),
		PreferredLanguage: preferredLanguage,
	}, nil
}

// ListUsers implements generated.StrictServerInterface.
func (h *Handler) ListUsers(ctx context.Context, request generated.ListUsersRequestObject) (generated.ListUsersResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	params := request.Params
	query := UserQuery{
		Search: deref(params.Search), ApprovalStatus: string(deref(params.ApprovalStatus)),
		Limit: defaultPageSize, Offset: deref(params.Offset),
	}
	if params.Limit != nil {
		query.Limit = *params.Limit
	}
	page, err := h.service.ListUsers(ctx, actorID, query)
	if err != nil {
		return nil, err
	}
	items := make([]generated.User, len(page.Users))
	for i, user := range page.Users {
		items[i] = userResponse(user)
	}
	return generated.ListUsers200JSONResponse{
		Items: items, Total: page.Total, Limit: query.Limit, Offset: query.Offset,
		PendingApprovalCount: page.PendingApprovals,
	}, nil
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
	body := request.Body
	profileChanges := ProfileChanges{
		City: body.City, Country: body.Country, Timezone: body.Timezone,
		PreferredLanguage: localeOf(body.PreferredLanguage), Description: body.Description,
		FirstNamePhonetic: body.FirstNamePhonetic, LastNamePhonetic: body.LastNamePhonetic,
		MiddleName: body.MiddleName, AlternateName: body.AlternateName, IDNumber: body.IdNumber,
		Institution: body.Institution, Department: body.Department, Phone: body.Phone,
		MobilePhone: body.MobilePhone, Address: body.Address,
	}
	created, err := h.service.CreateUser(ctx, actorID, NewUser{
		Email: body.Email, Username: body.Username, FirstName: body.FirstName, LastName: body.LastName,
		Password: deref(body.Password), GeneratePassword: isSet(body.GeneratePassword),
		NotifyUser: isSet(body.NotifyUser),
		NotifyUser:          isSet(body.NotifyUser),
		AuthMethod:          string(deref(body.AuthMethod)), Suspended: isSet(body.Suspended),
		ForcePasswordChange: isSet(body.ForcePasswordChange),
		EmailVisibility:     string(deref(body.EmailVisibility)), AvatarDescription: deref(body.AvatarDescription),
		Profile: profileChanges, Interests: deref(body.Interests), RoleSlug: deref(body.RoleSlug),
	})
	if err != nil {
		return nil, err
	}
	d := userDetail(created.Profile)
	return generated.CreateUser201JSONResponse{
		Id: d.Id, Email: d.Email, Username: d.Username, FirstName: d.FirstName, LastName: d.LastName,
		FullName: d.FullName, AuthMethod: d.AuthMethod, Suspended: d.Suspended, IsActive: d.IsActive,
		ForcePasswordChange: d.ForcePasswordChange, EmailVisibility: d.EmailVisibility,
		EmailVerified: d.EmailVerified, ApprovalStatus: d.ApprovalStatus, RejectionReason: d.RejectionReason,
		AvatarUrl: d.AvatarUrl, AvatarDescription: d.AvatarDescription,
		CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt, Roles: d.Roles, Profile: d.Profile,
		GeneratedPassword: optional(created.GeneratedPassword),
		EmailNotified:     created.EmailNotified,
	}, nil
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
	body := request.Body
	profile, err := h.service.UpdateUser(ctx, actorID, request.Id, UserChanges{
		Email: body.Email, FirstName: body.FirstName, LastName: body.LastName,
		AuthMethod: (*string)(body.AuthMethod), Suspended: body.Suspended,
		ForcePasswordChange: body.ForcePasswordChange, EmailVisibility: (*string)(body.EmailVisibility),
		Password: body.Password, AvatarDescription: body.AvatarDescription,
		Profile: ProfileChanges{
			City: body.City, Country: body.Country, Timezone: body.Timezone,
			PreferredLanguage: localeOf(body.PreferredLanguage), Description: body.Description,
			FirstNamePhonetic: body.FirstNamePhonetic, LastNamePhonetic: body.LastNamePhonetic,
			MiddleName: body.MiddleName, AlternateName: body.AlternateName, IDNumber: body.IdNumber,
			Institution: body.Institution, Department: body.Department, Phone: body.Phone,
			MobilePhone: body.MobilePhone, Address: body.Address,
		},
		Interests: body.Interests,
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

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func isSet(b *bool) bool { return b != nil && *b }

// optional leaves an empty string out of a response.
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func localeOf(l *generated.SiteLocale) *string {
	if l == nil {
		return nil
	}
	value := *l
	return &value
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
		Id: user.ID, Email: user.Email, Username: user.Username,
		FirstName: user.FirstName, LastName: user.LastName, FullName: user.FullName,
		AuthMethod: generated.AuthMethod(user.AuthMethod), Suspended: user.Suspended, IsActive: user.IsActive(),
		ForcePasswordChange: user.ForcePasswordChange, EmailVisibility: generated.EmailVisibility(user.EmailVisibility),
		EmailVerified: user.EmailVerified(), ApprovalStatus: generated.ApprovalStatus(user.ApprovalStatus),
		RejectionReason: optional(user.RejectionReason),
		AvatarUrl:       optional(AvatarURL(user.AvatarKey)), AvatarDescription: optional(user.AvatarDescription),
		CreatedAt: user.CreatedAt, UpdatedAt: user.UpdatedAt,
	}
}

func profileResponse(profile Profile) generated.UserProfile {
	p := profile.Details
	interests := profile.Interests
	if interests == nil {
		interests = []string{}
	}
	return generated.UserProfile{
		City: p.City, Country: p.Country, Timezone: p.Timezone,
		PreferredLanguage: p.PreferredLanguage, Description: p.Description,
		FirstNamePhonetic: p.FirstNamePhonetic, LastNamePhonetic: p.LastNamePhonetic,
		MiddleName: p.MiddleName, AlternateName: p.AlternateName, IdNumber: p.IDNumber,
		Institution: p.Institution, Department: p.Department, Phone: p.Phone,
		MobilePhone: p.MobilePhone, Address: p.Address, Interests: interests,
	}
}

func userDetail(profile Profile) generated.UserDetail {
	u := userResponse(profile.User)
	return generated.UserDetail{
		Id: u.Id, Email: u.Email, Username: u.Username, FirstName: u.FirstName, LastName: u.LastName,
		FullName: u.FullName, AuthMethod: u.AuthMethod, Suspended: u.Suspended, IsActive: u.IsActive,
		ForcePasswordChange: u.ForcePasswordChange, EmailVisibility: u.EmailVisibility,
		EmailVerified: u.EmailVerified, ApprovalStatus: u.ApprovalStatus, RejectionReason: u.RejectionReason,
		AvatarUrl: u.AvatarUrl, AvatarDescription: u.AvatarDescription,
		CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
		Roles: assignmentsResponse(profile.Roles), Profile: profileResponse(profile),
	}
}

func assignmentsResponse(assignments []RoleAssignment) []generated.RoleAssignment {
	roles := make([]generated.RoleAssignment, len(assignments))
	for i, assignment := range assignments {
		roles[i] = assignmentResponse(assignment)
	}
	return roles
}

func assignmentResponse(a RoleAssignment) generated.RoleAssignment {
	return generated.RoleAssignment{
		Id: a.ID, RoleId: a.RoleID, RoleSlug: a.RoleSlug, RoleName: a.RoleName,
		ContextType: generated.ContextType(a.ContextType), ContextId: a.ContextID, CreatedAt: a.CreatedAt,
	}
}
