package api

// The counts of the public home page. Each comes from the module that owns the
// data; the site module only sees the numbers.

import (
	"context"
	"fmt"

	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/modules/site"
)

// CatalogCounter is satisfied by *course.Repository.
type CatalogCounter interface {
	CountPublicCatalog(ctx context.Context) (course.CatalogCounts, error)
}

// PeopleCounter is satisfied by *iam.Repository.
type PeopleCounter interface {
	CountPeopleByRole(ctx context.Context) (iam.PeopleCounts, error)
}

type institutionCounter struct {
	catalog CatalogCounter
	people  PeopleCounter
}

// NewInstitutionCounter adapts the course and iam modules to
// site.InstitutionCounter.
func NewInstitutionCounter(catalog CatalogCounter, people PeopleCounter) site.InstitutionCounter {
	return institutionCounter{catalog: catalog, people: people}
}

// CountInstitution implements site.InstitutionCounter.
func (c institutionCounter) CountInstitution(ctx context.Context) (site.InstitutionCounts, error) {
	catalog, err := c.catalog.CountPublicCatalog(ctx)
	if err != nil {
		return site.InstitutionCounts{}, fmt.Errorf("api.CountInstitution: %w", err)
	}
	people, err := c.people.CountPeopleByRole(ctx)
	if err != nil {
		return site.InstitutionCounts{}, fmt.Errorf("api.CountInstitution: %w", err)
	}
	return site.InstitutionCounts{
		Courses: catalog.Courses, Categories: catalog.Categories,
		Students: people.Students, Instructors: people.Instructors,
	}, nil
}
