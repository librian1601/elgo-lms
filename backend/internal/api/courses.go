package api

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
)

// CourseReader is the part of the course module the adapter needs.
type CourseReader interface {
	GetCourse(ctx context.Context, id uuid.UUID) (course.Course, error)
	ListSections(ctx context.Context, courseID uuid.UUID) ([]course.Section, error)
}

// CourseSections adapts the course module to the activity.Courses the activity
// module asks for, so that neither module depends on the other's types.
type CourseSections struct {
	courses CourseReader
}

var _ activity.Courses = CourseSections{}

// NewCourseSections creates a CourseSections.
func NewCourseSections(courses CourseReader) CourseSections {
	return CourseSections{courses: courses}
}

// CourseSections implements activity.Courses.
func (c CourseSections) CourseSections(ctx context.Context, courseID uuid.UUID) ([]activity.Section, error) {
	// A deleted course has no sections to list, so ask for the course itself.
	if _, err := c.courses.GetCourse(ctx, courseID); err != nil {
		return nil, fmt.Errorf("api.CourseSections: %w", err)
	}
	found, err := c.courses.ListSections(ctx, courseID)
	if err != nil {
		return nil, fmt.Errorf("api.CourseSections: %w", err)
	}
	sections := make([]activity.Section, len(found))
	for i, section := range found {
		sections[i] = activity.Section{ID: section.ID, Position: section.Position, IsVisible: section.IsVisible}
	}
	return sections, nil
}
