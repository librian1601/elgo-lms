package lesson

import (
	"context"
	"fmt"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
)

// Bus is the part of *eventbus.Bus that Subscribe needs.
type Bus interface {
	Subscribe(name string, handler eventbus.Handler) (unsubscribe func())
}

// Subscribe registers the module on the bus: when a lesson comes back from the
// recycle bin, it is announced again with its grades, since the gradebook
// dropped its column when it was deleted. The returned function removes the
// subscription.
func (s *Service) Subscribe(bus Bus) (unsubscribe func()) {
	return bus.Subscribe(activity.EventActivityRestored, s.onActivityRestored)
}

func (s *Service) onActivityRestored(ctx context.Context, event eventbus.Event) error {
	restored, ok := event.(activity.ActivityRestored)
	if !ok {
		return fmt.Errorf("lesson: unexpected payload %T for %s", event, event.EventName())
	}
	if restored.Kind != KindLesson {
		return nil
	}
	var found access
	var err error
	if found.activity, err = s.activities.Find(ctx, restored.ActivityID); err != nil {
		return fmt.Errorf("lesson.onActivityRestored: %w", err)
	}
	if found.settings, err = s.store.GetSettings(ctx, restored.ActivityID); err != nil {
		return fmt.Errorf("lesson.onActivityRestored: %w", err)
	}
	attempts, err := s.store.ListAllAttempts(ctx, restored.ActivityID)
	if err != nil {
		return fmt.Errorf("lesson.onActivityRestored: %w", err)
	}
	s.publish(ctx, s.createdEvent(found.activity, found.settings))
	// Nobody was graded anew: the grades keep the time of their attempts.
	for _, grade := range gradeEverybody(found, attempts, nil) {
		s.publish(ctx, grade)
	}
	return nil
}
