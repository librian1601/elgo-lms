package course

import (
	"context"
	"fmt"
)

// CatalogCounts are the sizes of the public catalog.
type CatalogCounts struct {
	Courses    int64
	Categories int64
}

// CountPublicCatalog counts the courses and categories a visitor can find.
func (r *Repository) CountPublicCatalog(ctx context.Context) (CatalogCounts, error) {
	row, err := r.q.CountPublicCatalog(ctx)
	if err != nil {
		return CatalogCounts{}, fmt.Errorf("course.CountPublicCatalog: %w", err)
	}
	return CatalogCounts{Courses: row.Courses, Categories: row.Categories}, nil
}
