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
