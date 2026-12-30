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
	"github.com/librian1601/elgo-lms/backend/internal/platform/mailer"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// Capabilities checked by this module, seeded by migration 00002.
const (
	CapUserRead   = "user:read"
	CapUserManage = "user:manage"
	CapRoleAssign = "role:assign"
	// CapSystemManage changes the SMTP and registration settings.
	CapSystemManage = "system:manage"
)

// Slugs of seeded roles.
const (
	RoleSystemAdmin = "system_admin"
	// RoleStudent is assigned in the system context to those who register.
	RoleStudent = "student"
)

const maxPageSize = 100

var (
	errSystemAdminGrantForbidden = apperr.Forbidden("forbidden_role",
		"only a system administrator may assign the system_admin role")
	errDisableOwnLogin = apperr.Conflict("cannot_disable_own_login", "you cannot take away your own sign-in")
	// Without a password the user would be held at changing one they do not know.
	errForceNeedsPassword = apperr.Invalid("force_password_change",
		"needs a new password for an account managed by an external provider")
)

// NewUser is the input of CreateUser.
type NewUser struct {
	Email     string
	Username  string
	FirstName string
	LastName  string
	// LastNameOptional allows an empty last name, for an account named in one
	// field such as the installer's.
	LastNameOptional bool
	// Password is ignored with GeneratePassword, and may be empty for a nologin
	// or oauth2 account, which then gets a random one nobody knows.
	Password string
	// GeneratePassword makes a random password, returned once in CreatedUser,
	// and has it changed at the first sign-in.
	GeneratePassword bool
	// NotifyUser emails the generated temporary password when SMTP is enabled.
	NotifyUser bool
	// AuthMethod is manual when empty.
	AuthMethod          string
	Suspended           bool
	ForcePasswordChange bool
	// EmailVisibility is course_participants when empty.
	EmailVisibility   string
	AvatarDescription string
	// Profile changes DefaultProfile.
	Profile   ProfileChanges
	Interests []string
	// RoleSlug, if set, is assigned in the system context.
	RoleSlug string
}

// CreatedUser is the result of CreateUser.
type CreatedUser struct {
	Profile
	// GeneratedPassword is the password made for NewUser.GeneratePassword. It is
	// shown once, and neither stored nor logged.
	GeneratedPassword string
	// EmailNotified reports whether the credentials email was successfully
	// handed to the configured SMTP server.
	EmailNotified bool
}

// UserChanges is the input of UpdateUser; nil fields are left unchanged.
type UserChanges struct {
	Email               *string
	FirstName           *string
	LastName            *string
	AuthMethod          *string
	Suspended           *bool
	ForcePasswordChange *bool
	EmailVisibility     *string
	Password            *string
	AvatarDescription   *string
	Profile             ProfileChanges
	// Interests, if not nil, replace the user's interests.
	Interests *[]string
}

// ProfileChanges changes a UserProfile; nil fields are left unchanged.
type ProfileChanges struct {
	City              *string
	Country           *string
	Timezone          *string
	PreferredLanguage *string
	Description       *string
	FirstNamePhonetic *string
	LastNamePhonetic  *string
	MiddleName        *string
	AlternateName     *string
	IDNumber          *string
	Institution       *string
	Department        *string
	Phone             *string
	MobilePhone       *string
	Address           *string
}

type profileField struct {
	change **string
	value  *string
}

// pairs lists each change of c next to the field of p it changes.
func (c *ProfileChanges) pairs(p *UserProfile) []profileField {
	return []profileField{
		{&c.City, &p.City}, {&c.Country, &p.Country}, {&c.Timezone, &p.Timezone},
		{&c.PreferredLanguage, &p.PreferredLanguage}, {&c.Description, &p.Description},
		{&c.FirstNamePhonetic, &p.FirstNamePhonetic}, {&c.LastNamePhonetic, &p.LastNamePhonetic},
		{&c.MiddleName, &p.MiddleName}, {&c.AlternateName, &p.AlternateName},
		{&c.IDNumber, &p.IDNumber}, {&c.Institution, &p.Institution}, {&c.Department, &p.Department},
		{&c.Phone, &p.Phone}, {&c.MobilePhone, &p.MobilePhone}, {&c.Address, &p.Address},
	}
}

func (c ProfileChanges) applyTo(p UserProfile) UserProfile {
	for _, field := range c.pairs(&p) {
		if *field.change != nil {
			*field.value = **field.change
		}
	}
	return p
}

func (c ProfileChanges) isEmpty() bool {
	var p UserProfile
	for _, field := range c.pairs(&p) {
		if *field.change != nil {
			return false
		}
	}
	return true
}

// takeFrom replaces each change of c with p's value of that field.
func (c ProfileChanges) takeFrom(p UserProfile) ProfileChanges {
	for _, field := range c.pairs(&p) {
		if *field.change != nil {
			value := *field.value
			*field.change = &value
		}
	}
	return c
}

// normalize checks the changed fields alone, against the defaults, and returns
// them normalized.
func (c ProfileChanges) normalize(f fieldErrors) ProfileChanges {
	if c.isEmpty() {
		return c
	}
	return c.takeFrom(f.profile(c.applyTo(DefaultProfile())))
}

func normalizeNewUser(input NewUser) (NewUser, error) {
	u, _, f := normalizeNewUserFields(input)
	return u, f.err()
}

func normalizeNewUserFields(input NewUser) (NewUser, UserProfile, fieldErrors) {
	f := fieldErrors{}
	input.Email = f.email(input.Email)
	input.Username = strings.ToLower(strings.TrimSpace(input.Username))
	if !usernamePattern.MatchString(input.Username) {
		f.add("username", "must be 3-64 letters, digits, dots, underscores or hyphens")
	}
	input.FirstName = f.name("first_name", input.FirstName, false)
	input.LastName = f.name("last_name", input.LastName, input.LastNameOptional)
	input.AuthMethod = f.authMethod(input.AuthMethod)
	input.EmailVisibility = f.emailVisibility(input.EmailVisibility)
	input.AvatarDescription = f.line("avatar_description", input.AvatarDescription, maxAvatarDescriptionLen)
	switch {
	case input.GeneratePassword:
	case input.Password == "" && (input.AuthMethod == AuthNoLogin || isExternalAuth(input.AuthMethod)):
	default:
		f.password("password", input.Password)
	}
	profile := f.profile(input.Profile.applyTo(DefaultProfile()))
	input.Interests = f.interests(input.Interests)
	return input, profile, f
}

// normalize checks the fields that change and returns them normalized along with
// any field errors collected so callers can merge context-dependent checks.
func (c UserChanges) normalize() (UserChanges, fieldErrors) {
	f := fieldErrors{}
	if c.Email != nil {
		email := f.email(*c.Email)
		c.Email = &email
	}
	if c.FirstName != nil {
		name := f.name("first_name", *c.FirstName, false)
		c.FirstName = &name
	}
	if c.LastName != nil {
		name := f.name("last_name", *c.LastName, false)
		c.LastName = &name
	}
	if c.AuthMethod != nil {
		if *c.AuthMethod == "" {
			f.add("auth_method", errAuthMethod)
		}
		method := f.authMethod(*c.AuthMethod)
		c.AuthMethod = &method
	}
	if c.EmailVisibility != nil {
		if *c.EmailVisibility == "" {
			f.add("email_visibility", "must be course_participants, hidden or everyone")
		}
		visibility := f.emailVisibility(*c.EmailVisibility)
		c.EmailVisibility = &visibility
	}
	if c.Password != nil {
		f.password("password", *c.Password)
	}
	if c.AvatarDescription != nil {
		description := f.line("avatar_description", *c.AvatarDescription, maxAvatarDescriptionLen)
		c.AvatarDescription = &description
	}
	c.Profile = c.Profile.normalize(f)
	if c.Interests != nil {
		interests := f.interests(*c.Interests)
		c.Interests = &interests
	}
	return c, f
}

func (s *Service) require(ctx context.Context, actorID uuid.UUID, capability string) error {
	return s.authorizer.Require(ctx, actorID, capability, rbac.ContextSystem, nil)
}

// isSystemAdmin reports whether userID holds system_admin in the system context.
func (s *Service) isSystemAdmin(ctx context.Context, userID uuid.UUID) (bool, error) {
	roles, err := s.store.ListRoleAssignments(ctx, userID)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(roles, func(a RoleAssignment) bool {
		return a.RoleSlug == RoleSystemAdmin && a.ContextType == rbac.ContextSystem
	}), nil
}

// requireRoleGrant verifies that actorID holds role:assign in the target context
// and, when granting system_admin, holds system_admin in the system context.
func (s *Service) requireRoleGrant(ctx context.Context, actorID uuid.UUID, roleSlug string,
	contextType rbac.ContextType, contextID *uuid.UUID,
) error {
	if err := s.authorizer.Require(ctx, actorID, CapRoleAssign, contextType, contextID); err != nil {
		return err
	}
	if strings.EqualFold(strings.TrimSpace(roleSlug), RoleSystemAdmin) {
		isAdmin, err := s.isSystemAdmin(ctx, actorID)
		if err != nil {
			return err
		}
		if !isAdmin {
			return errSystemAdminGrantForbidden
		}
	}
	return nil
}

// ListUsers returns one page of users.
func (s *Service) ListUsers(ctx context.Context, actorID uuid.UUID, query UserQuery) (UserPage, error) {
	if err := s.require(ctx, actorID, CapUserRead); err != nil {
		return UserPage{}, fmt.Errorf("iam.ListUsers: %w", err)
	}
	if query.Limit < 1 || query.Limit > maxPageSize {
		return UserPage{}, apperr.Invalid("limit", "must be between 1 and 100")
	}
	if query.Offset < 0 || query.Offset > math.MaxInt32 {
		return UserPage{}, apperr.Invalid("offset", "is out of range")
	}
	switch query.ApprovalStatus {
	case "", ApprovalApproved, ApprovalPending, ApprovalRejected:
	default:
		return UserPage{}, apperr.Invalid("approval_status", "must be approved, pending or rejected")
	}
	pattern := ""
	if search := strings.TrimSpace(query.Search); search != "" {
		if !validText(search) {
			return UserPage{}, apperr.Invalid("search", "contains invalid characters")
		}
		pattern = "%" + likeEscaper.Replace(search) + "%"
	}
	var page UserPage
	var err error
	page.Users, page.Total, err = s.store.ListUsers(ctx, pattern, query.ApprovalStatus,
		int32(query.Limit), int32(query.Offset)) // #nosec G115 -- ranges checked above
	if err != nil {
		return UserPage{}, fmt.Errorf("iam.ListUsers: %w", err)
	}
	if page.PendingApprovals, err = s.store.CountPendingApprovals(ctx); err != nil {
		return UserPage{}, fmt.Errorf("iam.ListUsers: %w", err)
	}
	return page, nil
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// GetUser returns a user with their role assignments and profile.
func (s *Service) GetUser(ctx context.Context, actorID, userID uuid.UUID) (Profile, error) {
	if err := s.require(ctx, actorID, CapUserRead); err != nil {
		return Profile{}, fmt.Errorf("iam.GetUser: %w", err)
	}
	profile, err := s.fullProfile(ctx, userID)
	if err != nil {
		return Profile{}, fmt.Errorf("iam.GetUser: %w", err)
	}
	return profile, nil
}

// fullProfile reads a user with their role assignments and profile.
func (s *Service) fullProfile(ctx context.Context, userID uuid.UUID) (Profile, error) {
	user, err := s.store.GetUser(ctx, userID)
	if err != nil {
		return Profile{}, err
	}
	return s.withDetails(ctx, user)
}

func (s *Service) withDetails(ctx context.Context, user User) (Profile, error) {
	roles, err := s.store.ListRoleAssignments(ctx, user.ID)
	if err != nil {
		return Profile{}, err
	}
	details, err := s.store.GetUserProfile(ctx, user.ID)
	if err != nil {
		return Profile{}, err
	}
	interests, err := s.store.ListUserInterests(ctx, user.ID)
	if err != nil {
		return Profile{}, err
	}
	return Profile{User: user, Roles: roles, Details: details, Interests: interests}, nil
}

// CreateUser creates an account, optionally with a system role.
func (s *Service) CreateUser(ctx context.Context, actorID uuid.UUID, input NewUser) (CreatedUser, error) {
	if err := s.require(ctx, actorID, CapUserManage); err != nil {
		return CreatedUser{}, fmt.Errorf("iam.CreateUser: %w", err)
	}
	if input.RoleSlug != "" {
		if err := s.requireRoleGrant(ctx, actorID, input.RoleSlug, rbac.ContextSystem, nil); err != nil {
			return CreatedUser{}, fmt.Errorf("iam.CreateUser: %w", err)
		}
	}
	created, err := s.createUser(ctx, &actorID, input)
	if err != nil {
		return CreatedUser{}, fmt.Errorf("iam.CreateUser: %w", err)
	}
	return created, nil
}

// createUser performs no permission checks; callers must. Whoever creates an
// account for somebody else vouches for it, so it is verified and approved.
func (s *Service) createUser(ctx context.Context, actorID *uuid.UUID, input NewUser) (CreatedUser, error) {
	input, details, f := normalizeNewUserFields(input)
	if input.Profile.PreferredLanguage != nil {
		if err := s.checkPreferredLanguage(ctx, f, details.PreferredLanguage); err != nil {
			return CreatedUser{}, err
		}
	}
	if err := f.err(); err != nil {
		return CreatedUser{}, err
	}
	var err error
	created := CreatedUser{Profile: Profile{Roles: []RoleAssignment{}, Details: details, Interests: input.Interests}}
	password := input.Password
	switch {
	case input.GeneratePassword:
		if created.GeneratedPassword, err = generatePassword(); err != nil {
			return CreatedUser{}, err
		}
		password = created.GeneratedPassword
		// Someone else has seen it.
		input.ForcePasswordChange = true
	case password == "":
		// A nologin or external auth account: its password is never used, nor known.
		if password, err = generatePassword(); err != nil {
			return CreatedUser{}, err
		}
		if isExternalAuth(input.AuthMethod) {
			// Nobody could change a password they do not know.
			input.ForcePasswordChange = false
		}
	}
	hash, err := s.hash(ctx, password)
	if err != nil {
		return CreatedUser{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return CreatedUser{}, err
	}

	verifiedAt := s.now().UTC()
	err = s.store.InTx(ctx, func(q Querier) (err error) {
		created.User, err = q.CreateUser(ctx, User{
			ID: id, Email: input.Email, Username: input.Username,
			FirstName: input.FirstName, LastName: input.LastName, PasswordHash: hash,
			AuthMethod: input.AuthMethod, Suspended: input.Suspended,
			ForcePasswordChange: input.ForcePasswordChange, EmailVisibility: input.EmailVisibility,
			AvatarDescription: input.AvatarDescription,
			EmailVerifiedAt:   &verifiedAt, ApprovalStatus: ApprovalApproved,
		})
		if err != nil {
			return err
		}
		if details != DefaultProfile() {
			if err = q.SaveUserProfile(ctx, id, details); err != nil {
				return err
			}
		}
		if len(input.Interests) > 0 {
			if err = q.ReplaceUserInterests(ctx, id, input.Interests); err != nil {
				return err
			}
		}
		if input.RoleSlug == "" {
			return nil
		}
		assignment, err := assign(ctx, q, id, input.RoleSlug, rbac.ContextSystem, nil)
		if err != nil {
			return err
		}
		created.Roles = append(created.Roles, assignment)
		return nil
	})
	if err != nil {
		return CreatedUser{}, err
	}

	s.publish(ctx, UserCreated{
		UserID: id, Email: created.User.Email, Username: created.User.Username,
		ActorID: actorID, OccurredAt: s.now().UTC(),
	})
	for _, assignment := range created.Roles {
		s.invalidate(ctx, id)
		s.publish(ctx, RoleAssigned{s.roleChange(assignment, actorID)})
	}
	if input.GeneratePassword && input.NotifyUser && !created.User.Suspended &&
		created.User.AuthMethod != AuthNoLogin && !isStrictExternalAuth(created.User.AuthMethod) {
		created.EmailNotified = s.notify(ctx, created.User, func(site mailer.Site) (mailer.Message, error) {
			return mailer.GeneratedPasswordEmail(
				site,
				created.User.Email,
				created.User.FullName,
				created.User.Username,
				created.GeneratedPassword,
				s.mail.FrontendOrigin+"/login",
			)
		})
	}
	return created, nil
}

// UpdateUser changes an account. A new password, a suspension or a switch to
// nologin ends all of the user's sessions at once. So does a switch to oauth2
// without a new password, which takes the old one away. Administrators cannot
// suspend themselves or take away their own sign-in.
func (s *Service) UpdateUser(ctx context.Context, actorID, userID uuid.UUID, changes UserChanges) (Profile, error) {
	if err := s.require(ctx, actorID, CapUserManage); err != nil {
		return Profile{}, fmt.Errorf("iam.UpdateUser: %w", err)
	}
	if actorID == userID {
		if changes.Suspended != nil && *changes.Suspended {
			return Profile{}, fmt.Errorf("iam.UpdateUser: %w",
				apperr.Conflict("cannot_suspend_self", "you cannot suspend your own account"))
		}
		if changes.AuthMethod != nil && *changes.AuthMethod == AuthNoLogin {
			return Profile{}, fmt.Errorf("iam.UpdateUser: %w", errDisableOwnLogin)
		}
		if changes.AuthMethod != nil && isExternalAuth(*changes.AuthMethod) &&
			(changes.Password == nil || isStrictExternalAuth(*changes.AuthMethod)) {
			self, err := s.store.GetUser(ctx, actorID)
			if err != nil {
				return Profile{}, fmt.Errorf("iam.UpdateUser: %w", err)
			}
			if self.AuthMethod != *changes.AuthMethod {
				return Profile{}, fmt.Errorf("iam.UpdateUser: %w", errDisableOwnLogin)
			}
		}
	}
	before, updated, err := s.updateUser(ctx, userID, changes)
	if err != nil {
		return Profile{}, fmt.Errorf("iam.UpdateUser: %w", err)
	}
	s.announceAccountChanges(ctx, actorID, before, updated, changes.Password != nil)
	profile, err := s.withDetails(ctx, updated)
	if err != nil {
		return Profile{}, fmt.Errorf("iam.UpdateUser: %w", err)
	}
	return profile, nil
}

// announceAccountChanges publishes what an administrator changed about the
// access of an account.
func (s *Service) announceAccountChanges(ctx context.Context, actorID uuid.UUID, before, after User, newPassword bool) {
	change := s.accountChange(after, actorID)
	switch {
	case after.Suspended && !before.Suspended:
		s.publish(ctx, UserSuspended{change})
	case before.Suspended && !after.Suspended:
		s.publish(ctx, UserActivated{change})
	}
	if newPassword {
		s.publish(ctx, UserPasswordChanged{change})
	}
	var fields []string
	if before.Email != after.Email {
		fields = append(fields, "email")
	}
	if before.AuthMethod != after.AuthMethod {
		fields = append(fields, "auth_method")
	}
	if before.ForcePasswordChange != after.ForcePasswordChange {
		fields = append(fields, "force_password_change")
	}
	if len(fields) > 0 {
		s.publish(ctx, UserSignInChanged{AccountChange: change, ChangedFields: fields})
	}
}

func (s *Service) accountChange(user User, actorID uuid.UUID) AccountChange {
	return AccountChange{
		UserID: user.ID, Name: user.FullName, Email: user.Email, ActorID: actorID, OccurredAt: s.now().UTC(),
	}
}

// updateUser returns the account as it was and as it is now. It performs no
// permission checks; callers must.
func (s *Service) updateUser(ctx context.Context, userID uuid.UUID, changes UserChanges) (before, updated User, err error) {
	changes, f := changes.normalize()
	if changes.Profile.PreferredLanguage != nil {
		if err = s.checkPreferredLanguage(ctx, f, *changes.Profile.PreferredLanguage); err != nil {
			return User{}, User{}, err
		}
	}
	if err = f.err(); err != nil {
		return User{}, User{}, err
	}
	var hash string
	toExternal := changes.AuthMethod != nil && isExternalAuth(*changes.AuthMethod)
	switch {
	case changes.Password != nil:
		if hash, err = s.hash(ctx, *changes.Password); err != nil {
			return User{}, User{}, err
		}
	case toExternal:
		if hash, err = s.unusableHash(ctx); err != nil {
			return User{}, User{}, err
		}
	}

	var permissionsChanged bool
	err = s.store.InTx(ctx, func(q Querier) error {
		user, lockErr := q.LockUser(ctx, userID)
		if lockErr != nil {
			return lockErr
		}
		before = user
		applyUserChanges(&user, changes, hash)
		dropsPassword := toExternal && before.AuthMethod != *changes.AuthMethod && changes.Password == nil
		if dropsPassword {
			user.PasswordHash, user.ForcePasswordChange = hash, false
		}
		if isExternalAuth(user.AuthMethod) && changes.Password == nil &&
			!before.ForcePasswordChange && user.ForcePasswordChange {
			return errForceNeedsPassword
		}
		saved, saveErr := q.UpdateUser(ctx, user)
		if saveErr != nil {
			return saveErr
		}
		updated = saved
		if saveErr = saveProfileChanges(ctx, q, userID, changes); saveErr != nil {
			return saveErr
		}

		// A link sent to the old address must not verify the new one.
		if !saved.EmailVerified() && !strings.EqualFold(before.Email, saved.Email) {
			if saveErr = q.CancelEmailVerificationTokens(ctx, userID); saveErr != nil {
				return saveErr
			}
		}

		permissionsChanged = before.Suspended != saved.Suspended
		lostSignIn := signInRefusal(before) == nil && signInRefusal(saved) != nil
		if changes.Password != nil || dropsPassword || lostSignIn {
			return q.RevokeUserTokens(ctx, userID)
		}
		return nil
	})
	if err != nil {
		return User{}, User{}, err
	}
	if permissionsChanged {
		s.invalidate(ctx, userID)
	}
	return before, updated, nil
}

func applyUserChanges(user *User, changes UserChanges, hash string) {
	set := func(target *string, value *string) {
		if value != nil {
			*target = *value
		}
	}
	set(&user.Email, changes.Email)
	set(&user.FirstName, changes.FirstName)
	set(&user.LastName, changes.LastName)
	set(&user.AuthMethod, changes.AuthMethod)
	set(&user.EmailVisibility, changes.EmailVisibility)
	set(&user.AvatarDescription, changes.AvatarDescription)
	if changes.Password != nil {
		user.PasswordHash = hash
	}
	if changes.Suspended != nil {
		user.Suspended = *changes.Suspended
	}
	if changes.ForcePasswordChange != nil {
		user.ForcePasswordChange = *changes.ForcePasswordChange
	}
}

func saveProfileChanges(ctx context.Context, q Querier, userID uuid.UUID, changes UserChanges) error {
	if !changes.Profile.isEmpty() {
		details, err := q.GetUserProfile(ctx, userID)
		if err != nil {
			return err
		}
		if err = q.SaveUserProfile(ctx, userID, changes.Profile.applyTo(details)); err != nil {
			return err
		}
	}
	if changes.Interests != nil {
		return q.ReplaceUserInterests(ctx, userID, *changes.Interests)
	}
	return nil
}

// DeleteUser soft deletes an account and ends its sessions.
func (s *Service) DeleteUser(ctx context.Context, actorID, userID uuid.UUID) error {
	if err := s.require(ctx, actorID, CapUserManage); err != nil {
		return fmt.Errorf("iam.DeleteUser: %w", err)
	}
	if actorID == userID {
		return fmt.Errorf("iam.DeleteUser: cannot delete yourself: %w", apperr.ErrConflict)
	}
	var deleted User
	err := s.store.InTx(ctx, func(q Querier) (txErr error) {
		if deleted, txErr = q.LockUser(ctx, userID); txErr != nil {
			return txErr
		}
		if txErr = q.SoftDeleteUser(ctx, userID); txErr != nil {
			return txErr
		}
		return q.RevokeUserTokens(ctx, userID)
	})
	if err != nil {
		return fmt.Errorf("iam.DeleteUser: %w", err)
	}
	s.invalidate(ctx, userID)
	s.publish(ctx, UserDeleted{s.accountChange(deleted, actorID)})
	// The picture stays stored, unserved (OpenAvatar asks AvatarInUse), so that
	// restoring the account from the recycle bin brings it back. Purging the
	// account deletes it.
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

// AssignRole grants a role in a context. The caller needs role:assign there;
// granting system_admin additionally requires holding system_admin at system scope.
func (s *Service) AssignRole(ctx context.Context, actorID, userID uuid.UUID, roleSlug string,
	contextType rbac.ContextType, contextID *uuid.UUID,
) (RoleAssignment, error) {
	if _, err := rbac.NewContextRef(contextType, contextID); err != nil {
		return RoleAssignment{}, fmt.Errorf("iam.AssignRole: %w", err)
	}
	if err := s.requireRoleGrant(ctx, actorID, roleSlug, contextType, contextID); err != nil {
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
// changes the password or state of an existing account, and refuses to promote a
// registration that is not verified and approved: anyone could have made it with
// this email. It performs no permission checks and is meant for operator tooling
// only.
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
		created, createErr := s.createUser(ctx, nil, input)
		if createErr != nil {
			return AdminResult{}, fmt.Errorf("iam.EnsureAdmin: %w", createErr)
		}
		return AdminResult{UserID: created.User.ID, Created: true, RoleGranted: true, Active: true}, nil
	}
	if err != nil {
		return AdminResult{}, fmt.Errorf("iam.EnsureAdmin: %w", err)
	}

	if !user.EmailVerified() || user.ApprovalStatus != ApprovalApproved {
		return AdminResult{}, fmt.Errorf("iam.EnsureAdmin: %w", apperr.Conflict("registration_incomplete",
			"the account with this email is a registration that is not verified and approved"))
	}

	result := AdminResult{UserID: user.ID, Active: user.IsActive()}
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
