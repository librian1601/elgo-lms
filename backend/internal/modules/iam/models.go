package iam

import (
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// User is an account. PasswordHash never leaves this module.
type User struct {
	ID           uuid.UUID
	Email        string
	Username     string
	FullName     string
	PasswordHash string
	IsActive     bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// UserSummary is the part of an account other modules may see.
type UserSummary struct {
	ID       uuid.UUID
	Email    string
	Username string
	FullName string
	IsActive bool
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
