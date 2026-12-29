package completion

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
)

// finishTimeout bounds saving and announcing a completion, which outlive the
// request that caused them.
const finishTimeout = 10 * time.Second

// detach returns a context that the end of a request does not cancel. Learners
// often leave the page the moment they complete an activity, which ends the
// request; the completion must still be saved and announced as a whole.
func detach(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), finishTimeout)
}

// EventCourseCompleted is the name of CourseCompleted.
const EventCourseCompleted = "completion.course_completed"

// CourseCompleted is published after a learner completed the last tracked
// activity of a course. It can be published more than once for the same learner,
// for example when an activity is reopened and completed again, or when two
// activities are completed at the same moment: subscribers must be idempotent.
type CourseCompleted struct {
	CourseID uuid.UUID
	UserID   uuid.UUID
	// CompletedAt is when the last tracked activity was completed.
	CompletedAt time.Time
	OccurredAt  time.Time
}

// EventName implements eventbus.Event.
func (CourseCompleted) EventName() string { return EventCourseCompleted }

// Publisher publishes domain events. *eventbus.Bus implements it.
type Publisher interface {
	PublishAsync(ctx context.Context, event eventbus.Event) error
}

// CourseCompletedAt returns when userID completed the last tracked activity of
// courseID, or nil while the course is not complete for them. A course is
// complete when it tracks completion, has at least one tracked activity that the
// learner can see, and each of those is completed. It checks no permission of a
// caller: it is for other modules, not for handlers.
func (s *Service) CourseCompletedAt(ctx context.Context, courseID, userID uuid.UUID) (*time.Time, error) {
	settings, err := s.courses.Settings(ctx, courseID)
	if err != nil {
		return nil, fmt.Errorf("completion.CourseCompletedAt: %w", err)
	}
	if !settings.CompletionEnabled {
		return nil, nil
	}
	visible, err := s.activities.ListVisible(ctx, userID, courseID)
	if errors.Is(err, apperr.ErrForbidden) {
		// They can no longer open the course, so they cannot complete it.
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("completion.CourseCompletedAt: %w", err)
	}
	ids := make([]uuid.UUID, len(visible))
	for i, act := range visible {
		ids[i] = act.ID
	}
	rules, err := s.store.ListRules(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("completion.CourseCompletedAt: %w", err)
	}
	states, err := s.store.ListUserCompletions(ctx, userID, ids)
	if err != nil {
		return nil, fmt.Errorf("completion.CourseCompletedAt: %w", err)
	}
	return completedAt(rules, states), nil
}

// completedAt returns the latest completion of the activities that rules track,
// or nil unless there is one and all of them are completed.
func completedAt(rules []Rule, states []State) *time.Time {
	byActivity := make(map[uuid.UUID]State, len(states))
	for _, state := range states {
		byActivity[state.ActivityID] = state
	}
	var latest *time.Time
	for _, rule := range rules {
		if rule.Mode == ModeNone {
			continue
		}
		state, ok := byActivity[rule.ActivityID]
		if !ok || state.Status != StatusCompleted {
			return nil
		}
		at := state.UpdatedAt
		if state.CompletedAt != nil {
			at = *state.CompletedAt
		}
		if latest == nil || at.After(*latest) {
			latest = &at
		}
	}
	return latest
}

// announceCourseCompletion publishes CourseCompleted if the activity userID just
// completed was the last one of the course. The activity stays completed when
// this fails, so failures are logged and not returned.
func (s *Service) announceCourseCompletion(ctx context.Context, courseID, userID uuid.UUID) {
	if s.publisher == nil {
		return
	}
	at, err := s.CourseCompletedAt(ctx, courseID, userID)
	if err != nil {
		s.logger.ErrorContext(ctx, "check course completion",
			slog.String("course_id", courseID.String()), slog.String("user_id", userID.String()), slog.Any("error", err))
		return
	}
	if at == nil {
		return
	}
	event := CourseCompleted{CourseID: courseID, UserID: userID, CompletedAt: *at, OccurredAt: s.now().UTC()}
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.ErrorContext(ctx, "publish event",
			slog.String("event", event.EventName()), slog.Any("error", err))
	}
}
