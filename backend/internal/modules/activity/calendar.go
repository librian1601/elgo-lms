package activity

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
)

// CalendarActivity is the lightweight activity projection consumed by
// modules/calendar via an adapter (zero cross-module SQL).
type CalendarActivity struct {
	ID        uuid.UUID
	CourseID  uuid.UUID
	SectionID uuid.UUID
	Kind      string
	Title     string
	Summary   string
	IsVisible bool
}

// ListActivitiesForCalendar returns live activities of the given courses and
// kinds. Visibility filtering per course is applied by the caller.
func (r *Repository) ListActivitiesForCalendar(ctx context.Context, courseIDs []uuid.UUID, kinds []string) ([]CalendarActivity, error) {
	if len(courseIDs) == 0 || len(kinds) == 0 {
		return nil, nil
	}
	rows, err := r.q.ListActivitiesForCalendar(ctx, sqlcdb.ListActivitiesForCalendarParams{
		CourseIds: courseIDs,
		Kinds:     kinds,
	})
	if err != nil {
		return nil, fmt.Errorf("activity.ListActivitiesForCalendar: %w", err)
	}
	out := make([]CalendarActivity, len(rows))
	for i, row := range rows {
		out[i] = CalendarActivity{
			ID:        row.ID,
			CourseID:  row.CourseID,
			SectionID: row.SectionID,
			Kind:      row.Kind,
			Title:     row.Title,
			Summary:   row.Summary,
			IsVisible: row.IsVisible,
		}
	}
	return out, nil
}
