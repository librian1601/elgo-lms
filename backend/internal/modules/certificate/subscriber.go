package certificate

import (
	"context"
	"fmt"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/modules/completion"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
)

// Bus is the subscription surface of *eventbus.Bus.
type Bus interface {
	Subscribe(name string, handler eventbus.Handler) (unsubscribe func())
}

// Subscribe issues certificates when students complete their course.
func (s *Service) Subscribe(bus Bus) (unsubscribe func()) {
	return bus.Subscribe(completion.EventCourseCompleted, s.onCourseCompleted)
}

func (s *Service) onCourseCompleted(ctx context.Context, event eventbus.Event) error {
	completed, ok := event.(completion.CourseCompleted)
	if !ok {
		return fmt.Errorf("certificate: unexpected payload %T for %s", event, event.EventName())
	}
	if s.settleDelay > 0 {
		timer := time.NewTimer(s.settleDelay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return fmt.Errorf("certificate.onCourseCompleted: %w", ctx.Err())
		}
	}
	if err := s.issueAutomatically(ctx, completed.CourseID, completed.UserID); err != nil {
		return fmt.Errorf("certificate.onCourseCompleted: %w", err)
	}
	return nil
}
