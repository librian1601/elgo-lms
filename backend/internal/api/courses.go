package api

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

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

// SectionActivityLister is the part of the activity module SectionRecords needs.
type SectionActivityLister interface {
	SectionActivityIDs(ctx context.Context, tx pgx.Tx, sectionID uuid.UUID) ([]uuid.UUID, error)
}

// SubmissionChecker is the part of the assignment module SectionRecords needs.
type SubmissionChecker interface {
	HaveSubmissions(ctx context.Context, tx pgx.Tx, assignmentIDs []uuid.UUID) (bool, error)
}

// AttemptChecker is the part of the quiz module SectionRecords needs.
type AttemptChecker interface {
	HaveAttempts(ctx context.Context, tx pgx.Tx, quizIDs []uuid.UUID) (bool, error)
}

// ThreadChecker is the part of the forum module SectionRecords needs.
type ThreadChecker interface {
	HaveThreads(ctx context.Context, tx pgx.Tx, forumIDs []uuid.UUID) (bool, error)
}

// ChoiceResponseChecker is the part of the choice module SectionRecords needs.
type ChoiceResponseChecker interface {
	HaveResponses(ctx context.Context, tx pgx.Tx, choiceIDs []uuid.UUID) (bool, error)
}

// AttendanceRecordChecker is the part of the attendance module SectionRecords needs.
type AttendanceRecordChecker interface {
	HaveRecords(ctx context.Context, tx pgx.Tx, attendanceIDs []uuid.UUID) (bool, error)
}

// SectionRecords gives the course module the course.StudentRecords it asks for
// before deleting a section. Each module answers for its own tables, in the
// transaction of the course module: activity lists the activities of the
// section, deleted ones included, and assignment, quiz, forum, choice and
// attendance look for student records among them.
type SectionRecords struct {
	activities  SectionActivityLister
	submissions SubmissionChecker
	attempts    AttemptChecker
	threads     ThreadChecker
	choices     ChoiceResponseChecker
	attendance  AttendanceRecordChecker
}

var _ course.StudentRecords = SectionRecords{}

// NewSectionRecords creates a SectionRecords.
func NewSectionRecords(activities SectionActivityLister, submissions SubmissionChecker, attempts AttemptChecker,
	threads ThreadChecker, choices ChoiceResponseChecker, attendance AttendanceRecordChecker) SectionRecords {
	return SectionRecords{
		activities: activities, submissions: submissions, attempts: attempts,
		threads: threads, choices: choices, attendance: attendance,
	}
}

// HasStudentRecords implements course.StudentRecords. An id of another kind of
// activity matches nothing, so the ids need no sorting by kind.
func (r SectionRecords) HasStudentRecords(ctx context.Context, tx pgx.Tx, sectionID uuid.UUID) (bool, error) {
	ids, err := r.activities.SectionActivityIDs(ctx, tx, sectionID)
	if err != nil {
		return false, fmt.Errorf("api.HasStudentRecords: %w", err)
	}
	if len(ids) == 0 {
		return false, nil
	}
	found, err := r.submissions.HaveSubmissions(ctx, tx, ids)
	if err != nil {
		return false, fmt.Errorf("api.HasStudentRecords: %w", err)
	}
	if found {
		return true, nil
	}
	if found, err = r.attempts.HaveAttempts(ctx, tx, ids); err != nil {
		return false, fmt.Errorf("api.HasStudentRecords: %w", err)
	}
	if found {
		return true, nil
	}
	if found, err = r.threads.HaveThreads(ctx, tx, ids); err != nil {
		return false, fmt.Errorf("api.HasStudentRecords: %w", err)
	}
	if found {
		return true, nil
	}
	if found, err = r.choices.HaveResponses(ctx, tx, ids); err != nil {
		return false, fmt.Errorf("api.HasStudentRecords: %w", err)
	}
	if found {
		return true, nil
	}
	if found, err = r.attendance.HaveRecords(ctx, tx, ids); err != nil {
		return false, fmt.Errorf("api.HasStudentRecords: %w", err)
	}
	return found, nil
}
