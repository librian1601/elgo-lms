package realtime

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

type fakeDeadlines struct {
	mu        sync.Mutex
	deadlines map[string]Deadline
	failures  int
}

func (f *fakeDeadlines) set(room string, deadline Deadline) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.deadlines == nil {
		f.deadlines = map[string]Deadline{}
	}
	f.deadlines[room] = deadline
}

func (f *fakeDeadlines) Deadlines(_ context.Context, rooms []string) (map[string]Deadline, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failures > 0 {
		f.failures--
		return nil, errors.New("database down")
	}
	found := map[string]Deadline{}
	for _, room := range rooms {
		if deadline, ok := f.deadlines[room]; ok {
			found[room] = deadline
		}
	}
	return found, nil
}

func checkSync(t *testing.T, msg Message, deadline time.Time) TimerSyncPayload {
	t.Helper()
	got := payload[TimerSyncPayload](t, msg)
	if !got.DeadlineAt.Equal(deadline) {
		t.Errorf("deadline_at = %s, want %s", got.DeadlineAt, deadline)
	}
	// remaining_ms and server_time describe the same instant.
	drift := deadline.Sub(msg.ServerTime) - time.Duration(got.RemainingMS)*time.Millisecond
	if got.RemainingMS > 0 && drift.Abs() > time.Millisecond {
		t.Errorf("remaining_ms = %d disagrees with server_time by %s", got.RemainingMS, drift)
	}
	return got
}

func TestTimerHeartbeat(t *testing.T) {
	t.Parallel()
	s := startServer(t, NewInMemoryBroker(), Options{}, nil)
	source := &fakeDeadlines{}
	// The interval is far longer than the test: every message below comes from
	// joining or from the deadline itself.
	if err := s.hub.StartTimerHeartbeat(t.Context(), time.Hour, source); err != nil {
		t.Fatalf("heartbeat: %v", err)
	}
	attemptID, room := uuid.New(), AttemptRoom(uuid.New())
	deadline := time.Now().Add(700 * time.Millisecond).UTC().Truncate(time.Millisecond)
	source.set(room, Deadline{AttemptID: attemptID, At: deadline})

	conn := s.connect(t, uuid.New(), room, "quiz:no-timer")
	if got := checkSync(t, expect(t, conn, TypeTimerSync), deadline); got.RemainingMS <= 0 {
		t.Fatalf("remaining_ms = %d on join", got.RemainingMS)
	}

	atExpiry := expect(t, conn, TypeTimerSync)
	if got := checkSync(t, atExpiry, deadline); got.RemainingMS != 0 {
		t.Errorf("remaining_ms = %d at expiry", got.RemainingMS)
	}
	if late := atExpiry.ServerTime.Sub(deadline); late < 0 || late > time.Second {
		t.Errorf("expiry was announced %s after the deadline", late)
	}
	force := payload[ForceSubmitPayload](t, expect(t, conn, TypeForceSubmit))
	if force.AttemptID != attemptID || force.Reason != ReasonTimeExpired {
		t.Errorf("force submit = %+v", force)
	}

	// A client reconnecting after the deadline is told again.
	late := s.connect(t, uuid.New(), room)
	checkSync(t, expect(t, late, TypeTimerSync), deadline)
	expect(t, late, TypeForceSubmit)

	// An attempt closed early says who closed it.
	closedRoom := AttemptRoom(uuid.New())
	source.set(closedRoom, Deadline{AttemptID: attemptID, At: time.Now().Add(-time.Minute), Reason: ReasonInstructor})
	closed := s.connect(t, uuid.New(), closedRoom)
	expect(t, closed, TypeTimerSync)
	if got := payload[ForceSubmitPayload](t, expect(t, closed, TypeForceSubmit)); got.Reason != ReasonInstructor {
		t.Errorf("reason = %q, want %q", got.Reason, ReasonInstructor)
	}
}

func TestTimerHeartbeatPeriodic(t *testing.T) {
	t.Parallel()
	s := startServer(t, NewInMemoryBroker(), Options{}, nil)
	room := AttemptRoom(uuid.New())
	deadline := time.Now().Add(-time.Second).UTC().Truncate(time.Millisecond)
	source := &fakeDeadlines{failures: 2}
	source.set(room, Deadline{AttemptID: uuid.New(), At: deadline})
	// Connected before the heartbeat starts.
	conn := s.connect(t, uuid.New(), room)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if err := s.hub.StartTimerHeartbeat(ctx, 20*time.Millisecond, source); err != nil {
		t.Fatalf("heartbeat: %v", err)
	}
	// It survives source errors, repeats the sync and forces submission once.
	checkSync(t, expect(t, conn, TypeTimerSync), deadline)
	expect(t, conn, TypeForceSubmit)
	for range 3 {
		expect(t, conn, TypeTimerSync)
	}

	// An extension, followed by a second expiry, forces submission again.
	extended := time.Now().Add(200 * time.Millisecond).UTC().Truncate(time.Millisecond)
	source.set(room, Deadline{AttemptID: uuid.New(), At: extended})
	for {
		msg, err := read(conn)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if msg.Type == TypeForceSubmit {
			if msg.ServerTime.Before(extended) {
				t.Errorf("forced at %s, before the extended deadline %s", msg.ServerTime, extended)
			}
			break
		}
	}

	cancel()
	eventually(t, func() bool {
		s.hub.mu.RLock()
		defer s.hub.mu.RUnlock()
		return len(s.hub.timers) == 0
	})
	if err := s.hub.StartTimerHeartbeat(t.Context(), 0, source); err == nil {
		t.Error("a zero interval was accepted")
	}
}
