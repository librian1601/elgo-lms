package realtime

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
)

func bearer(userID uuid.UUID) http.Header {
	return http.Header{"Authorization": {"Bearer " + userID.String()}}
}

func TestHandshake(t *testing.T) {
	t.Parallel()
	s := startServer(t, NewInMemoryBroker(), Options{}, roomRules{"attempt:forbidden": true})
	userID := uuid.New()

	// with copies the bearer header and adds an Origin.
	with := func(header http.Header, origin string) http.Header {
		header = header.Clone()
		header.Set("Origin", origin)
		return header
	}
	browser := http.Header{"Origin": {testOrigin}}
	issue := func(t *testing.T) []string {
		t.Helper()
		ticket, err := s.tickets.Issue(t.Context(), userID)
		if err != nil {
			t.Fatalf("Issue: %v", err)
		}
		return []string{Subprotocol, TicketSubprotocolPrefix + ticket}
	}
	spent := issue(t)
	if _, _, err := dial(t, s.url("attempt:a"), browser, spent...); err != nil {
		t.Fatalf("first use of the ticket: %v", err)
	}
	foreign := issue(t)

	tests := []struct {
		name      string
		header    http.Header
		protocols []string
		rooms     []string
		want      int
	}{
		{name: "bearer without origin", header: bearer(userID), want: 101},
		{name: "bearer from the frontend", header: with(bearer(userID), testOrigin), want: 101},
		{name: "ticket from the frontend", header: browser, protocols: issue(t), want: 101},
		{name: "foreign origin", header: with(bearer(userID), "https://evil.example"), want: 403},
		{name: "foreign origin with ticket", header: http.Header{"Origin": {"https://evil.example"}}, protocols: foreign, want: 403},
		{name: "origin on another port", header: with(bearer(userID), "http://localhost:9999"), want: 403},
		{name: "origin with another scheme", header: with(bearer(userID), "https://localhost:5173"), want: 403},
		{name: "null origin", header: with(bearer(userID), "null"), want: 403},
		{name: "origin matching the host header", header: with(bearer(userID), s.server.URL), want: 403},
		{name: "no credentials", header: browser, want: 401},
		{name: "bad token", header: http.Header{"Authorization": {"Bearer nope"}}, want: 401},
		{name: "wrong scheme", header: http.Header{"Authorization": {"Basic " + userID.String()}}, want: 401},
		{name: "reused ticket", header: browser, protocols: spent, want: 401},
		{name: "unknown ticket", header: browser, protocols: []string{Subprotocol, TicketSubprotocolPrefix + "x"}, want: 401},
		{name: "ticket without origin", protocols: issue(t), want: 401},
		{name: "ticket without version", header: browser, protocols: issue(t)[1:], want: 401},
		{name: "no room", header: bearer(userID), rooms: []string{}, want: 400},
		{name: "invalid room", header: bearer(userID), rooms: []string{"quiz:*"}, want: 400},
		{name: "too many rooms", header: bearer(userID), rooms: []string{"a", "b", "c", "d", "e"}, want: 400},
		{name: "forbidden room", header: bearer(userID), rooms: []string{"attempt:a", "attempt:forbidden"}, want: 403},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rooms := tt.rooms
			if rooms == nil {
				rooms = []string{"attempt:a"}
			}
			conn, status, err := dial(t, s.url(rooms...), tt.header, tt.protocols...)
			if status != tt.want {
				t.Fatalf("status = %d, want %d (%v)", status, tt.want, err)
			}
			if tt.want != 101 {
				return
			}
			expect(t, conn, TypeConnected)
			want := ""
			if tt.protocols != nil {
				want = Subprotocol // never the ticket
			}
			if conn.Subprotocol() != want {
				t.Errorf("subprotocol = %q, want %q", conn.Subprotocol(), want)
			}
		})
	}

	// A refused origin does not consume the ticket.
	if _, _, err := dial(t, s.url("attempt:a"), browser, foreign...); err != nil {
		t.Errorf("ticket was burnt by a foreign origin: %v", err)
	}
}

// The upgrade has to survive the middleware of the application router, and the
// connection must not inherit the timeouts of the HTTP server.
func TestBehindApplicationRouter(t *testing.T) {
	t.Parallel()
	hub := NewHub(NewInMemoryBroker(), discard, Options{})
	handler, err := NewHandler(hub, HandlerConfig{AllowedOrigin: testOrigin, Rooms: roomRules{}, Tokens: fakeAuth{}})
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	router := httpserver.NewRouter(discard, testOrigin)
	router.Method(http.MethodGet, "/ws", handler)
	server := httptest.NewUnstartedServer(router)
	server.Config.ReadTimeout = 100 * time.Millisecond
	server.Config.WriteTimeout = 100 * time.Millisecond
	server.Start()
	t.Cleanup(func() {
		if closeErr := hub.Close(context.Background()); closeErr != nil {
			t.Errorf("close hub: %v", closeErr)
		}
		server.Close()
	})

	header := bearer(uuid.New())
	header.Set("Origin", testOrigin)
	conn, _, err := dial(t, server.URL+"/ws?room=attempt:a", header)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	expect(t, conn, TypeConnected)
	time.Sleep(300 * time.Millisecond)
	send(t, conn, `{"type":"ping"}`)
	expect(t, conn, TypePong)
}

// pathRooms joins the attempt named by the last path segment, and its quiz.
type pathRooms struct{}

func (pathRooms) ResolveRooms(_ context.Context, _ uuid.UUID, r *http.Request) ([]string, error) {
	id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	switch id {
	case "forbidden":
		return nil, apperr.ErrForbidden
	case "broken":
		return []string{"not a room"}, nil
	}
	return []string{AttemptRoom(uuid.MustParse(id)), "quiz:q", AttemptRoom(uuid.MustParse(id))}, nil
}

func TestRoomResolver(t *testing.T) {
	t.Parallel()
	hub := NewHub(NewInMemoryBroker(), discard, Options{})
	handler, err := NewHandler(hub, HandlerConfig{AllowedOrigin: testOrigin, Resolver: pathRooms{}, Tokens: fakeAuth{}})
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(func() {
		if closeErr := hub.Close(context.Background()); closeErr != nil {
			t.Errorf("close hub: %v", closeErr)
		}
		server.Close()
	})

	attemptID := uuid.New()
	// A room parameter is ignored: the server picks the rooms.
	conn, _, err := dial(t, server.URL+"/ws/"+attemptID.String()+"?room=quiz:other", bearer(uuid.New()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	connected := payload[ConnectedPayload](t, expect(t, conn, TypeConnected))
	if want := []string{AttemptRoom(attemptID), "quiz:q"}; !slices.Equal(connected.Rooms, want) {
		t.Errorf("rooms = %v, want %v", connected.Rooms, want)
	}
	if got := hub.ConnectionCount("quiz:other"); got != 0 {
		t.Errorf("joined a room from the query string")
	}

	for path, want := range map[string]int{"forbidden": http.StatusForbidden, "broken": http.StatusInternalServerError} {
		if _, status, err := dial(t, server.URL+"/ws/"+path, bearer(uuid.New())); err == nil || status != want {
			t.Errorf("%s: status = %d (%v), want %d", path, status, err, want)
		}
	}
}

func TestConnectionLimitPerUser(t *testing.T) {
	t.Parallel()
	s := startServer(t, NewInMemoryBroker(), Options{MaxConnectionsPerUser: 2}, nil)
	userID := uuid.New()
	first := s.connect(t, userID, "attempt:a")
	s.connect(t, userID, "attempt:a")

	_, status, err := dial(t, s.url("attempt:a"), bearer(userID))
	if status != http.StatusConflict {
		t.Fatalf("third connection = %v, want 409", err)
	}
	s.connect(t, uuid.New(), "attempt:a") // others are unaffected

	if err := first.CloseNow(); err != nil {
		t.Fatalf("close: %v", err)
	}
	eventually(t, func() bool { return s.hub.ConnectionCount("attempt:a") == 2 })
	eventually(t, func() bool {
		_, _, err := dial(t, s.url("attempt:a"), bearer(userID))
		return err == nil
	})
}

func TestConnectionLimitIsolatedByNamespace(t *testing.T) {
	t.Parallel()
	hub := NewHub(NewInMemoryBroker(), discard, Options{MaxConnectionsPerUser: 2})
	t.Cleanup(func() {
		if err := hub.Close(context.Background()); err != nil {
			t.Errorf("close hub: %v", err)
		}
	})
	forumHandler, err := NewHandler(hub, HandlerConfig{
		AllowedOrigin: testOrigin, Namespace: "forum", Rooms: roomRules{}, Tokens: fakeAuth{},
	})
	if err != nil {
		t.Fatalf("NewHandler(forum): %v", err)
	}
	quizHandler, err := NewHandler(hub, HandlerConfig{
		AllowedOrigin: testOrigin, Namespace: "quiz", Rooms: roomRules{}, Tokens: fakeAuth{},
	})
	if err != nil {
		t.Fatalf("NewHandler(quiz): %v", err)
	}
	mux := http.NewServeMux()
	mux.Handle("/ws/forum", forumHandler)
	mux.Handle("/ws/quiz", quizHandler)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	userID := uuid.New()
	forumURL := server.URL + "/ws/forum?room=forum:a"
	quizURL := server.URL + "/ws/quiz?room=attempt:a"

	forum1, status, err := dial(t, forumURL, bearer(userID))
	if err != nil || status != http.StatusSwitchingProtocols {
		t.Fatalf("forum 1: status=%d err=%v", status, err)
	}
	expect(t, forum1, TypeConnected)
	forum2, status, err := dial(t, forumURL, bearer(userID))
	if err != nil || status != http.StatusSwitchingProtocols {
		t.Fatalf("forum 2: status=%d err=%v", status, err)
	}
	expect(t, forum2, TypeConnected)

	// Forum quota is now full for this user.
	if _, conflictStatus, dialErr := dial(t, forumURL, bearer(userID)); conflictStatus != http.StatusConflict {
		t.Fatalf("forum 3: status=%d err=%v, want 409", conflictStatus, dialErr)
	}

	// Quiz quota for the exact same user is completely independent and still accepts connections.
	quiz1, quizStatus1, err := dial(t, quizURL, bearer(userID))
	if err != nil || quizStatus1 != http.StatusSwitchingProtocols {
		t.Fatalf("quiz 1 with full forum quota: status=%d err=%v", quizStatus1, err)
	}
	expect(t, quiz1, TypeConnected)
	quiz2, quizStatus2, err := dial(t, quizURL, bearer(userID))
	if err != nil || quizStatus2 != http.StatusSwitchingProtocols {
		t.Fatalf("quiz 2 with full forum quota: status=%d err=%v", quizStatus2, err)
	}
	expect(t, quiz2, TypeConnected)

	// Quiz enforces its own quota independently.
	if _, conflictStatus, dialErr := dial(t, quizURL, bearer(userID)); conflictStatus != http.StatusConflict {
		t.Fatalf("quiz 3: status=%d err=%v, want 409", conflictStatus, dialErr)
	}

	// Releasing a forum slot frees forum without disturbing quiz quota.
	if closeErr := forum1.CloseNow(); closeErr != nil {
		t.Fatalf("close forum1: %v", closeErr)
	}
	eventually(t, func() bool { return hub.ConnectionCount("forum:a") == 1 })
	if _, conflictStatus, dialErr := dial(t, quizURL, bearer(userID)); conflictStatus != http.StatusConflict {
		t.Fatalf("quiz still at quota after forum close: status=%d err=%v, want 409", conflictStatus, dialErr)
	}
	eventually(t, func() bool {
		conn, _, retryErr := dial(t, forumURL, bearer(userID))
		if retryErr != nil {
			return false
		}
		expect(t, conn, TypeConnected)
		return true
	})
}

func TestNewHandlerRejectsUnsafeConfig(t *testing.T) {
	t.Parallel()
	hub := NewHub(NewInMemoryBroker(), discard, Options{})
	t.Cleanup(func() {
		if err := hub.Close(t.Context()); err != nil {
			t.Logf("close: %v", err)
		}
	})
	valid := HandlerConfig{AllowedOrigin: testOrigin, Rooms: roomRules{}, Tokens: fakeAuth{}}

	tests := []struct {
		name   string
		change func(*HandlerConfig)
	}{
		{name: "empty origin", change: func(c *HandlerConfig) { c.AllowedOrigin = "" }},
		{name: "wildcard origin", change: func(c *HandlerConfig) { c.AllowedOrigin = "*" }},
		{name: "no room authorizer", change: func(c *HandlerConfig) { c.Rooms = nil }},
		{name: "authorizer and resolver", change: func(c *HandlerConfig) { c.Resolver = pathRooms{} }},
		{name: "no authentication", change: func(c *HandlerConfig) { c.Tokens = nil }},
	}
	for _, tt := range tests {
		cfg := valid
		tt.change(&cfg)
		if _, err := NewHandler(hub, cfg); err == nil {
			t.Errorf("%s: accepted", tt.name)
		}
	}
}
