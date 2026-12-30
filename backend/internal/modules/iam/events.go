package iam

import (
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// Names of the events published by this module.
const (
	EventUserCreated  = "iam.user_created"
	EventRoleAssigned = "iam.role_assigned"
	EventRoleRevoked  = "iam.role_revoked"

	EventEmailVerified          = "iam.email_verified"
	EventRegistrationApproved   = "iam.registration_approved"
	EventRegistrationRejected   = "iam.registration_rejected"
	EventVerificationRequested  = "iam.verification_requested"
	EventPasswordResetRequested = "iam.password_reset_requested"
	EventPasswordResetCompleted = "iam.password_reset_completed"

	EventUserSuspended       = "iam.user_suspended"
	EventUserActivated       = "iam.user_activated"
	EventUserDeleted         = "iam.user_deleted"
	EventUserPasswordChanged = "iam.user_password_changed" // #nosec G101 -- an event name, not a password
	EventUserSignInChanged   = "iam.user_sign_in_changed"
	EventSMTPSettingsUpdated = "iam.smtp_settings_updated"
	EventAuthSettingsUpdated = "iam.auth_settings_updated"
)

// UserCreated is published after an account was created. ActorID is nil for
// accounts created by a system process.
type UserCreated struct {
	UserID     uuid.UUID
	Email      string
	Username   string
	ActorID    *uuid.UUID
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (UserCreated) EventName() string { return EventUserCreated }

// RoleChange describes a granted or revoked role.
type RoleChange struct {
	AssignmentID uuid.UUID
	UserID       uuid.UUID
	RoleID       uuid.UUID
	RoleSlug     string
	ContextType  rbac.ContextType
	ContextID    *uuid.UUID
	ActorID      *uuid.UUID
	OccurredAt   time.Time
}

// RoleAssigned is published after a role was granted.
type RoleAssigned struct{ RoleChange }

// EventName implements eventbus.Event.
func (RoleAssigned) EventName() string { return EventRoleAssigned }

// RoleRevoked is published after a role was taken away.
type RoleRevoked struct{ RoleChange }

// EventName implements eventbus.Event.
func (RoleRevoked) EventName() string { return EventRoleRevoked }

// EmailVerified is published after the owner of an address confirmed it. The
// account can sign in unless ApprovalStatus is still pending.
type EmailVerified struct {
	UserID         uuid.UUID
	ApprovalStatus string
	OccurredAt     time.Time
}

// EventName implements eventbus.Event.
func (EmailVerified) EventName() string { return EventEmailVerified }

// RegistrationDecision describes what an administrator decided about a
// registration.
type RegistrationDecision struct {
	UserID     uuid.UUID
	ActorID    uuid.UUID
	OccurredAt time.Time
}

// RegistrationApproved is published after a registration was approved.
type RegistrationApproved struct{ RegistrationDecision }

// EventName implements eventbus.Event.
func (RegistrationApproved) EventName() string { return EventRegistrationApproved }

// RegistrationRejected is published after a registration was rejected.
type RegistrationRejected struct{ RegistrationDecision }

// EventName implements eventbus.Event.
func (RegistrationRejected) EventName() string { return EventRegistrationRejected }

// VerificationRequested is published whenever someone asks for another
// verification email, whether or not Email belongs to an account. It changes
// nothing itself: Service.SendRequestedVerification handles it.
type VerificationRequested struct{ Email string }

// EventName implements eventbus.Event.
func (VerificationRequested) EventName() string { return EventVerificationRequested }

// PasswordResetRequested is published whenever someone asks for a password
// reset email, whether or not Email belongs to an eligible account.
// Service.SendRequestedPasswordReset handles it asynchronously to prevent
// timing-based account enumeration.
type PasswordResetRequested struct{ Email string }

// EventName implements eventbus.Event.
func (PasswordResetRequested) EventName() string { return EventPasswordResetRequested }

// PasswordResetCompleted is published after a user successfully resets their
// password using a single-use reset token.
type PasswordResetCompleted struct {
	UserID     uuid.UUID
	OccurredAt time.Time
}

// EventName implements eventbus.Event.
func (PasswordResetCompleted) EventName() string { return EventPasswordResetCompleted }

// AccountChange describes what an administrator did to an account. Name and
// Email are those of the account, which may be deleted by now.
type AccountChange struct {
	UserID     uuid.UUID
	Name       string
	Email      string
	ActorID    uuid.UUID
	OccurredAt time.Time
}

// UserSuspended is published after an administrator suspended an account.
type UserSuspended struct{ AccountChange }

// EventName implements eventbus.Event.
func (UserSuspended) EventName() string { return EventUserSuspended }

// UserActivated is published after an administrator lifted a suspension.
type UserActivated struct{ AccountChange }

// EventName implements eventbus.Event.
func (UserActivated) EventName() string { return EventUserActivated }

// UserDeleted is published after an administrator deleted an account.
type UserDeleted struct{ AccountChange }

// EventName implements eventbus.Event.
func (UserDeleted) EventName() string { return EventUserDeleted }

// UserPasswordChanged is published after an administrator set the password of
// an account.
type UserPasswordChanged struct{ AccountChange }

// EventName implements eventbus.Event.
func (UserPasswordChanged) EventName() string { return EventUserPasswordChanged }

// UserSignInChanged is published after an administrator changed how an account
// signs in: its email, its method, or whether it must choose a new password.
type UserSignInChanged struct {
	AccountChange
	ChangedFields []string
}

// EventName implements eventbus.Event.
func (UserSignInChanged) EventName() string { return EventUserSignInChanged }

// SMTPSettingsUpdated is published after the mail server settings were saved.
// ChangedFields names the fields, a new password among them, never their values.
type SMTPSettingsUpdated struct {
	Enabled       bool
	Host          string
	Port          int
	Encryption    string
	ChangedFields []string
	ActorID       uuid.UUID
	OccurredAt    time.Time
}

// EventName implements eventbus.Event.
func (SMTPSettingsUpdated) EventName() string { return EventSMTPSettingsUpdated }

// Areas of the settings of registration and sign-in.
const (
	AreaRegistration = "registration"
	AreaGoogle       = "google"
	AreaOIDC         = "oidc"
	AreaLDAP         = "ldap"
	AreaCAS          = "cas"
)

// AuthAreaChange says which fields of one area changed, never their values.
type AuthAreaChange struct {
	Area          string
	ChangedFields []string
	// Enabled reports whether the provider, or open registration, is on now.
	Enabled bool
	// Host is where the provider runs, without credentials, if it has its own.
	Host string
}

// AuthSettingsUpdated is published after the settings of registration and
// sign-in were saved, with the areas in which something changed.
type AuthSettingsUpdated struct {
	RegistrationMode string
	Changes          []AuthAreaChange
	ActorID          uuid.UUID
	OccurredAt       time.Time
}

// EventName implements eventbus.Event.
func (AuthSettingsUpdated) EventName() string { return EventAuthSettingsUpdated }
