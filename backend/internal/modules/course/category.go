package course

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// NewCategory is the input of CreateCategory.
type NewCategory struct {
	ParentID    *uuid.UUID
	Name        string
	Slug        string
	Description string
	SortOrder   int
	IsVisible   bool
}

// CategoryChanges is the input of UpdateCategory; nil fields are left unchanged.
type CategoryChanges struct {
	// Move requests ParentID as the new parent; nil then means the top level.
	Move     bool
	ParentID *uuid.UUID

	Name        *string
	Slug        *string
	Description *string
	SortOrder   *int
	IsVisible   *bool
}

// ListCategories returns the visible categories in display order. With
// includeHidden, a category manager also gets the hidden ones they manage.
func (s *Service) ListCategories(ctx context.Context, viewerID *uuid.UUID, includeHidden bool) ([]Category, error) {
	if includeHidden {
		if viewerID == nil {
			return nil, fmt.Errorf("course.ListCategories: %w", apperr.ErrUnauthorized)
		}
		scopes, err := s.authorizer.Scopes(ctx, *viewerID, CapCategoryManage)
		if err != nil {
			return nil, fmt.Errorf("course.ListCategories: %w", err)
		}
		if len(scopes) == 0 {
			return nil, fmt.Errorf("course.ListCategories: %w", apperr.ErrForbidden)
		}
	}

	categories, err := s.store.ListCategories(ctx)
	if err != nil {
		return nil, fmt.Errorf("course.ListCategories: %w", err)
	}
	hidden := hiddenCategories(categories)

	visible := make([]Category, 0, len(categories))
	for _, category := range categories {
		if hidden[category.ID] {
			if !includeHidden {
				continue
			}
			allowed, err := s.authorizer.Can(ctx, *viewerID, CapCategoryManage, rbac.ContextCategory, &category.ID)
			if err != nil {
				return nil, fmt.Errorf("course.ListCategories: %w", err)
			}
			if !allowed {
				continue
			}
		}
		visible = append(visible, category)
	}
	return visible, nil
}

// hiddenCategories marks categories that are hidden or lie below a hidden one.
func hiddenCategories(categories []Category) map[uuid.UUID]bool {
	byID := make(map[uuid.UUID]Category, len(categories))
	for _, category := range categories {
		byID[category.ID] = category
	}
	hidden := make(map[uuid.UUID]bool)
	for _, category := range categories {
		current := category
		for range maxCategoryDepth {
			if !current.IsVisible {
				hidden[category.ID] = true
				break
			}
			if current.ParentID == nil {
				break
			}
			parent, ok := byID[*current.ParentID]
			if !ok {
				break
			}
			current = parent
		}
	}
	return hidden
}

// CreateCategory adds a category. The caller needs category:manage in the parent.
func (s *Service) CreateCategory(ctx context.Context, actorID uuid.UUID, input NewCategory) (Category, error) {
	sortOrder, err := int32Value("sort_order", input.SortOrder, -1<<31)
	if err != nil {
		return Category{}, err
	}
	category, err := normalizeCategory(Category{
		ParentID: input.ParentID, Name: input.Name, Slug: input.Slug,
		Description: input.Description, SortOrder: sortOrder, IsVisible: input.IsVisible,
	})
	if err != nil {
		return Category{}, err
	}
	if category.ParentID != nil && *category.ParentID == uuid.Nil {
		return Category{}, apperr.Invalid("parent_id", "unknown category")
	}
	if err = s.requireInCategory(ctx, actorID, category.ParentID, CapCategoryManage); err != nil {
		return Category{}, fmt.Errorf("course.CreateCategory: %w", err)
	}
	if category.ID, err = uuid.NewV7(); err != nil {
		return Category{}, fmt.Errorf("course.CreateCategory: %w", err)
	}

	err = s.store.InTx(ctx, func(q Querier) error {
		if lockErr := q.LockCategoryTree(ctx); lockErr != nil {
			return lockErr
		}
		if category.ParentID != nil {
			if placeErr := checkPlacement(ctx, q, category.ID, *category.ParentID); placeErr != nil {
				return placeErr
			}
		}
		category, err = q.CreateCategory(ctx, category)
		return err
	})
	if err != nil {
		return Category{}, fmt.Errorf("course.CreateCategory: %w", err)
	}
	return category, nil
}

// checkPlacement verifies that categoryID, with everything below it, may become
// a child of parentID. The caller holds the tree lock.
func checkPlacement(ctx context.Context, q Querier, categoryID, parentID uuid.UUID) error {
	if parentID == categoryID {
		return apperr.Invalid("parent_id", "a category cannot be its own parent")
	}
	_, err := q.LockCategoryForShare(ctx, parentID)
	if errors.Is(err, apperr.ErrNotFound) {
		return apperr.Invalid("parent_id", "unknown category")
	}
	if err != nil {
		return err
	}
	ancestors, err := q.ListCategoryAncestors(ctx, parentID)
	if err != nil {
		return err
	}
	if slices.Contains(ancestors, categoryID) {
		return apperr.Invalid("parent_id", "a category cannot move below its own subcategory")
	}
	height, err := q.CategorySubtreeHeight(ctx, categoryID)
	if err != nil {
		return err
	}
	// The parent's chain, then the category, then what hangs below it.
	if len(ancestors)+1+1+height > maxCategoryDepth {
		return apperr.Invalid("parent_id", "the category tree would be too deep")
	}
	return nil
}

// UpdateCategory changes or moves a category. Moving needs category:manage both
// on the category and at its destination.
func (s *Service) UpdateCategory(ctx context.Context, actorID, categoryID uuid.UUID, changes CategoryChanges) (Category, error) {
	current, err := s.store.GetCategory(ctx, categoryID)
	if err != nil {
		return Category{}, fmt.Errorf("course.UpdateCategory: %w", err)
	}
	if err = s.requireInCategory(ctx, actorID, &categoryID, CapCategoryManage); err != nil {
		return Category{}, fmt.Errorf("course.UpdateCategory: %w", err)
	}
	moving := changes.Move && !sameID(changes.ParentID, current.ParentID)
	if moving {
		if changes.ParentID != nil && *changes.ParentID == uuid.Nil {
			return Category{}, apperr.Invalid("parent_id", "unknown category")
		}
		if err = s.requireInCategory(ctx, actorID, changes.ParentID, CapCategoryManage); err != nil {
			return Category{}, fmt.Errorf("course.UpdateCategory: %w", err)
		}
	}
	var sortOrder *int32
	if changes.SortOrder != nil {
		value, rangeErr := int32Value("sort_order", *changes.SortOrder, -1<<31)
		if rangeErr != nil {
			return Category{}, rangeErr
		}
		sortOrder = &value
	}

	var updated Category
	err = s.store.InTx(ctx, func(q Querier) (txErr error) {
		if moving {
			if txErr = q.LockCategoryTree(ctx); txErr != nil {
				return txErr
			}
		}
		category, txErr := q.LockCategoryForUpdate(ctx, categoryID)
		if txErr != nil {
			return txErr
		}
		if moving {
			// The permission checks assumed this parent.
			if !sameID(category.ParentID, current.ParentID) {
				return fmt.Errorf("category was moved concurrently: %w", apperr.ErrConflict)
			}
			if changes.ParentID != nil {
				if txErr = checkPlacement(ctx, q, categoryID, *changes.ParentID); txErr != nil {
					return txErr
				}
			}
			category.ParentID = changes.ParentID
		}
		apply(&category.Name, changes.Name)
		apply(&category.Slug, changes.Slug)
		apply(&category.Description, changes.Description)
		apply(&category.SortOrder, sortOrder)
		apply(&category.IsVisible, changes.IsVisible)
		if category, txErr = normalizeCategory(category); txErr != nil {
			return txErr
		}
		updated, txErr = q.UpdateCategory(ctx, category)
		return txErr
	})
	if err != nil {
		return Category{}, fmt.Errorf("course.UpdateCategory: %w", err)
	}
	return updated, nil
}

// DeleteCategory soft deletes an empty category.
func (s *Service) DeleteCategory(ctx context.Context, actorID, categoryID uuid.UUID) error {
	if _, err := s.store.GetCategory(ctx, categoryID); err != nil {
		return fmt.Errorf("course.DeleteCategory: %w", err)
	}
	if err := s.requireInCategory(ctx, actorID, &categoryID, CapCategoryManage); err != nil {
		return fmt.Errorf("course.DeleteCategory: %w", err)
	}
	err := s.store.InTx(ctx, func(q Querier) error {
		if err := q.LockCategoryTree(ctx); err != nil {
			return err
		}
		// Waits for courses being placed here, so that the counts see them.
		if _, err := q.LockCategoryForUpdate(ctx, categoryID); err != nil {
			return err
		}
		children, err := q.CountSubcategories(ctx, categoryID)
		if err != nil {
			return err
		}
		courses, err := q.CountCoursesInCategory(ctx, categoryID)
		if err != nil {
			return err
		}
		if children > 0 || courses > 0 {
			return fmt.Errorf("category has %d subcategories and %d courses: %w", children, courses, apperr.ErrConflict)
		}
		return q.SoftDeleteCategory(ctx, categoryID)
	})
	if err != nil {
		return fmt.Errorf("course.DeleteCategory: %w", err)
	}
	return nil
}

// apply overwrites target when a change was requested.
func apply[T any](target, change *T) {
	if change != nil {
		*target = *change
	}
}

func sameID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
