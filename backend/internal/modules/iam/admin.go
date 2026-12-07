package iam

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// Capabilities checked by this module, seeded by migration 00002.
const (
	CapUserRead   = "user:read"
	CapUserManage = "user:manage"
	CapRoleAssign = "role:assign"
)

// RoleSystemAdmin is the slug of the seeded administrator role.
const RoleSystemAdmin = "system_admin"

const maxPageSize = 100

// NewUser is the input of CreateUser.
type NewUser struct {
	Email    string
	Username string
	FullName string
	Password string
	// RoleSlug, if set, is assigned in the system context.
	RoleSlug string
}

// UserChanges is the input of UpdateUser; nil fields are left unchanged.
type UserChanges struct {
	Email    *string
	FullName *string
	IsActive *bool
	Password *string
}

func (s *Service) require(ctx context.Context, actorID uuid.UUID, capability string) error {
	return s.authorizer.Require(ctx, actorID, capability, rbac.ContextSystem, nil)
}

// ListUsers returns one page of users and the total number of matches.
func (s *Service) ListUsers(ctx context.Context, actorID uuid.UUID, search string, limit, offset int) ([]User, int64, error) {
	if err := s.require(ctx, actorID, CapUserRead); err != nil {
		return nil, 0, fmt.Errorf("iam.ListUsers: %w", err)
	}
	if limit < 1 || limit > maxPageSize {
		return nil, 0, apperr.Invalid("limit", "must be between 1 and 100")
	}
	if offset < 0 || offset > math.MaxInt32 {
		return nil, 0, apperr.Invalid("offset", "is out of range")
	}
	pattern := ""
	if search = strings.TrimSpace(search); search != "" {
		if !validText(search) {
			return nil, 0, apperr.Invalid("search", "contains invalid characters")
		}
		pattern = "%" + likeEscaper.Replace(search) + "%"
	}
	users, total, err := s.store.ListUsers(ctx, pattern, int32(limit), int32(offset)) // #nosec G115 -- ranges checked above
	if err != nil {
		return nil, 0, fmt.Errorf("iam.ListUsers: %w", err)
	}
	return users, total, nil
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// GetUser returns a user with their role assignments.
func (s *Service) GetUser(ctx context.Context, actorID, userID uuid.UUID) (Profile, error) {
	if err := s.require(ctx, actorID, CapUserRead); err != nil {
		return Profile{}, fmt.Errorf("iam.GetUser: %w", err)
	}
	user, err := s.store.GetUser(ctx, userID)
	if err != nil {
		return Profile{}, fmt.Errorf("iam.GetUser: %w", err)
	}
	roles, err := s.store.ListRoleAssignments(ctx, userID)
	if err != nil {
		return Profile{}, fmt.Errorf("iam.GetUser: %w", err)
	}
	return Profile{User: user, Roles: roles}, nil
}

// CreateUser creates an account, optionally with a system role.
func (s *Service) CreateUser(ctx context.Context, actorID uuid.UUID, input NewUser) (Profile, error) {
	if err := s.require(ctx, actorID, CapUserManage); err != nil {
		return Profile{}, fmt.Errorf("iam.CreateUser: %w", err)
	}
	if input.RoleSlug != "" {
		if err := s.require(ctx, actorID, CapRoleAssign); err != nil {
			return Profile{}, fmt.Errorf("iam.CreateUser: %w", err)
		}
	}
	profile, err := s.createUser(ctx, &actorID, input)
	if err != nil {
		return Profile{}, fmt.Errorf("iam.CreateUser: %w", err)
	}
	return profile, nil
}

// createUser performs no permission checks; callers must.
func (s *Service) createUser(ctx context.Context, actorID *uuid.UUID, input NewUser) (Profile, error) {
	input, err := normalizeNewUser(input)
	if err != nil {
		return Profile{}, err
	}
	hash, err := HashPassword(ctx, input.Password)
	if err != nil {
		return Profile{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Profile{}, err
	}

	profile := Profile{Roles: []RoleAssignment{}}
	err = s.store.InTx(ctx, func(q Querier) (err error) {
		profile.User, err = q.CreateUser(ctx, User{
			ID: id, Email: input.Email, Username: input.Username, FullName: input.FullName,
			PasswordHash: hash, IsActive: true,
		})
		if err != nil || input.RoleSlug == "" {
			return err
		}
		assignment, err := assign(ctx, q, id, input.RoleSlug, rbac.ContextSystem, nil)
		if err != nil {
			return err
		}
		profile.Roles = append(profile.Roles, assignment)
		return nil
	})
	if err != nil {
		return Profile{}, err
	}

	s.publish(ctx, UserCreated{
		UserID: id, Email: profile.User.Email, Username: profile.User.Username,
		ActorID: actorID, OccurredAt: s.now().UTC(),
	})
	for _, assignment := range profile.Roles {
		s.invalidate(ctx, id)
		s.publish(ctx, RoleAssigned{s.roleChange(assignment, actorID)})
	}
	return profile, nil
}

// UpdateUser changes an account. A new password or deactivation ends all of the
// user's sessions.
func (s *Service) UpdateUser(ctx context.Context, actorID, userID uuid.UUID, changes UserChanges) (Profile, error) {
	if err := s.require(ctx, actorID, CapUserManage); err != nil {
		return Profile{}, fmt.Errorf("iam.UpdateUser: %w", err)
	}
	deactivating := changes.IsActive != nil && !*changes.IsActive
	if deactivating && actorID == userID {
		return Profile{}, fmt.Errorf("iam.UpdateUser: cannot deactivate yourself: %w", apperr.ErrConflict)
	}

	var email, fullName, hash string
	var err error
	if changes.Email != nil {
		if email, err = normalizeEmail(*changes.Email); err != nil {
			return Profile{}, err
		}
	}
	if changes.FullName != nil {
		if fullName, err = normalizeFullName(*changes.FullName); err != nil {
			return Profile{}, err
		}
	}
	if changes.Password != nil {
		if err = validatePassword(*changes.Password); err != nil {
			return Profile{}, err
		}
		if hash, err = HashPassword(ctx, *changes.Password); err != nil {
			return Profile{}, fmt.Errorf("iam.UpdateUser: %w", err)
		}
	}

	var updated User
	var activeChanged bool
	err = s.store.InTx(ctx, func(q Querier) error {
		user, lockErr := q.LockUser(ctx, userID)
		if lockErr != nil {
			return lockErr
		}
		if changes.Email != nil {
			user.Email = email
		}
		if changes.FullName != nil {
			user.FullName = fullName
		}
		if changes.Password != nil {
			user.PasswordHash = hash
		}
		if changes.IsActive != nil {
			activeChanged = user.IsActive != *changes.IsActive
			user.IsActive = *changes.IsActive
		}
		saved, saveErr := q.UpdateUser(ctx, user)
		if saveErr != nil {
			return saveErr
		}
		updated = saved
		if changes.Password != nil || deactivating {
			return q.RevokeUserTokens(ctx, userID)
		}
		return nil
	})
	if err != nil {
		return Profile{}, fmt.Errorf("iam.UpdateUser: %w", err)
	}
	if activeChanged {
		s.invalidate(ctx, userID)
	}

	roles, err := s.store.ListRoleAssignments(ctx, userID)
	if err != nil {
		return Profile{}, fmt.Errorf("iam.UpdateUser: %w", err)
	}
	return Profile{User: updated, Roles: roles}, nil
}

// DeleteUser soft deletes an account and ends its sessions.
func (s *Service) DeleteUser(ctx context.Context, actorID, userID uuid.UUID) error {
	if err := s.require(ctx, actorID, CapUserManage); err != nil {
		return fmt.Errorf("iam.DeleteUser: %w", err)
	}
	if actorID == userID {
		return fmt.Errorf("iam.DeleteUser: cannot delete yourself: %w", apperr.ErrConflict)
	}
	err := s.store.InTx(ctx, func(q Querier) error {
		if err := q.SoftDeleteUser(ctx, userID); err != nil {
			return err
		}
		return q.RevokeUserTokens(ctx, userID)
	})
	if err != nil {
		return fmt.Errorf("iam.DeleteUser: %w", err)
	}
	s.invalidate(ctx, userID)
	return nil
}

// ListRoles returns all roles to callers who may read users or assign roles.
func (s *Service) ListRoles(ctx context.Context, actorID uuid.UUID) ([]Role, error) {
	err := s.require(ctx, actorID, CapUserRead)
	if errors.Is(err, apperr.ErrForbidden) {
		err = s.require(ctx, actorID, CapRoleAssign)
	}
	if err != nil {
		return nil, fmt.Errorf("iam.ListRoles: %w", err)
	}
	roles, err := s.store.ListRoles(ctx)
	if err != nil {
		return nil, fmt.Errorf("iam.ListRoles: %w", err)
	}
	return roles, nil
}

// AssignRole grants a role in a context. The caller needs role:assign there.
func (s *Service) AssignRole(ctx context.Context, actorID, userID uuid.UUID, roleSlug string,
	contextType rbac.ContextType, contextID *uuid.UUID,
) (RoleAssignment, error) {
	if _, err := rbac.NewContextRef(contextType, contextID); err != nil {
		return RoleAssignment{}, fmt.Errorf("iam.AssignRole: %w", err)
	}
	if err := s.authorizer.Require(ctx, actorID, CapRoleAssign, contextType, contextID); err != nil {
		return RoleAssignment{}, fmt.Errorf("iam.AssignRole: %w", err)
	}

	var assignment RoleAssignment
	err := s.store.InTx(ctx, func(q Querier) error {
		// Rejects deleted users, whose rows still satisfy the foreign key.
		if _, err := q.LockUser(ctx, userID); err != nil {
			return err
		}
		var err error
		assignment, err = assign(ctx, q, userID, roleSlug, contextType, contextID)
		return err
	})
	if err != nil {
		return RoleAssignment{}, fmt.Errorf("iam.AssignRole: %w", err)
	}
	s.invalidate(ctx, userID)
	s.publish(ctx, RoleAssigned{s.roleChange(assignment, &actorID)})
	return assignment, nil
}

func assign(ctx context.Context, q Querier, userID uuid.UUID, roleSlug string,
	contextType rbac.ContextType, contextID *uuid.UUID,
) (RoleAssignment, error) {
	if !validText(roleSlug) {
		return RoleAssignment{}, apperr.Invalid("role_slug", "unknown role")
	}
	role, err := q.GetRoleBySlug(ctx, roleSlug)
	if errors.Is(err, apperr.ErrNotFound) {
		return RoleAssignment{}, apperr.Invalid("role_slug", "unknown role")
	}
	if err != nil {
		return RoleAssignment{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return RoleAssignment{}, err
	}
	return q.CreateRoleAssignment(ctx, RoleAssignment{
		ID: id, UserID: userID, RoleID: role.ID, RoleSlug: role.Slug, RoleName: role.Name,
		ContextType: contextType, ContextID: contextID,
	})
}

// RevokeRole removes a role assignment of a user. The caller needs role:assign
// in the context of the assignment.
func (s *Service) RevokeRole(ctx context.Context, actorID, userID, assignmentID uuid.UUID) error {
	assignment, err := s.store.GetRoleAssignment(ctx, assignmentID)
	if err == nil && assignment.UserID != userID {
		err = apperr.ErrNotFound
	}
	if errors.Is(err, apperr.ErrNotFound) {
		// Only role administrators may learn that it does not exist.
		if permErr := s.require(ctx, actorID, CapRoleAssign); permErr != nil {
			return fmt.Errorf("iam.RevokeRole: %w", permErr)
		}
	}
	if err != nil {
		return fmt.Errorf("iam.RevokeRole: %w", err)
	}
	if err := s.authorizer.Require(ctx, actorID, CapRoleAssign, assignment.ContextType, assignment.ContextID); err != nil {
		return fmt.Errorf("iam.RevokeRole: %w", err)
	}
	if err := s.store.DeleteRoleAssignment(ctx, assignmentID); err != nil {
		return fmt.Errorf("iam.RevokeRole: %w", err)
	}
	s.invalidate(ctx, userID)
	s.publish(ctx, RoleRevoked{s.roleChange(assignment, &actorID)})
	return nil
}

func (s *Service) roleChange(a RoleAssignment, actorID *uuid.UUID) RoleChange {
	return RoleChange{
		AssignmentID: a.ID, UserID: a.UserID, RoleID: a.RoleID, RoleSlug: a.RoleSlug,
		ContextType: a.ContextType, ContextID: a.ContextID, ActorID: actorID, OccurredAt: s.now().UTC(),
	}
}

// AdminResult reports what EnsureAdmin did.
type AdminResult struct {
	UserID      uuid.UUID
	Created     bool
	RoleGranted bool
	Active      bool
}

// EnsureAdmin makes sure a system administrator with this email exists. It never
// changes the password or state of an existing account. It performs no
// permission checks and is meant for operator tooling only.
func (s *Service) EnsureAdmin(ctx context.Context, input NewUser) (AdminResult, error) {
	input.RoleSlug = RoleSystemAdmin
	// Must be an email: the lookup below would also match a username, and this
	// would then promote an unrelated account.
	email, err := normalizeEmail(input.Email)
	if err != nil {
		return AdminResult{}, fmt.Errorf("iam.EnsureAdmin: %w", err)
	}
	user, err := s.store.GetUserByLogin(ctx, email)
	if errors.Is(err, apperr.ErrNotFound) {
		profile, createErr := s.createUser(ctx, nil, input)
		if createErr != nil {
			return AdminResult{}, fmt.Errorf("iam.EnsureAdmin: %w", createErr)
		}
		return AdminResult{UserID: profile.User.ID, Created: true, RoleGranted: true, Active: true}, nil
	}
	if err != nil {
		return AdminResult{}, fmt.Errorf("iam.EnsureAdmin: %w", err)
	}

	result := AdminResult{UserID: user.ID, Active: user.IsActive}
	roles, err := s.store.ListRoleAssignments(ctx, user.ID)
	if err != nil {
		return AdminResult{}, fmt.Errorf("iam.EnsureAdmin: %w", err)
	}
	if slices.ContainsFunc(roles, func(a RoleAssignment) bool {
		return a.RoleSlug == RoleSystemAdmin && a.ContextType == rbac.ContextSystem
	}) {
		return result, nil
	}
	assignment, err := assign(ctx, s.store, user.ID, RoleSystemAdmin, rbac.ContextSystem, nil)
	if err != nil {
		return AdminResult{}, fmt.Errorf("iam.EnsureAdmin: %w", err)
	}
	s.invalidate(ctx, user.ID)
	s.publish(ctx, RoleAssigned{s.roleChange(assignment, nil)})
	result.RoleGranted = true
	return result, nil
}
