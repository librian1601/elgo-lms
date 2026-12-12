package iam

import (
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// Authentication methods. Other methods (LDAP, OAuth 2, ...) are not
// configured on this server.
const (
	// AuthManual signs in with the account's password.
	AuthManual = "manual"
	// AuthNoLogin never signs in; the account exists for its records.
	AuthNoLogin = "nologin"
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
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// IsActive reports whether the account is not suspended.
func (u User) IsActive() bool { return !u.Suspended }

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
