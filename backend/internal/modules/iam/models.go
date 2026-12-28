package iam

import (
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/mailer"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// Authentication methods. Other methods (LDAP, CAS, ...) are not configured on
// this server.
const (
	// AuthManual signs in with the account's password.
	AuthManual = "manual"
	// AuthNoLogin never signs in; the account exists for its records.
	AuthNoLogin = "nologin"
	// AuthEmail signs in with the account's password too; its owner registered
	// it with an email address.
	AuthEmail = "email"
	// AuthOAuth2 signs in with Google. The account has a random password that
	// nobody knows, until one is set for it. Accounts of the other methods may be
	// linked to Google as well, and keep their method.
	AuthOAuth2 = "oauth2"
)

// ProviderGoogle is the provider of every OAuthIdentity so far.
const ProviderGoogle = "google"

// Whether an administrator let an account in. Only registrations are ever
// anything but approved.
const (
	ApprovalApproved = "approved"
	ApprovalPending  = "pending"
	ApprovalRejected = "rejected"
)

// Who may register an account.
const (
	RegistrationClosed   = "closed"
	RegistrationOpen     = "open"
	RegistrationApproval = "approval"
)

// Who may see an account's email address.
const (
	EmailVisibleToCourseParticipants = "course_participants"
	EmailHidden                      = "hidden"
	EmailVisibleToEveryone           = "everyone"
)

// User is an account. PasswordHash never leaves this module.
type User struct {
	ID        uuid.UUID
	Email     string
	Username  string
	FirstName string
	LastName  string
	// FullName is derived by the database from FirstName and LastName.
	FullName            string
	PasswordHash        string
	AuthMethod          string
	Suspended           bool
	ForcePasswordChange bool
	EmailVisibility     string
	// AvatarKey is the storage key of the user's picture, or empty.
	AvatarKey         string
	AvatarDescription string
	// EmailVerifiedAt is nil until the address of a registration is confirmed.
	EmailVerifiedAt *time.Time
	ApprovalStatus  string
	// ApprovedBy and ApprovedAt are nil unless an administrator approved a
	// registration.
	ApprovedBy *uuid.UUID
	ApprovedAt *time.Time
	// RejectionReason is what the administrator who rejected it wrote, or empty.
	RejectionReason string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// IsActive reports whether the account is not suspended.
func (u User) IsActive() bool { return !u.Suspended }

// EmailVerified reports whether the user's address was confirmed.
func (u User) EmailVerified() bool { return u.EmailVerifiedAt != nil }

// UserQuery selects a page of users.
type UserQuery struct {
	// Search is a part of the email, username or full name, or empty.
	Search string
	// ApprovalStatus is empty for every status.
	ApprovalStatus string
	Limit, Offset  int
}

// UserPage is a page of users.
type UserPage struct {
	Users []User
	// Total counts the matches on all pages.
	Total int64
	// PendingApprovals counts the registrations waiting for approval, whatever
	// the query was.
	PendingApprovals int64
}

// EmailVerificationToken is the stored side of a verification link.
type EmailVerificationToken struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	TokenHash string
	ExpiresAt time.Time
}

// PasswordResetToken is the stored side of a password reset link.
type PasswordResetToken struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	TokenHash string
	ExpiresAt time.Time
}

// SMTPSettings is how the server sends email.
type SMTPSettings struct {
	Enabled    bool
	Host       string
	Port       int
	Encryption mailer.Encryption
	Username   string
	// PasswordSealed is encrypted by secretbox, or nil without a password.
	PasswordSealed []byte
	FromName       string
	FromAddress    string
	UpdatedAt      time.Time
}

// addressed reports whether the settings name a server and a sender.
func (s SMTPSettings) addressed() bool { return s.Host != "" && s.FromAddress != "" }

// Configured reports whether the server sends email.
func (s SMTPSettings) Configured() bool { return s.Enabled && s.addressed() }

// SMTPChanges is the input of UpdateSMTPSettings. It replaces every setting but
// the password.
type SMTPChanges struct {
	Enabled    bool
	Host       string
	Port       int
	Encryption string
	Username   string
	// Password is kept as it is when empty.
	Password      string
	ClearPassword bool
	FromName      string
	FromAddress   string
}

// SMTPTestResult is the outcome of a test email. Reason and ServerReply explain
// a failure.
type SMTPTestResult struct {
	Success     bool
	Reason      mailer.Reason
	ServerReply string
}

// AuthSettings is who may register an account, and how users sign in with
// Google.
type AuthSettings struct {
	RegistrationMode string
	// AllowedEmailDomains are in lower case; empty allows every domain.
	AllowedEmailDomains []string
	GoogleOAuthEnabled  bool
	GoogleClientID      string
	// GoogleSecretSealed is the client secret, encrypted by secretbox, or nil.
	GoogleSecretSealed []byte
	UpdatedAt          time.Time
}

// AuthConfig is AuthSettings with what of them works.
type AuthConfig struct {
	AuthSettings
	// SMTPConfigured reports whether registrations by email can be verified.
	SMTPConfigured bool
	// GoogleConfigured reports whether users can sign in with Google.
	GoogleConfigured bool
	// GoogleRedirectURI is the redirect URI to register at Google.
	GoogleRedirectURI string
}

// AuthSettingsChanges is the input of UpdateAuthSettings. It replaces the
// registration settings; of the others, it changes those that are given.
type AuthSettingsChanges struct {
	RegistrationMode    string
	AllowedEmailDomains []string
	GoogleOAuthEnabled  *bool
	GoogleClientID      *string
	// GoogleClientSecret is kept as it is when empty.
	GoogleClientSecret      string
	ClearGoogleClientSecret bool
}

// OAuthIdentity links an account to its account at a provider.
type OAuthIdentity struct {
	ID       uuid.UUID
	UserID   uuid.UUID
	Provider string
	// Subject identifies the account at the provider for good.
	Subject string
	// Email is what the provider last reported. It identifies nobody.
	Email string
}

// Registration is the input of Register.
type Registration struct {
	FirstName string
	LastName  string
	Username  string
	Email     string
	Password  string
}

// ApprovalResult is the outcome of approving or rejecting a registration.
type ApprovalResult struct {
	User User
	// EmailNotified reports whether the mail server took the email to the user.
	EmailNotified bool
}

// UserProfile holds the optional details of an account. An account whose
// profile was never saved has DefaultProfile.
type UserProfile struct {
	City string
	// Country is an ISO 3166-1 alpha-2 code, or empty.
	Country string
	// Timezone is an IANA time zone name.
	Timezone          string
	PreferredLanguage string
	// Description is sanitized HTML.
	Description       string
	FirstNamePhonetic string
	LastNamePhonetic  string
	MiddleName        string
	AlternateName     string
	IDNumber          string
	Institution       string
	Department        string
	Phone             string
	MobilePhone       string
	Address           string
}

// Profile defaults, as the user_profiles columns have them.
const (
	DefaultTimezone          = "Asia/Jakarta"
	DefaultPreferredLanguage = "id"
)

// DefaultProfile is the profile of an account that never saved one.
func DefaultProfile() UserProfile {
	return UserProfile{Timezone: DefaultTimezone, PreferredLanguage: DefaultPreferredLanguage}
}

// UserSummary is the part of an account other modules may see. From
// Service.ListUserSummaries, Email is empty when the user hides it from the
// caller.
type UserSummary struct {
	ID        uuid.UUID
	Email     string
	Username  string
	FullName  string
	AvatarURL string
	IsActive  bool
}

// SummaryRecord is a stored UserSummary, with the user's EmailVisibility.
type SummaryRecord struct {
	UserSummary
	EmailVisibility string
}

// Role is a named set of capabilities.
type Role struct {
	ID          uuid.UUID
	Slug        string
	Name        string
	Description string
	IsSystem    bool
}

// RoleAssignment grants a role to a user in a context.
type RoleAssignment struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	RoleID      uuid.UUID
	RoleSlug    string
	RoleName    string
	ContextType rbac.ContextType
	ContextID   *uuid.UUID
	CreatedAt   time.Time
}

// RefreshToken is one link of a rotation chain; all links share a family.
type RefreshToken struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	FamilyID     uuid.UUID
	TokenHash    string
	UserAgent    string
	IPAddress    string
	ExpiresAt    time.Time
	RevokedAt    *time.Time
	ReplacedByID *uuid.UUID
}
