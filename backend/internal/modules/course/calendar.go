package course

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// CalendarCourse describes one course visible in a user's unified calendar,
// together with whether the user can view hidden activities/sections in it.
type CalendarCourse struct {
	ID                uuid.UUID
	Code              string
	Title             string
	CanViewHidden     bool
	VisibleSectionIDs map[uuid.UUID]struct{}
}

// ListCalendarCourses resolves the courses userID participates in or teaches,
// plus each course's visible section IDs, without exposing hidden courses or
// hidden sections to learners.
func (s *Service) ListCalendarCourses(ctx context.Context, userID uuid.UUID) ([]CalendarCourse, error) {
	scopes, err := s.authorizer.Scopes(ctx, userID, CapCourseEdit)
	if err != nil {
		return nil, fmt.Errorf("course.ListCalendarCourses: %w", err)
	}
	teachingSet := make(map[uuid.UUID]struct{})
	var teachingIDs []uuid.UUID
	for _, scope := range scopes {
		if scope.Type == rbac.ContextCourse {
			if _, exists := teachingSet[scope.ID]; !exists {
				teachingSet[scope.ID] = struct{}{}
				teachingIDs = append(teachingIDs, scope.ID)
			}
		}
	}

	repo, ok := s.store.(*Repository)
	if !ok {
		return nil, fmt.Errorf("course.ListCalendarCourses: repository unavailable")
	}

	rows, err := repo.q.ListCalendarCoursesForUser(ctx, sqlcdb.ListCalendarCoursesForUserParams{
		UserID:            userID,
		TeachingCourseIds: teachingIDs,
	})
	if err != nil {
		return nil, fmt.Errorf("course.ListCalendarCourses: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}

	courseIDs := make([]uuid.UUID, len(rows))
	out := make([]CalendarCourse, len(rows))
	for i, row := range rows {
		courseIDs[i] = row.ID
		_, canEdit := teachingSet[row.ID]
		if !canEdit {
			canEdit = row.CreatedBy == userID
		}
		if !canEdit {
			allowed, canErr := s.authorizer.Can(ctx, userID, CapCourseEdit, rbac.ContextCourse, &row.ID)
			if canErr != nil {
				return nil, fmt.Errorf("course.ListCalendarCourses: %w", canErr)
			}
			canEdit = allowed
		}
		out[i] = CalendarCourse{
			ID:                row.ID,
			Code:              row.Code,
			Title:             row.Title,
			CanViewHidden:     canEdit,
			VisibleSectionIDs: make(map[uuid.UUID]struct{}),
		}
	}

	sectionRows, err := repo.q.ListVisibleSectionIDsByCourses(ctx, courseIDs)
	if err != nil {
		return nil, fmt.Errorf("course.ListCalendarCourses: visible sections: %w", err)
	}
	byCourse := make(map[uuid.UUID]int, len(out))
	for i := range out {
		byCourse[out[i].ID] = i
	}
	for _, sec := range sectionRows {
		if idx, exists := byCourse[sec.CourseID]; exists {
			out[idx].VisibleSectionIDs[sec.ID] = struct{}{}
		}
	}
	return out, nil
}

// ListActiveCourseParticipantIDs returns active enrolled users (students and
// staff) of a live course, used by modules/notification.
func (r *Repository) ListActiveCourseParticipantIDs(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := r.q.ListActiveCourseParticipantIDs(ctx, courseID)
	if err != nil {
		return nil, fmt.Errorf("course.ListActiveCourseParticipantIDs: %w", err)
	}
	return ids, nil
}
