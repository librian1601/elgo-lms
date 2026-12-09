package course

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// NewSection is the input of CreateSection.
type NewSection struct {
	Title     string
	Summary   string
	IsVisible bool
}

// SectionChanges is the input of UpdateSection; nil fields are left unchanged.
type SectionChanges struct {
	Title     *string
	Summary   *string
	IsVisible *bool
}

// CreateSection appends a section to a course.
func (s *Service) CreateSection(ctx context.Context, actorID, courseID uuid.UUID, input NewSection) (Section, error) {
	section, err := normalizeSection(Section{
		CourseID: courseID, Title: input.Title, Summary: input.Summary, IsVisible: input.IsVisible,
	})
	if err != nil {
		return Section{}, err
	}
	if section.ID, err = uuid.NewV7(); err != nil {
		return Section{}, fmt.Errorf("course.CreateSection: %w", err)
	}
	err = s.editCourse(ctx, actorID, courseID, func(q Querier, _ Course) (err error) {
		section, err = q.CreateSection(ctx, section)
		return err
	})
	if err != nil {
		return Section{}, fmt.Errorf("course.CreateSection: %w", err)
	}
	return section, nil
}

// UpdateSection changes a section of a course.
func (s *Service) UpdateSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID, changes SectionChanges) (Section, error) {
	var updated Section
	err := s.editCourse(ctx, actorID, courseID, func(q Querier, _ Course) error {
		section, err := q.GetSection(ctx, courseID, sectionID)
		if err != nil {
			return err
		}
		apply(&section.Title, changes.Title)
		apply(&section.Summary, changes.Summary)
		apply(&section.IsVisible, changes.IsVisible)
		if section, err = normalizeSection(section); err != nil {
			return err
		}
		updated, err = q.UpdateSection(ctx, section)
		return err
	})
	if err != nil {
		return Section{}, fmt.Errorf("course.UpdateSection: %w", err)
	}
	return updated, nil
}

// DeleteSection removes an empty section and closes the gap in the ordering. A
// section that still has activities is refused, because they would be deleted
// with it. So is a section whose deleted activities still have student work,
// such as assignment submissions or quiz attempts: the database would delete
// that work, and grades, with the activities, and leave the files behind.
//
// The checks cannot be outrun: adding an activity needs a key share lock on the
// course row for its foreign key, which waits for the lock editCourse holds,
// and a deleted activity takes no new submissions or attempts.
func (s *Service) DeleteSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error {
	err := s.editCourse(ctx, actorID, courseID, func(q Querier, _ Course) error {
		section, err := q.GetSection(ctx, courseID, sectionID)
		if err != nil {
			return err
		}
		occupied, err := q.HasActiveActivities(ctx, sectionID)
		if err != nil {
			return err
		}
		if occupied {
			return apperr.Conflict(CodeSectionNotEmpty, "delete the activities of this section first")
		}
		kept, err := q.HasStudentRecords(ctx, sectionID)
		if err != nil {
			return err
		}
		if kept {
			return apperr.Conflict(CodeSectionHasStudentRecords,
				"activities deleted from this section still hold student submissions or quiz attempts")
		}
		if err := q.DeleteSection(ctx, courseID, sectionID); err != nil {
			return err
		}
		return q.CloseSectionGap(ctx, courseID, section.Position)
	})
	if err != nil {
		return fmt.Errorf("course.DeleteSection: %w", err)
	}
	return nil
}

// ReorderSections puts the sections of a course in the order of sectionIDs,
// which must name each of them exactly once.
func (s *Service) ReorderSections(ctx context.Context, actorID, courseID uuid.UUID, sectionIDs []uuid.UUID) ([]Section, error) {
	var sections []Section
	err := s.editCourse(ctx, actorID, courseID, func(q Querier, _ Course) error {
		current, err := q.ListSections(ctx, courseID)
		if err != nil {
			return err
		}
		if !sameSections(current, sectionIDs) {
			return apperr.Invalid("section_ids", "must list every section of the course exactly once")
		}
		if writeErr := q.ReorderSections(ctx, courseID, sectionIDs); writeErr != nil {
			return writeErr
		}
		sections, err = q.ListSections(ctx, courseID)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("course.ReorderSections: %w", err)
	}
	return sections, nil
}

// sameSections reports whether ids is a permutation of the sections.
func sameSections(sections []Section, ids []uuid.UUID) bool {
	if len(sections) != len(ids) {
		return false
	}
	remaining := make(map[uuid.UUID]bool, len(sections))
	for _, section := range sections {
		remaining[section.ID] = true
	}
	for _, id := range ids {
		if !remaining[id] {
			return false
		}
		delete(remaining, id)
	}
	return true
}
