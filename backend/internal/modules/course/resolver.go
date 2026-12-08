package course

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
	// GetCourseCategoryID returns apperr.ErrNotFound for unknown courses.
	GetCourseCategoryID(ctx context.Context, courseID uuid.UUID) (uuid.UUID, error)
	// ListCategoryAncestors returns the nearest ancestor first.
	ListCategoryAncestors(ctx context.Context, categoryID uuid.UUID) ([]uuid.UUID, error)
}

// ContextResolver implements rbac.ContextResolver for the category tree and the
// courses in it. It reads the database every time, so moving a course or a
// category changes who may act on it at once.
type ContextResolver struct {
	reader HierarchyReader
}

var _ rbac.ContextResolver = (*ContextResolver)(nil)

// NewContextResolver creates a ContextResolver.
func NewContextResolver(reader HierarchyReader) *ContextResolver {
	return &ContextResolver{reader: reader}
}

// ResolveAncestors implements rbac.ContextResolver, nearest first. Unknown and
// deleted contexts have no ancestors, which leaves only direct and system grants.
func (r *ContextResolver) ResolveAncestors(ctx context.Context, contextType rbac.ContextType, contextID uuid.UUID) ([]rbac.ContextRef, error) {
	var chain []uuid.UUID
	categoryID := contextID

	switch contextType {
	case rbac.ContextCategory:
	case rbac.ContextCourse:
		found, err := r.reader.GetCourseCategoryID(ctx, contextID)
		if errors.Is(err, apperr.ErrNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("course.ResolveAncestors: %w", err)
		}
		categoryID = found
		chain = []uuid.UUID{found}
	default:
		// Activity contexts are resolved by modules/activity, which delegates the
		// levels above to this resolver.
		return nil, nil
	}

	ancestors, err := r.reader.ListCategoryAncestors(ctx, categoryID)
	if err != nil {
		return nil, fmt.Errorf("course.ResolveAncestors: %w", err)
	}
	chain = append(chain, ancestors...)

	// Cycle guard: corrupt data must not repeat contexts or run unbounded.
	seen := map[uuid.UUID]bool{}
	if contextType == rbac.ContextCategory {
		seen[contextID] = true
	}
	refs := make([]rbac.ContextRef, 0, len(chain))
	for _, id := range chain {
		if seen[id] || len(refs) == maxCategoryDepth {
			break
		}
		seen[id] = true
		refs = append(refs, rbac.ContextRef{Type: rbac.ContextCategory, ID: id})
	}
	return refs, nil
}
