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
