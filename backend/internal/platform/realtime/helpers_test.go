package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"go.uber.org/goleak"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

const (
	testOrigin = "http://localhost:5173"
	waitFor    = 5 * time.Second
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

// fakeAuth treats the access token as the user ID.
type fakeAuth struct{}

func (fakeAuth) Authenticate(_ context.Context, token string) (uuid.UUID, error) {
	userID, err := uuid.Parse(token)
	if err != nil {
		return uuid.Nil, apperr.ErrUnauthorized
	}
	return userID, nil
}

type fakeTickets struct {
	mu      sync.Mutex
	tickets map[string]uuid.UUID
}

func (f *fakeTickets) Issue(_ context.Context, userID uuid.UUID) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ticket := uuid.NewString()
	f.tickets[ticket] = userID
	return ticket, nil
}

func (f *fakeTickets) Redeem(_ context.Context, ticket string) (uuid.UUID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	userID, ok := f.tickets[ticket]
	if !ok {
		return uuid.Nil, apperr.ErrUnauthorized
	}
	delete(f.tickets, ticket)
	return userID, nil
}

// roomRules refuses the rooms it lists.
type roomRules map[string]bool

func (r roomRules) AuthorizeRoom(_ context.Context, _ uuid.UUID, room string) error {
	if r[room] {
		return apperr.ErrForbidden
	}
	return nil
}

type testServer struct {
	hub     *Hub
	server  *httptest.Server
	tickets *fakeTickets
}

func startServer(t *testing.T, broker Broker, opts Options, rules roomRules) *testServer {
	t.Helper()
	return serveHub(t, NewHub(broker, discard, opts), rules)
}

func serveHub(t *testing.T, hub *Hub, rules roomRules) *testServer {
	t.Helper()
	tickets := &fakeTickets{tickets: map[string]uuid.UUID{}}
	handler, err := NewHandler(hub, HandlerConfig{
		AllowedOrigin: testOrigin, Rooms: rules, Tokens: fakeAuth{}, Tickets: tickets,
	})
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), waitFor)
		defer cancel()
		if err := hub.Close(ctx); err != nil {
			t.Errorf("close hub: %v", err)
		}
		server.Close()
	})
	select {
	case <-hub.Ready():
	case <-time.After(waitFor):
		t.Fatal("hub never became ready")
	}
	return &testServer{hub: hub, server: server, tickets: tickets}
}

func (s *testServer) url(rooms ...string) string {
	return s.server.URL + "?" + url.Values{"room": rooms}.Encode()
}

// dial returns the HTTP status of the handshake, or 0 without a response.
func dial(t *testing.T, target string, header http.Header, protocols ...string) (*websocket.Conn, int, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), waitFor)
	defer cancel()
	conn, response, err := websocket.Dial(ctx, target,
		&websocket.DialOptions{HTTPHeader: header, Subprotocols: protocols})
	status := 0
	if response != nil {
		status = response.StatusCode
		// After an upgrade there is no body to close.
		if response.Body != nil {
			if closeErr := response.Body.Close(); closeErr != nil {
				t.Logf("close body: %v", closeErr)
			}
		}
	}
	if err == nil {
		t.Cleanup(func() {
			// The test or the server may have closed it already.
			if closeErr := conn.CloseNow(); closeErr != nil {
				t.Logf("close client: %v", closeErr)
			}
		})
	}
	return conn, status, err
}

// connect opens a connection for userID and consumes the connected message.
func (s *testServer) connect(t *testing.T, userID uuid.UUID, rooms ...string) *websocket.Conn {
	t.Helper()
	before := s.hub.ConnectionCount(rooms[0])
	conn, _, err := dial(t, s.url(rooms...), http.Header{"Authorization": {"Bearer " + userID.String()}})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	expect(t, conn, TypeConnected)
	// "connected" is queued just before the registration.
	eventually(t, func() bool { return s.hub.ConnectionCount(rooms[0]) > before })
	return conn
}

func read(conn *websocket.Conn) (Message, error) {
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	_, data, err := conn.Read(ctx)
	if err != nil {
		return Message{}, err
	}
	var msg Message
	err = json.Unmarshal(data, &msg)
	return msg, err
}

func expect(t *testing.T, conn *websocket.Conn, typ MessageType) Message {
	t.Helper()
	msg, err := read(conn)
	if err != nil {
		t.Fatalf("waiting for %s: %v", typ, err)
	}
	if msg.Type != typ {
		t.Fatalf("got %s %s, want %s", msg.Type, msg.Payload, typ)
	}
	if msg.ServerTime.IsZero() || msg.ServerTime.Location() != time.UTC {
		t.Fatalf("%s: server_time %v is not a UTC time", typ, msg.ServerTime)
	}
	return msg
}

func payload[T any](t *testing.T, msg Message) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(msg.Payload, &value); err != nil {
		t.Fatalf("decode %s payload %s: %v", msg.Type, msg.Payload, err)
	}
	return value
}

func send(t *testing.T, conn *websocket.Conn, raw string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), waitFor)
	defer cancel()
	if err := conn.Write(ctx, websocket.MessageText, []byte(raw)); err != nil {
		t.Fatalf("write: %v", err)
	}
}

// closeCode reads until the connection ends and returns the close code.
func closeCode(t *testing.T, conn *websocket.Conn) websocket.StatusCode {
	t.Helper()
	for {
		if _, err := read(conn); err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				t.Fatal("connection was not closed")
			}
			return websocket.CloseStatus(err)
		}
	}
}

func eventually(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(waitFor)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// publish sends a message with a string payload through the hub.
func publish(t *testing.T, hub *Hub, room, text string) {
	t.Helper()
	msg, err := NewMessage(TypeError, room, ErrorPayload{Code: "test", Message: text})
	if err != nil {
		t.Fatalf("NewMessage: %v", err)
	}
	if err := hub.Publish(t.Context(), room, msg); err != nil {
		t.Fatalf("Publish: %v", err)
	}
}

func expectText(t *testing.T, conn *websocket.Conn, text string) {
	t.Helper()
	got := payload[ErrorPayload](t, expect(t, conn, TypeError)).Message
	if got != text && !strings.HasPrefix(got, text) {
		t.Fatalf("got message %.40q, want %.40q", got, text)
	}
}
