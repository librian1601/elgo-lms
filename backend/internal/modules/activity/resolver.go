package activity

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// HierarchyReader is the persistence the resolver needs.
type HierarchyReader interface {
	// GetActivityCourseID returns apperr.ErrNotFound for unknown activities.
	GetActivityCourseID(ctx context.Context, activityID uuid.UUID) (uuid.UUID, error)
}

// ContextResolver implements rbac.ContextResolver for the whole hierarchy: it
// places an activity in its course and leaves everything above, and every other
// context type, to the resolver of the course module.
type ContextResolver struct {
	reader  HierarchyReader
	courses rbac.ContextResolver
}

var _ rbac.ContextResolver = (*ContextResolver)(nil)

// NewContextResolver creates a ContextResolver on top of courses.
func NewContextResolver(reader HierarchyReader, courses rbac.ContextResolver) *ContextResolver {
	return &ContextResolver{reader: reader, courses: courses}
}

// ResolveAncestors implements rbac.ContextResolver, nearest first. Unknown and
// deleted activities have no ancestors.
func (r *ContextResolver) ResolveAncestors(ctx context.Context, contextType rbac.ContextType, contextID uuid.UUID) ([]rbac.ContextRef, error) {
	if contextType != rbac.ContextActivity {
		return r.courses.ResolveAncestors(ctx, contextType, contextID)
	}
	courseID, err := r.reader.GetActivityCourseID(ctx, contextID)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("activity.ResolveAncestors: %w", err)
	}
	above, err := r.courses.ResolveAncestors(ctx, rbac.ContextCourse, courseID)
	if err != nil {
		return nil, fmt.Errorf("activity.ResolveAncestors: %w", err)
	}
	return append([]rbac.ContextRef{{Type: rbac.ContextCourse, ID: courseID}}, above...), nil
}
