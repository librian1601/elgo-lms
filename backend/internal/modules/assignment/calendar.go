package assignment

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
)

// CalendarItem is an assignment due-date projection for modules/calendar.
type CalendarItem struct {
	ActivityID   uuid.UUID
	Instructions string
	DueAt        time.Time
}

// ListForCalendar returns assignments among activityIDs whose due_at falls
// within [fromAt, toAt].
func (r *Repository) ListForCalendar(ctx context.Context, activityIDs []uuid.UUID, fromAt, toAt time.Time) ([]CalendarItem, error) {
	if len(activityIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q.ListAssignmentsForCalendar(ctx, sqlcdb.ListAssignmentsForCalendarParams{
		ActivityIds: activityIDs,
		FromAt:      fromAt.UTC(),
		ToAt:        toAt.UTC(),
	})
	if err != nil {
		return nil, fmt.Errorf("assignment.ListForCalendar: %w", err)
	}
	out := make([]CalendarItem, 0, len(rows))
	for _, row := range rows {
		if row.DueAt == nil {
			continue
		}
		out = append(out, CalendarItem{
			ActivityID:   row.ActivityID,
			Instructions: row.Instructions,
			DueAt:        row.DueAt.UTC(),
		})
	}
	return out, nil
}
