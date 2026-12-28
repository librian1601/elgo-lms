package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"go.uber.org/goleak"
)

func TestRoomRegistrationAndTracking(t *testing.T) {
	t.Parallel()
	s := startServer(t, NewInMemoryBroker(), Options{}, nil)
	alice, bob := uuid.New(), uuid.New()
	quiz := QuizRoom(uuid.New())
	aliceAttempt, bobAttempt := AttemptRoom(uuid.New()), AttemptRoom(uuid.New())

	first := s.connect(t, alice, aliceAttempt, quiz)
	second := s.connect(t, alice, quiz)
	third := s.connect(t, bob, bobAttempt, quiz)

	assert := func(t *testing.T, room string, count int, users ...uuid.UUID) {
		t.Helper()
		slices.SortFunc(users, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
		eventually(t, func() bool { return s.hub.ConnectionCount(room) == count })
		if got := s.hub.ConnectedUsers(room); !slices.Equal(got, users) {
			t.Errorf("ConnectedUsers(%s) = %v, want %v", room, got, users)
		}
	}
	assert(t, quiz, 3, alice, bob)
	assert(t, aliceAttempt, 1, alice)
	if got := s.hub.TotalConnections(); got != 3 {
		t.Errorf("TotalConnections = %d, want 3", got)
	}

	for _, conn := range []*websocket.Conn{first, third} {
		if err := conn.Close(websocket.StatusNormalClosure, ""); err != nil {
			t.Fatalf("close: %v", err)
		}
	}
	assert(t, quiz, 1, alice)
	assert(t, aliceAttempt, 0)
	assert(t, bobAttempt, 0)
	eventually(t, func() bool { return s.hub.TotalConnections() == 1 })

	publish(t, s.hub, quiz, "still here")
	expectText(t, second, "still here")
}

func TestFanOut(t *testing.T) {
	t.Parallel()
	broker := NewInMemoryBroker()
	a := startServer(t, broker, Options{}, nil)
	b := startServer(t, broker, Options{}, nil)

	alice, bob := uuid.New(), uuid.New()
	quiz := QuizRoom(uuid.New())
	aliceAttempt, bobAttempt := AttemptRoom(uuid.New()), AttemptRoom(uuid.New())
	// Alice has two tabs on different instances.
	tabOne := a.connect(t, alice, aliceAttempt, quiz)
	tabTwo := b.connect(t, alice, aliceAttempt, quiz)
	other := b.connect(t, bob, bobAttempt, quiz)

	tests := []struct {
		name string
		room string
		want []*websocket.Conn
	}{
		{name: "quiz room reaches everybody", room: quiz, want: []*websocket.Conn{tabOne, tabTwo, other}},
		{name: "attempt room reaches every tab", room: aliceAttempt, want: []*websocket.Conn{tabOne, tabTwo}},
		{name: "attempt room is private", room: bobAttempt, want: []*websocket.Conn{other}},
	}
	// Sequential: the cases share connections.
	for _, tt := range tests {
		publish(t, a.hub, tt.room, tt.name)
		for _, conn := range tt.want {
			expectText(t, conn, tt.name)
		}
	}
	// Nothing else arrived: the next message everybody sees is the sentinel.
	publish(t, b.hub, quiz, "end")
	for _, conn := range []*websocket.Conn{tabOne, tabTwo, other} {
		expectText(t, conn, "end")
	}
}

func TestForceSubmit(t *testing.T) {
	t.Parallel()
	s := startServer(t, NewInMemoryBroker(), Options{}, nil)
	attemptID := uuid.New()
	room := AttemptRoom(attemptID)
	conn := s.connect(t, uuid.New(), room)

	if err := s.hub.ForceSubmit(t.Context(), room, attemptID, ReasonInstructor); err != nil {
		t.Fatalf("ForceSubmit: %v", err)
	}
	msg := expect(t, conn, TypeForceSubmit)
	got := payload[ForceSubmitPayload](t, msg)
	if msg.Room != room || got.AttemptID != attemptID || got.Reason != ReasonInstructor {
		t.Errorf("force submit = %s %+v", msg.Room, got)
	}
	if err := s.hub.Publish(t.Context(), "bad room*", Message{Type: TypeError}); err == nil {
		t.Error("Publish accepted an invalid room name")
	}
}

func TestDeliverDropsSlowConsumerWithoutBlocking(t *testing.T) {
	t.Parallel()

	hub := NewHub(NewInMemoryBroker(), discard, Options{SendBuffer: 2})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), waitFor)
		defer cancel()
		if err := hub.Close(ctx); err != nil {
			t.Errorf("close hub: %v", err)
		}
	})
	select {
	case <-hub.Ready():
	case <-time.After(waitFor):
		t.Fatal("hub never became ready")
	}

	room := QuizRoom(uuid.New())
	writeCancelled := false
	slow := &client{
		hub:         hub,
		info:        ConnInfo{ID: uuid.New(), UserID: uuid.New(), Rooms: []string{room}},
		logger:      discard,
		send:        make(chan outboundFrame, 2),
		done:        make(chan struct{}),
		cancelWrite: func() { writeCancelled = true },
	}
	fast := &client{
		hub:    hub,
		info:   ConnInfo{ID: uuid.New(), UserID: uuid.New(), Rooms: []string{room}},
		logger: discard,
		send:   make(chan outboundFrame, 8),
		done:   make(chan struct{}),
	}
	if !hub.register(slow) || !hub.register(fast) {
		t.Fatal("register failed")
	}
	t.Cleanup(func() {
		hub.unregister(slow)
		hub.unregister(fast)
	})

	// Nothing ever drains slow.send; if deliver blocked on a full send buffer,
	// the third deliver call would deadlock deterministically.
	for i := range 4 {
		hub.deliver(room, fmt.Appendf(nil, "msg-%d", i))
	}

	select {
	case <-slow.done:
	default:
		t.Fatal("slow consumer was not dropped after overflowing SendBuffer")
	}
	if slow.closeCode != websocket.StatusTryAgainLater || !slow.forceClose || !writeCancelled {
		t.Errorf("slow drop state = code:%v force:%v writeCancelled:%v", slow.closeCode, slow.forceClose, writeCancelled)
	}

	// Healthy consumer received every broadcast in order without being blocked.
	for i := range 4 {
		select {
		case got := <-fast.send:
			if want := fmt.Sprintf("msg-%d", i); string(got.data) != want {
				t.Errorf("fast[%d] = %q, want %q", i, got.data, want)
			}
		default:
			t.Fatalf("fast missing message %d", i)
		}
	}
	select {
	case <-fast.done:
		t.Error("healthy consumer was unexpectedly closed")
	default:
	}
}

func TestSlowConsumerIsDroppedWithoutBlockingOthers(t *testing.T) {
	t.Parallel()
	// WriteTimeout is intentionally far longer than waitFor (5s): if the slow
	// consumer's stalled write or close handshake blocked broadcast or teardown,
	// fast reads or the connection-count check below would time out at waitFor.
	s := startServer(t, NewInMemoryBroker(), Options{SendBuffer: 4, WriteTimeout: 30 * time.Second}, nil)
	room := QuizRoom(uuid.New())
	s.connect(t, uuid.New(), room) // never reads again
	fast := s.connect(t, uuid.New(), room)
	fast.SetReadLimit(1 << 20)

	// Far more than the loopback socket buffers hold, so the slow writer stalls
	// and overflows SendBuffer while the healthy client keeps up.
	big := strings.Repeat("x", 512<<10)
	const messages = 64
	for i := range messages {
		publish(t, s.hub, room, fmt.Sprintf("%d %s", i, big))
		expectText(t, fast, fmt.Sprintf("%d ", i))
	}

	// The slow consumer is actively dropped and unregistered well before the
	// 30s WriteTimeout, leaving only the healthy connection in the room.
	eventually(t, func() bool { return s.hub.ConnectionCount(room) == 1 })

	publish(t, s.hub, room, "after-drop")
	expectText(t, fast, "after-drop")
}

func TestClientMessages(t *testing.T) {
	t.Parallel()
	attemptID, questionID := uuid.New(), uuid.New()
	room := AttemptRoom(attemptID)
	savedAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	s := startServer(t, NewInMemoryBroker(), Options{}, nil)
	var mu sync.Mutex
	var observed []MessageType
	s.hub.SetHooks(Hooks{
		OnMessage: func(_ context.Context, _ ConnInfo, msg Message) {
			mu.Lock()
			defer mu.Unlock()
			observed = append(observed, msg.Type)
		},
		OnAutosave: func(_ context.Context, _ ConnInfo, msg Message) (AutosaveAckPayload, error) {
			switch string(msg.Payload) {
			case `"reject"`:
				return AutosaveAckPayload{}, &ClientError{Code: "attempt_closed", Message: "too late"}
			case `"fail"`:
				return AutosaveAckPayload{}, errors.New("pq: secret detail")
			case `"panic"`:
				panic("boom")
			}
			return AutosaveAckPayload{QuestionID: questionID, Seq: 7, SavedAt: savedAt}, nil
		},
	})
	conn := s.connect(t, uuid.New(), room)

	tests := []struct {
		name     string
		send     string
		want     MessageType
		wantCode string
	}{
		{name: "ping", send: `{"type":"ping"}`, want: TypePong},
		{name: "autosave", send: `{"type":"autosave","room":"` + room + `","payload":{}}`, want: TypeAutosaveAck},
		{name: "rejected autosave", send: `{"type":"autosave","payload":"reject"}`, want: TypeError, wantCode: "attempt_closed"},
		{name: "failed autosave", send: `{"type":"autosave","payload":"fail"}`, want: TypeError, wantCode: CodeInternal},
		{name: "panicking autosave", send: `{"type":"autosave","payload":"panic"}`, want: TypeError, wantCode: CodeInternal},
		{name: "foreign room", send: `{"type":"autosave","room":"attempt:other"}`, want: TypeError, wantCode: CodeForbidden},
		{name: "unknown type", send: `{"type":"nope"}`, want: TypeError, wantCode: CodeBadMessage},
		{name: "server-only type", send: `{"type":"exam.force_submit"}`, want: TypeError, wantCode: CodeBadMessage},
		{name: "not JSON", send: `hello`, want: TypeError, wantCode: CodeBadMessage},
		{name: "unknown presence", send: `{"type":"presence.event","payload":{"event":"x"}}`, want: TypeError, wantCode: CodeBadMessage},
	}
	// Sequential: the cases share one connection.
	for _, tt := range tests {
		send(t, conn, tt.send)
		msg := expect(t, conn, tt.want)
		switch tt.want {
		case TypeError:
			got := payload[ErrorPayload](t, msg)
			if got.Code != tt.wantCode || strings.Contains(got.Message, "secret") {
				t.Errorf("%s: error = %+v, want code %s", tt.name, got, tt.wantCode)
			}
		case TypeAutosaveAck:
			got := payload[AutosaveAckPayload](t, msg)
			if got.QuestionID != questionID || got.Seq != 7 || !got.SavedAt.Equal(savedAt) {
				t.Errorf("%s: ack = %+v", tt.name, got)
			}
		}
	}

	send(t, conn, `{"type":"presence.event","payload":{"event":"tab_hidden"}}`)
	send(t, conn, `{"type":"ping"}`)
	expect(t, conn, TypePong)
	mu.Lock()
	defer mu.Unlock()
	if !slices.Contains(observed, TypePresence) {
		t.Errorf("OnMessage saw %v, want a presence event", observed)
	}
}

func TestAutosaveWithoutHandlerIsNotAcknowledged(t *testing.T) {
	t.Parallel()
	s := startServer(t, NewInMemoryBroker(), Options{}, nil)
	conn := s.connect(t, uuid.New(), AttemptRoom(uuid.New()))
	send(t, conn, `{"type":"autosave","payload":{}}`)
	if got := payload[ErrorPayload](t, expect(t, conn, TypeError)); got.Code != CodeUnsupported {
		t.Errorf("code = %s, want %s", got.Code, CodeUnsupported)
	}
}

func TestConnectionHooks(t *testing.T) {
	t.Parallel()
	s := startServer(t, NewInMemoryBroker(), Options{}, nil)
	connected, disconnected := make(chan ConnInfo, 1), make(chan ConnInfo, 1)
	s.hub.SetHooks(Hooks{
		OnConnect:    func(_ context.Context, conn ConnInfo) { connected <- conn },
		OnDisconnect: func(_ context.Context, conn ConnInfo) { disconnected <- conn },
	})
	userID, room := uuid.New(), AttemptRoom(uuid.New())
	conn := s.connect(t, userID, room)
	if err := conn.Close(websocket.StatusNormalClosure, ""); err != nil {
		t.Fatalf("close: %v", err)
	}
	for name, events := range map[string]chan ConnInfo{"OnConnect": connected, "OnDisconnect": disconnected} {
		select {
		case info := <-events:
			if info.UserID != userID || !slices.Equal(info.Rooms, []string{room}) || info.ID == uuid.Nil {
				t.Errorf("%s: info = %+v", name, info)
			}
		case <-time.After(waitFor):
			t.Fatalf("%s was not called", name)
		}
	}
}

func TestReadLimit(t *testing.T) {
	t.Parallel()
	s := startServer(t, NewInMemoryBroker(), Options{ReadLimit: 128}, nil)
	conn := s.connect(t, uuid.New(), AttemptRoom(uuid.New()))
	send(t, conn, `{"type":"ping","payload":"`+strings.Repeat("x", 256)+`"}`)
	if code := closeCode(t, conn); code != websocket.StatusMessageTooBig {
		t.Errorf("close code = %d, want %d", code, websocket.StatusMessageTooBig)
	}
	eventually(t, func() bool { return s.hub.TotalConnections() == 0 })
}

func TestUnresponsiveConnectionIsReaped(t *testing.T) {
	t.Parallel()
	// PongTimeout leaves ample headroom for -race + parallel scheduler jitter on
	// the responsive loopback peer while still reaping the dead peer quickly.
	s := startServer(t, NewInMemoryBroker(),
		Options{PingInterval: 50 * time.Millisecond, PongTimeout: 500 * time.Millisecond}, nil)
	room := AttemptRoom(uuid.New())
	responsiveUser := uuid.New()
	unresponsiveUser := uuid.New()

	disconnected := make(chan uuid.UUID, 2)
	s.hub.SetHooks(Hooks{
		OnDisconnect: func(_ context.Context, conn ConnInfo) {
			disconnected <- conn.UserID
		},
	})

	var reaped atomic.Bool
	pongsAfterReap := make(chan struct{}, 8)
	s.hub.setOnPing(func(conn ConnInfo, err error) {
		if conn.UserID == responsiveUser && err == nil && reaped.Load() {
			select {
			case pongsAfterReap <- struct{}{}:
			default:
			}
		}
	})

	// Responsive client keeps an active Read loop so coder/websocket immediately
	// answers server ping frames while allowing live application-frame checks.
	responsive := s.connect(t, responsiveUser, room)
	readCtx, cancelRead := context.WithCancel(t.Context())
	responsiveMsgs := make(chan Message, 8)
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		for {
			_, data, err := responsive.Read(readCtx)
			if err != nil {
				return
			}
			var msg Message
			if json.Unmarshal(data, &msg) == nil {
				select {
				case responsiveMsgs <- msg:
				case <-readCtx.Done():
					return
				}
			}
		}
	}()
	t.Cleanup(func() {
		cancelRead()
		if closeErr := responsive.CloseNow(); closeErr != nil {
			t.Logf("close responsive client: %v", closeErr)
		}
		<-readDone
	})

	// Unresponsive client connects, consumes "connected", then stops reading.
	s.connect(t, unresponsiveUser, room)

	select {
	case dropped := <-disconnected:
		if dropped != unresponsiveUser {
			t.Fatalf("disconnected user = %s, want unresponsive user %s", dropped, unresponsiveUser)
		}
	case <-time.After(waitFor):
		t.Fatal("unresponsive connection was not reaped in time")
	}
	reaped.Store(true)

	eventually(t, func() bool { return s.hub.ConnectionCount(room) == 1 })
	if got := s.hub.ConnectedUsers(room); !slices.Equal(got, []uuid.UUID{responsiveUser}) {
		t.Fatalf("ConnectedUsers = %v, want [%s]", got, responsiveUser)
	}

	// Synchronize deterministically on 3 subsequent server ping/pong cycles for
	// the responsive connection rather than relying on a wall-clock sleep.
	for cycle := range 3 {
		select {
		case <-pongsAfterReap:
		case dropped := <-disconnected:
			t.Fatalf("responsive connection %s was dropped on keepalive cycle %d", dropped, cycle+1)
		case <-time.After(waitFor):
			t.Fatalf("responsive connection did not finish keepalive cycle %d in time", cycle+1)
		}
	}

	// Confirm the responsive peer still exchanges application messages cleanly.
	send(t, responsive, `{"type":"ping"}`)
	select {
	case msg := <-responsiveMsgs:
		if msg.Type != TypePong {
			t.Fatalf("got %s, want %s", msg.Type, TypePong)
		}
	case <-time.After(waitFor):
		t.Fatal("responsive connection did not receive pong")
	}

	if got := s.hub.ConnectionCount(room); got != 1 {
		t.Errorf("ConnectionCount = %d: the responsive client was dropped", got)
	}
}

// Not parallel: it compares the goroutines before and after.
func TestCloseDrainsWithoutLeaks(t *testing.T) {
	before := goleak.IgnoreCurrent()
	t.Run("close", func(t *testing.T) {
		s := startServer(t, NewInMemoryBroker(), Options{}, nil)
		saving, release := make(chan struct{}), make(chan struct{})
		var hookErr error
		s.hub.SetHooks(Hooks{OnAutosave: func(ctx context.Context, _ ConnInfo, _ Message) (AutosaveAckPayload, error) {
			close(saving)
			<-release
			hookErr = ctx.Err()
			return AutosaveAckPayload{}, nil
		}})
		if err := s.hub.StartTimerHeartbeat(t.Context(), time.Hour, &fakeDeadlines{}); err != nil {
			t.Fatalf("heartbeat: %v", err)
		}

		var conns []*websocket.Conn
		for range 5 {
			conns = append(conns, s.connect(t, uuid.New(), AttemptRoom(uuid.New())))
		}
		send(t, conns[0], `{"type":"autosave"}`)
		<-saving

		codes := make(chan websocket.StatusCode, len(conns))
		for _, conn := range conns {
			go func() {
				for {
					if _, err := read(conn); err != nil {
						codes <- websocket.CloseStatus(err)
						return
					}
				}
			}()
		}

		closed := make(chan error, 1)
		go func() { closed <- s.hub.Close(context.Background()) }()
		for range conns {
			if code := <-codes; code != websocket.StatusGoingAway {
				t.Errorf("close code = %d, want %d", code, websocket.StatusGoingAway)
			}
		}
		select {
		case err := <-closed:
			t.Fatalf("Close returned %v while an autosave was running", err)
		case <-time.After(100 * time.Millisecond):
		}
		close(release)
		if err := <-closed; err != nil {
			t.Fatalf("Close: %v", err)
		}
		if hookErr != nil {
			t.Errorf("shutdown cancelled the running autosave: %v", hookErr)
		}
		if got := s.hub.TotalConnections(); got != 0 {
			t.Errorf("TotalConnections = %d after Close", got)
		}
		if err := s.hub.Publish(t.Context(), "quiz:x", Message{Type: TypeError}); !errors.Is(err, ErrClosed) {
			t.Errorf("Publish after Close = %v, want ErrClosed", err)
		}
		if err := s.hub.Close(t.Context()); err != nil {
			t.Errorf("second Close: %v", err)
		}
		_, status, err := dial(t, s.url("quiz:x"), bearer(uuid.New()))
		if status != http.StatusServiceUnavailable {
			t.Errorf("dial after Close = %v, want 503", err)
		}
	})
	goleak.VerifyNone(t, before)
}

func TestCloseGivesUpWhenContextEnds(t *testing.T) {
	t.Parallel()
	hub := NewHub(NewInMemoryBroker(), discard, Options{HookTimeout: time.Minute})
	s := serveHub(t, hub, nil)
	saving := make(chan struct{})
	cancelled := make(chan struct{})
	hub.SetHooks(Hooks{OnAutosave: func(ctx context.Context, _ ConnInfo, _ Message) (AutosaveAckPayload, error) {
		close(saving)
		<-ctx.Done()
		close(cancelled)
		return AutosaveAckPayload{}, ctx.Err()
	}})
	conn := s.connect(t, uuid.New(), AttemptRoom(uuid.New()))
	send(t, conn, `{"type":"autosave"}`)
	<-saving

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if err := hub.Close(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Close = %v, want deadline exceeded", err)
	}
	select {
	case <-cancelled:
	case <-time.After(waitFor):
		t.Fatal("the running hook was not cancelled")
	}
	if err := hub.Close(t.Context()); err != nil {
		t.Fatalf("drain: %v", err)
	}
}
