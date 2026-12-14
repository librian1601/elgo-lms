package realtime

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
)

const (
	// Subprotocol is the protocol version the server selects.
	Subprotocol = "elgo.v1"
	// TicketSubprotocolPrefix precedes a ticket offered as a subprotocol.
	TicketSubprotocolPrefix = "elgo.ticket."

	roomParam = "room"
	maxRooms  = 4
)

// Authenticator resolves an access token to its user.
type Authenticator interface {
	Authenticate(ctx context.Context, accessToken string) (uuid.UUID, error)
}

// RoomAuthorizer decides who may join a room. It returns apperr.ErrForbidden or
// apperr.ErrNotFound to refuse, and must refuse rooms it does not recognize.
type RoomAuthorizer interface {
	AuthorizeRoom(ctx context.Context, userID uuid.UUID, room string) error
}

// RoomResolver chooses the rooms of a connection from its request, for endpoints
// whose URL names what to follow, such as /ws/quiz-attempts/{id}. It runs after
// authentication and returns apperr errors to refuse.
type RoomResolver interface {
	ResolveRooms(ctx context.Context, userID uuid.UUID, r *http.Request) ([]string, error)
}

// HandlerConfig configures the upgrade endpoint.
type HandlerConfig struct {
	// AllowedOrigin is the one browser origin accepted, e.g. cfg.FrontendOrigin.
	AllowedOrigin string
	// Namespace isolates MaxConnectionsPerUser across independent channels
	// sharing one Hub (for example "quiz" vs "forum"). Empty uses "default".
	Namespace string
	// Exactly one of Rooms and Resolver is required. With Rooms, clients list the
	// rooms in the query string; with Resolver, the server picks them.
	Rooms    RoomAuthorizer
	Resolver RoomResolver
	// Tokens accepts Bearer headers and Tickets accepts subprotocol tickets. At
	// least one is required.
	Tokens  Authenticator
	Tickets TicketStore
}

type handler struct {
	hub    *Hub
	cfg    HandlerConfig
	logger *slog.Logger
}

// NewHandler returns the WebSocket upgrade endpoint; the package comment
// describes the handshake. It authenticates by itself, so mount it outside the
// Bearer middleware of the REST API.
func NewHandler(hub *Hub, cfg HandlerConfig) (http.Handler, error) {
	if cfg.AllowedOrigin == "" || strings.Contains(cfg.AllowedOrigin, "*") {
		return nil, errors.New("realtime.NewHandler: AllowedOrigin must be one explicit origin")
	}
	if (cfg.Rooms == nil) == (cfg.Resolver == nil) {
		return nil, errors.New("realtime.NewHandler: exactly one of Rooms and Resolver is required")
	}
	if cfg.Tokens == nil && cfg.Tickets == nil {
		return nil, errors.New("realtime.NewHandler: Tokens or Tickets is required")
	}
	cfg.Namespace = normalizeNamespace(strings.TrimSpace(cfg.Namespace))
	return &handler{hub: hub, cfg: cfg, logger: hub.logger}, nil
}

// ServeHTTP upgrades the request and serves the connection until it ends.
func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	fail := httpserver.ResponseErrorHandler(h.logger)

	// Checked before authentication, so that a foreign page cannot even burn a
	// ticket. Browsers always send Origin on a WebSocket handshake.
	origin := r.Header.Get("Origin")
	if origin != "" && !strings.EqualFold(origin, h.cfg.AllowedOrigin) {
		fail(w, r, fmt.Errorf("origin %q: %w", origin, apperr.ErrForbidden))
		return
	}

	userID, err := h.authenticate(r, origin != "")
	if err != nil {
		fail(w, r, err)
		return
	}
	httpserver.SetLogUserID(ctx, userID.String())

	var rooms []string
	if h.cfg.Resolver != nil {
		rooms, err = h.resolve(ctx, userID, r)
	} else {
		rooms, err = h.authorize(ctx, userID, r.URL.Query()[roomParam])
	}
	if err != nil {
		fail(w, r, err)
		return
	}

	if err = h.hub.reserve(userID, h.cfg.Namespace); errors.Is(err, ErrClosed) {
		http.Error(w, "server shutting down", http.StatusServiceUnavailable)
		return
	} else if err != nil {
		fail(w, r, err)
		return
	}
	defer h.hub.release(userID, h.cfg.Namespace)

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		Subprotocols: []string{Subprotocol},
		// The origin is checked above, more strictly than Accept would: it also
		// trusts any origin that matches the Host header.
		InsecureSkipVerify: true,
	})
	if err != nil {
		// Accept already wrote the response.
		h.logger.InfoContext(ctx, "realtime: upgrade failed",
			slog.String("request_id", middleware.GetReqID(ctx)), slog.Any("error", err))
		return
	}

	id, err := uuid.NewV7()
	if err != nil {
		h.logger.ErrorContext(ctx, "realtime: connection id", slog.Any("error", err))
		if closeErr := conn.Close(websocket.StatusInternalError, ""); closeErr != nil {
			h.logger.DebugContext(ctx, "realtime: close", slog.Any("error", closeErr))
		}
		return
	}

	// net/http cancels the request context in ways that do not apply to a
	// hijacked connection; the hub decides when it ends.
	connCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	defer context.AfterFunc(h.hub.abort, cancel)() //nolint:contextcheck // the hub owns the connection

	logger := h.logger.With(slog.String("request_id", middleware.GetReqID(ctx)))
	newClient(h.hub, conn, ConnInfo{ID: id, UserID: userID, Rooms: rooms}, h.cfg.Namespace, logger).serve(connCtx)
}

// authenticate accepts a Bearer header, or a ticket from a browser.
func (h *handler) authenticate(r *http.Request, fromBrowser bool) (uuid.UUID, error) {
	if header := r.Header.Get("Authorization"); header != "" {
		scheme, token, found := strings.Cut(header, " ")
		if h.cfg.Tokens == nil || !found || !strings.EqualFold(scheme, "Bearer") {
			return uuid.Nil, apperr.ErrUnauthorized
		}
		return h.cfg.Tokens.Authenticate(r.Context(), strings.TrimSpace(token))
	}

	// A ticket is only for browsers, which always identify their origin.
	if h.cfg.Tickets == nil || !fromBrowser {
		return uuid.Nil, apperr.ErrUnauthorized
	}
	var ticket string
	var versioned bool
	for _, value := range r.Header.Values("Sec-WebSocket-Protocol") {
		for protocol := range strings.SplitSeq(value, ",") {
			protocol = strings.TrimSpace(protocol)
			if after, ok := strings.CutPrefix(protocol, TicketSubprotocolPrefix); ok {
				ticket = after
			} else if protocol == Subprotocol {
				versioned = true
			}
		}
	}
	// Without the version the browser would abort the connection after the
	// ticket was already spent.
	if ticket == "" || !versioned {
		return uuid.Nil, apperr.ErrUnauthorized
	}
	return h.cfg.Tickets.Redeem(r.Context(), ticket)
}

// authorize returns the distinct requested rooms, if the user may join them all.
func (h *handler) authorize(ctx context.Context, userID uuid.UUID, requested []string) ([]string, error) {
	rooms, err := distinctRooms(requested)
	if err != nil {
		return nil, err
	}
	for _, room := range rooms {
		if err := h.cfg.Rooms.AuthorizeRoom(ctx, userID, room); err != nil {
			return nil, fmt.Errorf("realtime: authorize room: %w", err)
		}
	}
	return rooms, nil
}

// resolve asks the resolver which rooms the user joins.
func (h *handler) resolve(ctx context.Context, userID uuid.UUID, r *http.Request) ([]string, error) {
	resolved, err := h.cfg.Resolver.ResolveRooms(ctx, userID, r)
	if err != nil {
		return nil, fmt.Errorf("realtime: resolve rooms: %w", err)
	}
	rooms, err := distinctRooms(resolved)
	if err != nil {
		// Not the client's fault: the resolver is server code.
		return nil, fmt.Errorf("realtime: resolver returned invalid rooms %q", resolved)
	}
	return rooms, nil
}

func distinctRooms(requested []string) ([]string, error) {
	rooms := slices.Clone(requested)
	slices.Sort(rooms)
	rooms = slices.Compact(rooms)
	if len(rooms) == 0 || len(rooms) > maxRooms {
		return nil, apperr.Invalid(roomParam, fmt.Sprintf("between 1 and %d rooms are required", maxRooms))
	}
	for _, room := range rooms {
		if !ValidRoom(room) {
			return nil, apperr.Invalid(roomParam, "is not a valid room name")
		}
	}
	return rooms, nil
}
