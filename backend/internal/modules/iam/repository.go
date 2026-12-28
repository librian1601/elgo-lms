package iam

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/mailer"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

const uniqueViolation = "23505"

// Repository persists the IAM tables. It translates driver errors into apperr
// sentinels.
type Repository struct {
	queries
	pool *pgxpool.Pool
}

var (
	_ Store      = (*Repository)(nil)
	_ rbac.Store = (*Repository)(nil)
)

// NewRepository creates a Repository on pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{queries: queries{q: sqlcdb.New(pool)}, pool: pool}
}

// InTx runs fn in one transaction. A nil result means it was committed.
func (r *Repository) InTx(ctx context.Context, fn func(Querier) error) error {
	return db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(queries{q: sqlcdb.New(tx)})
	})
}

// queries implements Querier on either the pool or a transaction.
type queries struct {
	q *sqlcdb.Queries
}

func translate(operation string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("iam.%s: %w", operation, apperr.ErrNotFound)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return fmt.Errorf("iam.%s: %s: %w", operation, pgErr.ConstraintName, apperr.ErrConflict)
	}
	return fmt.Errorf("iam.%s: %w", operation, err)
}

// userFrom converts the row of any user query: they all select the same
// columns, so their row types convert to one another.
func userFrom(row sqlcdb.GetUserByIDRow) User {
	return User{
		ID: row.ID, Email: row.Email, Username: row.Username,
		FirstName: row.FirstName, LastName: row.LastName, FullName: row.FullName,
		PasswordHash: row.PasswordHash, AuthMethod: row.AuthMethod, Suspended: row.Suspended,
		ForcePasswordChange: row.ForcePasswordChange, EmailVisibility: row.EmailVisibility,
		AvatarKey: deref(row.AvatarStorageKey), AvatarDescription: deref(row.AvatarDescription),
		EmailVerifiedAt: row.EmailVerifiedAt, ApprovalStatus: row.ApprovalStatus,
		ApprovedBy: row.ApprovedBy, ApprovedAt: row.ApprovedAt, RejectionReason: row.RejectionReason,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

// nullable stores an empty string as NULL.
func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (s queries) GetUser(ctx context.Context, id uuid.UUID) (User, error) {
	row, err := s.q.GetUserByID(ctx, id)
	return userFrom(row), translate("GetUser", err)
}

func (s queries) GetUserByLogin(ctx context.Context, login string) (User, error) {
	row, err := s.q.GetUserByLogin(ctx, login)
	return userFrom(sqlcdb.GetUserByIDRow(row)), translate("GetUserByLogin", err)
}

func (s queries) LockUser(ctx context.Context, id uuid.UUID) (User, error) {
	row, err := s.q.LockUserByID(ctx, id)
	return userFrom(sqlcdb.GetUserByIDRow(row)), translate("LockUser", err)
}

func (s queries) ListUsers(ctx context.Context, pattern, approvalStatus string, limit, offset int32) ([]User, int64, error) {
	rows, err := s.q.ListUsers(ctx, sqlcdb.ListUsersParams{
		SearchPattern: pattern, ApprovalStatus: approvalStatus, PageLimit: limit, PageOffset: offset,
	})
	if err != nil {
		return nil, 0, translate("ListUsers", err)
	}
	total, err := s.q.CountUsers(ctx, sqlcdb.CountUsersParams{SearchPattern: pattern, ApprovalStatus: approvalStatus})
	if err != nil {
		return nil, 0, translate("ListUsers", err)
	}
	users := make([]User, len(rows))
	for i, row := range rows {
		users[i] = userFrom(sqlcdb.GetUserByIDRow(row))
	}
	return users, total, nil
}

func (s queries) CountPendingApprovals(ctx context.Context) (int64, error) {
	count, err := s.q.CountPendingApprovals(ctx)
	return count, translate("CountPendingApprovals", err)
}

func (s queries) CreateUser(ctx context.Context, user User) (User, error) {
	row, err := s.q.CreateUser(ctx, sqlcdb.CreateUserParams{
		ID: user.ID, Email: user.Email, Username: user.Username,
		FirstName: user.FirstName, LastName: user.LastName, PasswordHash: user.PasswordHash,
		AuthMethod: user.AuthMethod, Suspended: user.Suspended, ForcePasswordChange: user.ForcePasswordChange,
		EmailVisibility: user.EmailVisibility, AvatarStorageKey: nullable(user.AvatarKey),
		AvatarDescription: nullable(user.AvatarDescription),
		EmailVerifiedAt:   user.EmailVerifiedAt, ApprovalStatus: user.ApprovalStatus,
	})
	return userFrom(sqlcdb.GetUserByIDRow(row)), translate("CreateUser", err)
}

func (s queries) UpdateUser(ctx context.Context, user User) (User, error) {
	row, err := s.q.UpdateUser(ctx, sqlcdb.UpdateUserParams{
		ID: user.ID, Email: user.Email, FirstName: user.FirstName, LastName: user.LastName,
		PasswordHash: user.PasswordHash, AuthMethod: user.AuthMethod, Suspended: user.Suspended,
		ForcePasswordChange: user.ForcePasswordChange, EmailVisibility: user.EmailVisibility,
		AvatarStorageKey: nullable(user.AvatarKey), AvatarDescription: nullable(user.AvatarDescription),
	})
	return userFrom(sqlcdb.GetUserByIDRow(row)), translate("UpdateUser", err)
}

func (s queries) MarkEmailVerified(ctx context.Context, id uuid.UUID, at time.Time) (User, error) {
	row, err := s.q.MarkUserEmailVerified(ctx, sqlcdb.MarkUserEmailVerifiedParams{ID: id, VerifiedAt: at})
	return userFrom(sqlcdb.GetUserByIDRow(row)), translate("MarkEmailVerified", err)
}

func (s queries) SaveApproval(ctx context.Context, user User) (User, error) {
	row, err := s.q.SetUserApproval(ctx, sqlcdb.SetUserApprovalParams{
		ID: user.ID, ApprovalStatus: user.ApprovalStatus, ApprovedBy: user.ApprovedBy,
		ApprovedAt: user.ApprovedAt, RejectionReason: user.RejectionReason,
	})
	return userFrom(sqlcdb.GetUserByIDRow(row)), translate("SaveApproval", err)
}

func (s queries) DeleteUnverifiedUser(ctx context.Context, id uuid.UUID) error {
	affected, err := s.q.DeleteUnverifiedUser(ctx, id)
	if err == nil && affected == 0 {
		err = pgx.ErrNoRows
	}
	return translate("DeleteUnverifiedUser", err)
}

func (s queries) CreateEmailVerificationToken(ctx context.Context, token EmailVerificationToken) error {
	return translate("CreateEmailVerificationToken", s.q.CreateEmailVerificationToken(ctx,
		sqlcdb.CreateEmailVerificationTokenParams(token)))
}

func (s queries) UseEmailVerificationToken(ctx context.Context, tokenHash string, now time.Time) (uuid.UUID, error) {
	userID, err := s.q.UseEmailVerificationToken(ctx, sqlcdb.UseEmailVerificationTokenParams{TokenHash: tokenHash, Now: now})
	return userID, translate("UseEmailVerificationToken", err)
}

func (s queries) CancelEmailVerificationTokens(ctx context.Context, userID uuid.UUID) error {
	return translate("CancelEmailVerificationTokens", s.q.CancelEmailVerificationTokens(ctx, userID))
}

func (s queries) CreatePasswordResetToken(ctx context.Context, token PasswordResetToken) error {
	return translate("CreatePasswordResetToken", s.q.CreatePasswordResetToken(ctx,
		sqlcdb.CreatePasswordResetTokenParams(token)))
}

func (s queries) UsePasswordResetToken(ctx context.Context, tokenHash string, now time.Time) (uuid.UUID, error) {
	userID, err := s.q.UsePasswordResetToken(ctx, sqlcdb.UsePasswordResetTokenParams{TokenHash: tokenHash, Now: now})
	return userID, translate("UsePasswordResetToken", err)
}

func (s queries) CancelPasswordResetTokens(ctx context.Context, userID uuid.UUID) error {
	return translate("CancelPasswordResetTokens", s.q.CancelPasswordResetTokens(ctx, userID))
}

func (s queries) AvatarInUse(ctx context.Context, key string) (bool, error) {
	inUse, err := s.q.AvatarInUse(ctx, &key)
	return inUse, translate("AvatarInUse", err)
}

// GetUserProfile returns DefaultProfile for a user who never saved one.
func (s queries) GetUserProfile(ctx context.Context, userID uuid.UUID) (UserProfile, error) {
	row, err := s.q.GetUserProfile(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return DefaultProfile(), nil
	}
	if err != nil {
		return UserProfile{}, translate("GetUserProfile", err)
	}
	return UserProfile(row), nil
}

// GetUserPreferredLanguage returns the saved preferred_language, or empty
// string when the user has no profile row yet.
func (s queries) GetUserPreferredLanguage(ctx context.Context, userID uuid.UUID) (string, error) {
	lang, err := s.q.GetUserPreferredLanguage(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", translate("GetUserPreferredLanguage", err)
	}
	return lang, nil
}

func (s queries) SaveUserProfile(ctx context.Context, userID uuid.UUID, p UserProfile) error {
	return translate("SaveUserProfile", s.q.UpsertUserProfile(ctx, sqlcdb.UpsertUserProfileParams{
		UserID: userID, City: p.City, Country: p.Country, Timezone: p.Timezone,
		PreferredLanguage: p.PreferredLanguage, Description: p.Description,
		FirstNamePhonetic: p.FirstNamePhonetic, LastNamePhonetic: p.LastNamePhonetic,
		MiddleName: p.MiddleName, AlternateName: p.AlternateName, IDNumber: p.IDNumber,
		Institution: p.Institution, Department: p.Department, Phone: p.Phone,
		MobilePhone: p.MobilePhone, Address: p.Address,
	}))
}

func (s queries) ListUserInterests(ctx context.Context, userID uuid.UUID) ([]string, error) {
	names, err := s.q.ListUserInterests(ctx, userID)
	return names, translate("ListUserInterests", err)
}

// ReplaceUserInterests stores tags, which must be distinct in any case, as the
// user's interests in their order. It must run in a transaction.
func (s queries) ReplaceUserInterests(ctx context.Context, userID uuid.UUID, tags []string) error {
	if len(tags) > maxInterests {
		return fmt.Errorf("iam.ReplaceUserInterests: %d tags: %w", len(tags), apperr.ErrValidation)
	}
	if err := s.q.DeleteUserInterests(ctx, userID); err != nil {
		return translate("ReplaceUserInterests", err)
	}
	// Tags are created in one order by every transaction, which therefore never
	// wait for each other in a cycle.
	byKey := slices.Clone(tags)
	slices.SortFunc(byKey, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	ids := make(map[string]uuid.UUID, len(tags))
	for _, tag := range byKey {
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("iam.ReplaceUserInterests: %w", err)
		}
		if ids[tag], err = s.q.EnsureInterestTag(ctx, sqlcdb.EnsureInterestTagParams{ID: id, Name: tag}); err != nil {
			return translate("ReplaceUserInterests", err)
		}
	}
	for position, tag := range tags {
		err := s.q.AddUserInterest(ctx, sqlcdb.AddUserInterestParams{
			UserID: userID, TagID: ids[tag], Position: int16(position), // #nosec G115 -- at most maxInterests
		})
		if err != nil {
			return translate("ReplaceUserInterests", err)
		}
	}
	return nil
}

func (s queries) SearchInterests(ctx context.Context, pattern string, limit int32) ([]string, error) {
	names, err := s.q.SearchInterestTags(ctx, sqlcdb.SearchInterestTagsParams{PrefixPattern: pattern, MaxResults: limit})
	return names, translate("SearchInterests", err)
}

func (s queries) SoftDeleteUser(ctx context.Context, id uuid.UUID) error {
	affected, err := s.q.SoftDeleteUser(ctx, id)
	if err == nil && affected == 0 {
		err = pgx.ErrNoRows
	}
	return translate("SoftDeleteUser", err)
}

func (s queries) CreateRefreshToken(ctx context.Context, token RefreshToken) error {
	return translate("CreateRefreshToken", s.q.CreateRefreshToken(ctx, sqlcdb.CreateRefreshTokenParams{
		ID: token.ID, UserID: token.UserID, FamilyID: token.FamilyID, TokenHash: token.TokenHash,
		UserAgent: token.UserAgent, IpAddress: token.IPAddress, ExpiresAt: token.ExpiresAt,
	}))
}

func (s queries) GetRefreshToken(ctx context.Context, tokenHash string) (RefreshToken, error) {
	row, err := s.q.GetRefreshTokenByHash(ctx, tokenHash)
	return RefreshToken{
		ID: row.ID, UserID: row.UserID, FamilyID: row.FamilyID, TokenHash: tokenHash,
		ExpiresAt: row.ExpiresAt, RevokedAt: row.RevokedAt, ReplacedByID: row.ReplacedByID,
	}, translate("GetRefreshToken", err)
}

func (s queries) MarkRefreshTokenReplaced(ctx context.Context, id, replacedByID uuid.UUID) error {
	return translate("MarkRefreshTokenReplaced", s.q.MarkRefreshTokenReplaced(ctx,
		sqlcdb.MarkRefreshTokenReplacedParams{ID: id, ReplacedByID: &replacedByID}))
}

func (s queries) RevokeTokenFamily(ctx context.Context, familyID uuid.UUID) error {
	return translate("RevokeTokenFamily", s.q.RevokeRefreshTokenFamily(ctx, familyID))
}

func (s queries) RevokeUserTokens(ctx context.Context, userID uuid.UUID) error {
	return translate("RevokeUserTokens", s.q.RevokeUserRefreshTokens(ctx, userID))
}

func (s queries) SessionState(ctx context.Context, userID, familyID uuid.UUID, now time.Time) (SessionState, error) {
	mustChange, err := s.q.GetSessionState(ctx, sqlcdb.GetSessionStateParams{UserID: userID, FamilyID: familyID, Now: now})
	if errors.Is(err, pgx.ErrNoRows) {
		return SessionState{}, nil
	}
	if err != nil {
		return SessionState{}, translate("SessionState", err)
	}
	return SessionState{Active: true, MustChangePassword: mustChange}, nil
}

func (s queries) ListRoles(ctx context.Context) ([]Role, error) {
	rows, err := s.q.ListRoles(ctx)
	if err != nil {
		return nil, translate("ListRoles", err)
	}
	roles := make([]Role, len(rows))
	for i, row := range rows {
		roles[i] = Role(row)
	}
	return roles, nil
}

func (s queries) GetRoleBySlug(ctx context.Context, slug string) (Role, error) {
	row, err := s.q.GetRoleBySlug(ctx, slug)
	return Role(row), translate("GetRoleBySlug", err)
}

func (s queries) CreateRoleAssignment(ctx context.Context, assignment RoleAssignment) (RoleAssignment, error) {
	createdAt, err := s.q.CreateRoleAssignment(ctx, sqlcdb.CreateRoleAssignmentParams{
		ID: assignment.ID, UserID: assignment.UserID, RoleID: assignment.RoleID,
		ContextType: string(assignment.ContextType), ContextID: assignment.ContextID,
	})
	assignment.CreatedAt = createdAt
	return assignment, translate("CreateRoleAssignment", err)
}

func (s queries) GetRoleAssignment(ctx context.Context, id uuid.UUID) (RoleAssignment, error) {
	row, err := s.q.GetRoleAssignment(ctx, id)
	return assignmentFrom(sqlcdb.ListUserRoleAssignmentsRow(row)), translate("GetRoleAssignment", err)
}

func (s queries) ListRoleAssignments(ctx context.Context, userID uuid.UUID) ([]RoleAssignment, error) {
	rows, err := s.q.ListUserRoleAssignments(ctx, userID)
	if err != nil {
		return nil, translate("ListRoleAssignments", err)
	}
	assignments := make([]RoleAssignment, len(rows))
	for i, row := range rows {
		assignments[i] = assignmentFrom(row)
	}
	return assignments, nil
}

func assignmentFrom(row sqlcdb.ListUserRoleAssignmentsRow) RoleAssignment {
	return RoleAssignment{
		ID: row.ID, UserID: row.UserID, RoleID: row.RoleID, RoleSlug: row.RoleSlug, RoleName: row.RoleName,
		ContextType: rbac.ContextType(row.ContextType), ContextID: row.ContextID, CreatedAt: row.CreatedAt,
	}
}

func (s queries) DeleteRoleAssignment(ctx context.Context, id uuid.UUID) error {
	affected, err := s.q.DeleteRoleAssignment(ctx, id)
	if err == nil && affected == 0 {
		err = pgx.ErrNoRows
	}
	return translate("DeleteRoleAssignment", err)
}

func (s queries) ListSystemCapabilities(ctx context.Context, userID uuid.UUID) ([]string, error) {
	keys, err := s.q.ListUserSystemCapabilities(ctx, userID)
	return keys, translate("ListSystemCapabilities", err)
}

func (s queries) ListExistingUsernames(ctx context.Context, usernames []string) ([]string, error) {
	if len(usernames) == 0 {
		return nil, nil
	}
	existing, err := s.q.ListExistingUsernames(ctx, usernames)
	return existing, translate("ListExistingUsernames", err)
}

func (s queries) ListExistingEmailsLower(ctx context.Context, emailsLower []string) ([]string, error) {
	if len(emailsLower) == 0 {
		return nil, nil
	}
	existing, err := s.q.ListExistingEmailsLower(ctx, emailsLower)
	return existing, translate("ListExistingEmailsLower", err)
}

func (s queries) BulkCreateUsers(ctx context.Context, users []User) ([]uuid.UUID, error) {
	if len(users) == 0 {
		return nil, nil
	}
	params := sqlcdb.BulkCreateUsersParams{
		Ids:                  make([]uuid.UUID, len(users)),
		Emails:               make([]string, len(users)),
		Usernames:            make([]string, len(users)),
		FirstNames:           make([]string, len(users)),
		LastNames:            make([]string, len(users)),
		PasswordHashes:       make([]string, len(users)),
		ForcePasswordChanges: make([]bool, len(users)),
	}
	for i, u := range users {
		params.Ids[i] = u.ID
		params.Emails[i] = u.Email
		params.Usernames[i] = u.Username
		params.FirstNames[i] = u.FirstName
		params.LastNames[i] = u.LastName
		params.PasswordHashes[i] = u.PasswordHash
		params.ForcePasswordChanges[i] = u.ForcePasswordChange
	}
	ids, err := s.q.BulkCreateUsers(ctx, params)
	return ids, translate("BulkCreateUsers", err)
}

func (s queries) BulkCreateSystemRoleAssignments(ctx context.Context, assignments []RoleAssignment) error {
	if len(assignments) == 0 {
		return nil
	}
	params := sqlcdb.BulkCreateSystemRoleAssignmentsParams{
		Ids:     make([]uuid.UUID, len(assignments)),
		UserIds: make([]uuid.UUID, len(assignments)),
		RoleIds: make([]uuid.UUID, len(assignments)),
	}
	for i, a := range assignments {
		params.Ids[i] = a.ID
		params.UserIds[i] = a.UserID
		params.RoleIds[i] = a.RoleID
	}
	return translate("BulkCreateSystemRoleAssignments", s.q.BulkCreateSystemRoleAssignments(ctx, params))
}

// smtpSettingsFrom converts the row of any SMTP settings query: they all select
// the same columns.
func smtpSettingsFrom(row sqlcdb.GetSMTPSettingsRow) SMTPSettings {
	return SMTPSettings{
		Enabled: row.Enabled, Host: row.Host, Port: int(row.Port), Encryption: mailer.Encryption(row.Encryption),
		Username: row.Username, PasswordSealed: row.PasswordEncrypted,
		FromName: row.FromName, FromAddress: row.FromAddress, UpdatedAt: row.UpdatedAt,
	}
}

func (s queries) GetSMTPSettings(ctx context.Context) (SMTPSettings, error) {
	row, err := s.q.GetSMTPSettings(ctx)
	return smtpSettingsFrom(row), translate("GetSMTPSettings", err)
}

func (s queries) LockSMTPSettings(ctx context.Context) (SMTPSettings, error) {
	row, err := s.q.LockSMTPSettings(ctx)
	return smtpSettingsFrom(sqlcdb.GetSMTPSettingsRow(row)), translate("LockSMTPSettings", err)
}

func (s queries) UpdateSMTPSettings(ctx context.Context, settings SMTPSettings) (SMTPSettings, error) {
	row, err := s.q.UpdateSMTPSettings(ctx, sqlcdb.UpdateSMTPSettingsParams{
		Enabled: settings.Enabled, Host: settings.Host,
		Port:       int32(settings.Port), // #nosec G115 -- a port, checked by the service and the table
		Encryption: string(settings.Encryption), Username: settings.Username,
		PasswordEncrypted: settings.PasswordSealed,
		FromName:          settings.FromName, FromAddress: settings.FromAddress,
	})
	return smtpSettingsFrom(sqlcdb.GetSMTPSettingsRow(row)), translate("UpdateSMTPSettings", err)
}

// authSettingsFrom converts the row of any auth settings query: they all select
// the same columns.
func authSettingsFrom(row sqlcdb.GetAuthSettingsRow) AuthSettings {
	domains := row.AllowedEmailDomains
	if domains == nil {
		domains = []string{}
	}
	return AuthSettings{
		RegistrationMode:       row.RegistrationMode,
		AllowedEmailDomains:    domains,
		GoogleOAuthEnabled:     row.GoogleOauthEnabled,
		GoogleClientID:         row.GoogleClientID,
		GoogleSecretSealed:     row.GoogleClientSecretEncrypted,
		OIDCEnabled:            row.OidcEnabled,
		OIDCDisplayName:        row.OidcDisplayName,
		OIDCIssuerURL:          row.OidcIssuerUrl,
		OIDCClientID:           row.OidcClientID,
		OIDCSecretSealed:       row.OidcClientSecretEncrypted,
		OIDCScopes:             row.OidcScopes,
		LDAPEnabled:            row.LdapEnabled,
		LDAPDisplayName:        row.LdapDisplayName,
		LDAPHost:               row.LdapHost,
		LDAPPort:               int(row.LdapPort),
		LDAPEncryption:         row.LdapEncryption,
		LDAPBindDN:             row.LdapBindDn,
		LDAPBindPasswordSealed: row.LdapBindPasswordEncrypted,
		LDAPBaseDN:             row.LdapBaseDn,
		LDAPUserFilter:         row.LdapUserFilter,
		LDAPAttrID:             row.LdapAttrID,
		LDAPAttrUsername:       row.LdapAttrUsername,
		LDAPAttrEmail:          row.LdapAttrEmail,
		LDAPAttrFirstName:      row.LdapAttrFirstName,
		LDAPAttrLastName:       row.LdapAttrLastName,
		LDAPTLSSkipVerify:      row.LdapTlsSkipVerify,
		CASEnabled:             row.CasEnabled,
		CASDisplayName:         row.CasDisplayName,
		CASBaseURL:             row.CasBaseUrl,
		CASVersion:             row.CasVersion,
		CASAttrEmail:           row.CasAttrEmail,
		CASAttrFirstName:       row.CasAttrFirstName,
		CASAttrLastName:        row.CasAttrLastName,
		CASEmailDomainFallback: row.CasEmailDomainFallback,
		UpdatedAt:              row.UpdatedAt,
	}
}

func (s queries) GetAuthSettings(ctx context.Context) (AuthSettings, error) {
	row, err := s.q.GetAuthSettings(ctx)
	return authSettingsFrom(row), translate("GetAuthSettings", err)
}

func (s queries) LockAuthSettings(ctx context.Context) (AuthSettings, error) {
	row, err := s.q.LockAuthSettings(ctx)
	return authSettingsFrom(sqlcdb.GetAuthSettingsRow(row)), translate("LockAuthSettings", err)
}

func (s queries) UpdateAuthSettings(ctx context.Context, settings AuthSettings) (AuthSettings, error) {
	row, err := s.q.UpdateAuthSettings(ctx, sqlcdb.UpdateAuthSettingsParams{
		RegistrationMode:            settings.RegistrationMode,
		AllowedEmailDomains:         settings.AllowedEmailDomains,
		GoogleOauthEnabled:          settings.GoogleOAuthEnabled,
		GoogleClientID:              settings.GoogleClientID,
		GoogleClientSecretEncrypted: settings.GoogleSecretSealed,
		OidcEnabled:                 settings.OIDCEnabled,
		OidcDisplayName:             settings.OIDCDisplayName,
		OidcIssuerUrl:               settings.OIDCIssuerURL,
		OidcClientID:                settings.OIDCClientID,
		OidcClientSecretEncrypted:   settings.OIDCSecretSealed,
		OidcScopes:                  settings.OIDCScopes,
		LdapEnabled:                 settings.LDAPEnabled,
		LdapDisplayName:             settings.LDAPDisplayName,
		LdapHost:                    settings.LDAPHost,
		LdapPort:                    int32(settings.LDAPPort), // #nosec G115 -- validated 1..65535
		LdapEncryption:              settings.LDAPEncryption,
		LdapBindDn:                  settings.LDAPBindDN,
		LdapBindPasswordEncrypted:   settings.LDAPBindPasswordSealed,
		LdapBaseDn:                  settings.LDAPBaseDN,
		LdapUserFilter:              settings.LDAPUserFilter,
		LdapAttrID:                  settings.LDAPAttrID,
		LdapAttrUsername:            settings.LDAPAttrUsername,
		LdapAttrEmail:               settings.LDAPAttrEmail,
		LdapAttrFirstName:           settings.LDAPAttrFirstName,
		LdapAttrLastName:            settings.LDAPAttrLastName,
		LdapTlsSkipVerify:           settings.LDAPTLSSkipVerify,
		CasEnabled:                  settings.CASEnabled,
		CasDisplayName:              settings.CASDisplayName,
		CasBaseUrl:                  settings.CASBaseURL,
		CasVersion:                  settings.CASVersion,
		CasAttrEmail:                settings.CASAttrEmail,
		CasAttrFirstName:            settings.CASAttrFirstName,
		CasAttrLastName:             settings.CASAttrLastName,
		CasEmailDomainFallback:      settings.CASEmailDomainFallback,
	})
	return authSettingsFrom(sqlcdb.GetAuthSettingsRow(row)), translate("UpdateAuthSettings", err)
}

func (s queries) OAuthIdentityUser(ctx context.Context, provider, subject string) (uuid.UUID, error) {
	userID, err := s.q.GetOAuthIdentityUserID(ctx, sqlcdb.GetOAuthIdentityUserIDParams{
		Provider: provider, ProviderSubject: subject,
	})
	return userID, translate("OAuthIdentityUser", err)
}

func (s queries) HasOAuthIdentity(ctx context.Context, userID uuid.UUID, provider string) (bool, error) {
	linked, err := s.q.UserHasOAuthIdentity(ctx, sqlcdb.UserHasOAuthIdentityParams{UserID: userID, Provider: provider})
	return linked, translate("HasOAuthIdentity", err)
}

func (s queries) LinkOAuthIdentity(ctx context.Context, identity OAuthIdentity) error {
	linked, err := s.q.LinkOAuthIdentity(ctx, sqlcdb.LinkOAuthIdentityParams{
		ID: identity.ID, UserID: identity.UserID, Provider: identity.Provider,
		ProviderSubject: identity.Subject, ProviderEmail: identity.Email,
	})
	if err == nil && linked == 0 {
		return fmt.Errorf("iam.LinkOAuthIdentity: linked to another account: %w", apperr.ErrConflict)
	}
	return translate("LinkOAuthIdentity", err)
}

func (s queries) UpdateOAuthIdentityEmail(ctx context.Context, provider, subject, email string) error {
	return translate("UpdateOAuthIdentityEmail", s.q.UpdateOAuthIdentityEmail(ctx, sqlcdb.UpdateOAuthIdentityEmailParams{
		Provider: provider, ProviderSubject: subject, ProviderEmail: email,
	}))
}

// ListUserSummaryRecords returns the accounts that exist and are not deleted,
// with whom each lets see the email. Service.ListUserSummaries applies that.
func (s queries) ListUserSummaryRecords(ctx context.Context, ids []uuid.UUID) ([]SummaryRecord, error) {
	rows, err := s.q.ListUserSummaries(ctx, ids)
	if err != nil {
		return nil, translate("ListUserSummaries", err)
	}
	records := make([]SummaryRecord, len(rows))
	for i, row := range rows {
		records[i] = summaryRecordFrom(row)
	}
	return records, nil
}

func summaryRecordFrom(row sqlcdb.ListUserSummariesRow) SummaryRecord {
	return SummaryRecord{
		UserSummary: UserSummary{
			ID:        row.ID,
			Email:     row.Email,
			Username:  row.Username,
			FullName:  row.FullName,
			AvatarURL: AvatarURL(deref(row.AvatarStorageKey)),
			IsActive:  row.IsActive,
		},
		EmailVisibility: row.EmailVisibility,
	}
}

func (s queries) SearchActiveUserSummaryRecords(ctx context.Context, pattern string, excludeIDs []uuid.UUID,
	viewerID uuid.UUID, seeAllEmails bool, limit, offset int32,
) ([]SummaryRecord, int64, error) {
	if excludeIDs == nil {
		excludeIDs = []uuid.UUID{}
	}
	rows, err := s.q.SearchActiveUserSummaries(ctx, sqlcdb.SearchActiveUserSummariesParams{
		ExcludeIds:    excludeIDs,
		SearchPattern: pattern,
		SeeAllEmails:  seeAllEmails,
		ViewerID:      viewerID,
		PageLimit:     limit,
		PageOffset:    offset,
	})
	if err != nil {
		return nil, 0, translate("SearchActiveUserSummaries", err)
	}
	total, err := s.q.CountActiveUserSummaries(ctx, sqlcdb.CountActiveUserSummariesParams{
		ExcludeIds:    excludeIDs,
		SearchPattern: pattern,
		SeeAllEmails:  seeAllEmails,
		ViewerID:      viewerID,
	})
	if err != nil {
		return nil, 0, translate("SearchActiveUserSummaries", err)
	}
	records := make([]SummaryRecord, len(rows))
	for i, row := range rows {
		records[i] = summaryRecordFrom(sqlcdb.ListUserSummariesRow(row))
	}
	return records, total, nil
}

func (s queries) SearchUserSummaryRecordsInSet(ctx context.Context, ids []uuid.UUID, pattern string,
	viewerID uuid.UUID, seeAllEmails bool, limit, offset int32,
) ([]SummaryRecord, int64, error) {
	if len(ids) == 0 {
		return []SummaryRecord{}, 0, nil
	}
	rows, err := s.q.SearchUserSummariesInSet(ctx, sqlcdb.SearchUserSummariesInSetParams{
		Ids:           ids,
		SearchPattern: pattern,
		SeeAllEmails:  seeAllEmails,
		ViewerID:      viewerID,
		PageLimit:     limit,
		PageOffset:    offset,
	})
	if err != nil {
		return nil, 0, translate("SearchUserSummariesInSet", err)
	}
	total, err := s.q.CountUserSummariesInSet(ctx, sqlcdb.CountUserSummariesInSetParams{
		Ids:           ids,
		SearchPattern: pattern,
		SeeAllEmails:  seeAllEmails,
		ViewerID:      viewerID,
	})
	if err != nil {
		return nil, 0, translate("SearchUserSummariesInSet", err)
	}
	records := make([]SummaryRecord, len(rows))
	for i, row := range rows {
		records[i] = summaryRecordFrom(sqlcdb.ListUserSummariesRow(row))
	}
	return records, total, nil
}

// GrantCourseRole assigns a role in a course context, inside the transaction of
// the caller. Granting a role twice changes nothing. The caller checks that the
// actor may do this, and invalidates the user's permissions after committing.
func (r *Repository) GrantCourseRole(ctx context.Context, tx pgx.Tx, userID, courseID uuid.UUID, roleSlug string) error {
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("iam.GrantCourseRole: %w", err)
	}
	_, err = sqlcdb.New(tx).GrantScopedRole(ctx, sqlcdb.GrantScopedRoleParams{
		ID: id, UserID: userID, RoleSlug: roleSlug,
		ContextType: string(rbac.ContextCourse), ContextID: courseID,
	})
	return translate("GrantCourseRole", err)
}

// RevokeCourseRole is the counterpart of GrantCourseRole.
func (r *Repository) RevokeCourseRole(ctx context.Context, tx pgx.Tx, userID, courseID uuid.UUID, roleSlug string) error {
	_, err := sqlcdb.New(tx).RevokeScopedRole(ctx, sqlcdb.RevokeScopedRoleParams{
		UserID: userID, RoleSlug: roleSlug,
		ContextType: string(rbac.ContextCourse), ContextID: courseID,
	})
	return translate("RevokeCourseRole", err)
}

// ListCapabilityScopes implements rbac.Store.
func (s queries) ListCapabilityScopes(ctx context.Context, userID uuid.UUID, capability string) ([]rbac.ContextRef, error) {
	rows, err := s.q.ListUserCapabilityScopes(ctx, sqlcdb.ListUserCapabilityScopesParams{UserID: userID, Capability: capability})
	if err != nil {
		return nil, translate("ListCapabilityScopes", err)
	}
	scopes := make([]rbac.ContextRef, len(rows))
	for i, row := range rows {
		scopes[i] = rbac.ContextRef{Type: rbac.ContextType(row.ContextType)}
		if row.ContextID != nil {
			scopes[i].ID = *row.ContextID
		}
	}
	return scopes, nil
}

// ReferencedStorageKeys implements worker.KeyReporter for user avatars.
func (s queries) ReferencedStorageKeys(ctx context.Context) ([]string, error) {
	keys, err := s.q.ListReferencedAvatarStorageKeys(ctx)
	if err != nil {
		return nil, fmt.Errorf("iam.ReferencedStorageKeys: %w", err)
	}
	return keys, nil
}
