package attendance

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
)

// CalendarSession is an attendance session projection for modules/calendar.
type CalendarSession struct {
	SessionID   uuid.UUID
	ActivityID  uuid.UUID
	Title       string
	Description string
	StartsAt    time.Time
	EndsAt      time.Time
}

// ListForCalendar returns live attendance sessions among activityIDs overlapping
// [fromAt, toAt].
func (r *Repository) ListForCalendar(ctx context.Context, activityIDs []uuid.UUID, fromAt, toAt time.Time) ([]CalendarSession, error) {
	if len(activityIDs) == 0 {
		return nil, nil
	}
	rows, err := r.queries.ListAttendanceSessionsForCalendar(ctx, sqlcdb.ListAttendanceSessionsForCalendarParams{
		ActivityIds: activityIDs,
		FromAt:      fromAt.UTC(),
		ToAt:        toAt.UTC(),
	})
	if err != nil {
		return nil, fmt.Errorf("attendance.ListForCalendar: %w", err)
	}
	out := make([]CalendarSession, len(rows))
	for i, row := range rows {
		out[i] = CalendarSession{
			SessionID:   row.ID,
			ActivityID:  row.ActivityID,
			Title:       row.Title,
			Description: row.Description,
			StartsAt:    row.StartsAt.UTC(),
			EndsAt:      row.EndsAt.UTC(),
		}
	}
	return out, nil
}
