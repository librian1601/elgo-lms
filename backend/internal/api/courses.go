package api

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/assignment"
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

var (
	_ activity.Courses        = CourseSections{}
	_ assignment.CourseLimits = CourseSections{}
)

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

// CourseMaxUploadBytes implements activity.Courses and assignment.CourseLimits.
func (c CourseSections) CourseMaxUploadBytes(ctx context.Context, courseID uuid.UUID) (int64, error) {
	found, err := c.courses.GetCourse(ctx, courseID)
	if err != nil {
		return 0, fmt.Errorf("api.CourseMaxUploadBytes: %w", err)
	}
	return found.MaxUploadBytes, nil
}

// IsCourseOpen implements activity.Courses.
func (c CourseSections) IsCourseOpen(ctx context.Context, courseID uuid.UUID) (bool, error) {
	found, err := c.courses.GetCourse(ctx, courseID)
	if err != nil {
		return false, fmt.Errorf("api.IsCourseOpen: %w", err)
	}
	return found.Open(), nil
}
