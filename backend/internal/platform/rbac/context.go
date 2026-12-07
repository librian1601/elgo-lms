// Package rbac is the context-scoped capability engine. A capability granted in a
// context also applies to everything below it:
// system -> category -> course -> activity.
package rbac

import (
	"context"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// ContextType is a level of the context hierarchy.
type ContextType string

// The context levels, from the root downwards.
const (
	ContextSystem   ContextType = "system"
	ContextCategory ContextType = "category"
	ContextCourse   ContextType = "course"
	ContextActivity ContextType = "activity"
)

// ContextRef identifies one context. The system context has the nil UUID.
type ContextRef struct {
	Type ContextType `json:"type"`
	ID   uuid.UUID   `json:"id"`
}

// NewContextRef validates a context: the system context takes no ID and every
// other context requires one.
func NewContextRef(contextType ContextType, contextID *uuid.UUID) (ContextRef, error) {
	switch contextType {
	case ContextSystem:
		if contextID != nil {
			return ContextRef{}, apperr.Invalid("context_id", "must be empty for the system context")
		}
		return ContextRef{Type: ContextSystem}, nil
	case ContextCategory, ContextCourse, ContextActivity:
		if contextID == nil || *contextID == uuid.Nil {
			return ContextRef{}, apperr.Invalid("context_id", "is required for this context type")
		}
		return ContextRef{Type: contextType, ID: *contextID}, nil
	default:
		return ContextRef{}, apperr.Invalid("context_type", "must be system, category, course or activity")
	}
}

// ContextResolver reports the contexts that contain a context. The modules that
// own the hierarchy implement it, which keeps this package away from their
// tables. The system context is implied and need not be returned.
type ContextResolver interface {
	ResolveAncestors(ctx context.Context, contextType ContextType, contextID uuid.UUID) ([]ContextRef, error)
}

// NoAncestors is the resolver used while no module provides a hierarchy: every
// context inherits from the system context only.
type NoAncestors struct{}

// ResolveAncestors implements ContextResolver.
func (NoAncestors) ResolveAncestors(context.Context, ContextType, uuid.UUID) ([]ContextRef, error) {
	return nil, nil
}
