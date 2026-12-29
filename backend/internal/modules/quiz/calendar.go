package quiz

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
)

// CalendarItem is a quiz open/close window projection for modules/calendar.
type CalendarItem struct {
	ActivityID   uuid.UUID
	Instructions string
	OpenAt       *time.Time
	CloseAt      *time.Time
}

// ListForCalendar returns quizzes among activityIDs whose open_at or close_at
// falls within [fromAt, toAt].
func (r *Repository) ListForCalendar(ctx context.Context, activityIDs []uuid.UUID, fromAt, toAt time.Time) ([]CalendarItem, error) {
	if len(activityIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q.ListQuizzesForCalendar(ctx, sqlcdb.ListQuizzesForCalendarParams{
		ActivityIds: activityIDs,
		FromAt:      fromAt.UTC(),
		ToAt:        toAt.UTC(),
	})
	if err != nil {
		return nil, fmt.Errorf("quiz.ListForCalendar: %w", err)
	}
	out := make([]CalendarItem, len(rows))
	for i, row := range rows {
		var openAt, closeAt *time.Time
		if row.OpenAt != nil {
			t := row.OpenAt.UTC()
			openAt = &t
		}
		if row.CloseAt != nil {
			t := row.CloseAt.UTC()
			closeAt = &t
		}
		out[i] = CalendarItem{
			ActivityID:   row.ActivityID,
			Instructions: row.Instructions,
			OpenAt:       openAt,
			CloseAt:      closeAt,
		}
	}
	return out, nil
}
