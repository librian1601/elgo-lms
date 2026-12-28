package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

var (
	// ErrClosed is returned once the hub is closing.
	ErrClosed = errors.New("realtime: hub closed")
	// errTooManyConnections reports that a user reached MaxConnectionsPerUser.
	errTooManyConnections = apperr.Conflict("too_many_connections",
		"too many open realtime connections for this user")
)

// Options tunes a Hub. Zero values select the defaults.
type Options struct {
	// SendBuffer is how many messages may queue for one connection before it is
	// dropped as a slow consumer.
	SendBuffer int
	// ReadLimit is the largest message accepted from a client, in bytes.
	ReadLimit int64
	// PingInterval is the keepalive period; PongTimeout is how long a client may
	// take to answer before it is considered gone.
	PingInterval time.Duration
	PongTimeout  time.Duration
	WriteTimeout time.Duration
	// HookTimeout bounds every call into domain code.
	HookTimeout time.Duration
	// MaxConnectionsPerUser limits the tabs and devices of one user, per instance.
	MaxConnectionsPerUser int
}

func (o Options) withDefaults() Options {
	def := func(value *time.Duration, fallback time.Duration) {
		if *value <= 0 {
			*value = fallback
		}
	}
	def(&o.PingInterval, 25*time.Second)
	def(&o.PongTimeout, 10*time.Second)
	def(&o.WriteTimeout, 10*time.Second)
	def(&o.HookTimeout, 5*time.Second)
	if o.SendBuffer <= 0 {
		o.SendBuffer = 64
	}
	if o.ReadLimit <= 0 {
		o.ReadLimit = 64 << 10
	}
	if o.MaxConnectionsPerUser <= 0 {
		o.MaxConnectionsPerUser = 10
	}
	return o
}

// ConnInfo identifies a connection to hooks.
type ConnInfo struct {
	ID     uuid.UUID
	UserID uuid.UUID
	// Rooms were authorized for UserID at the upgrade.
	Rooms []string
}

// Hooks are the optional callbacks of the domain. They run on the goroutine of
// the connection, so one connection's messages are handled in order. Their
// context survives a disconnect and a graceful shutdown, and ends after
// Options.HookTimeout.
type Hooks struct {
	OnConnect    func(ctx context.Context, conn ConnInfo)
	OnDisconnect func(ctx context.Context, conn ConnInfo)
	// OnMessage observes every valid client message, including presence events.
	// msg.Room, when set, is one of conn.Rooms.
	OnMessage func(ctx context.Context, conn ConnInfo, msg Message)
	// OnAutosave stores an answer. The hub acknowledges only what it returns
	// without error. The payload is untrusted: the handler must check that it
	// refers to an attempt of conn.UserID.
	OnAutosave func(ctx context.Context, conn ConnInfo, msg Message) (AutosaveAckPayload, error)
}

// defaultNamespace is used when HandlerConfig.Namespace is empty so callers
// that do not configure a namespace share one per-user bucket.
const defaultNamespace = "default"

// userQuotaKey scopes MaxConnectionsPerUser per user and channel namespace
// (for example "quiz" vs "forum") so one channel cannot starve another.
type userQuotaKey struct {
	userID    uuid.UUID
	namespace string
}

// Hub tracks the connections of this instance and fans messages out to them. It
// is safe for concurrent use.
type Hub struct {
	broker Broker
	logger *slog.Logger
	opts   Options

	// stop ends background work when closing starts. abort cancels in-flight hooks
	// and connection contexts, only once Close is done or out of time.
	stop        context.Context
	cancelStop  context.CancelFunc
	abort       context.Context
	cancelAbort context.CancelFunc

	ready     chan struct{}
	readyOnce sync.Once

	mu          sync.RWMutex
	hooks       Hooks
	onPing      func(conn ConnInfo, err error)
	clients     map[*client]struct{}
	byNamespace map[string]int
	rooms       map[string]map[*client]struct{}
	// users counts connections and upgrades in progress per (user, namespace).
	users   map[userQuotaKey]int
	timers  map[*heartbeat]struct{}
	closing bool

	// wg counts every connection and background goroutine. It is only increased
	// while mu is held and closing is false.
	wg      sync.WaitGroup
	drained chan struct{}
}

// NewHub creates a hub and subscribes it to broker. Call Close to stop it.
func NewHub(broker Broker, logger *slog.Logger, opts Options) *Hub {
	stop, cancelStop := context.WithCancel(context.Background())
	abort, cancelAbort := context.WithCancel(context.Background())
	h := &Hub{
		broker:      broker,
		logger:      logger,
		opts:        opts.withDefaults(),
		stop:        stop,
		cancelStop:  cancelStop,
		abort:       abort,
		cancelAbort: cancelAbort,
		ready:       make(chan struct{}),
		clients:     make(map[*client]struct{}),
		byNamespace: make(map[string]int),
		rooms:       make(map[string]map[*client]struct{}),
		users:       make(map[userQuotaKey]int),
		timers:      make(map[*heartbeat]struct{}),
		drained:     make(chan struct{}),
	}

	h.wg.Add(1)
	go func() {
		defer h.wg.Done()
		markReady := func() { h.readyOnce.Do(func() { close(h.ready) }) }
		if err := broker.Run(stop, markReady, h.deliver); err != nil {
			logger.ErrorContext(stop, "realtime: broker stopped", slog.Any("error", err))
		}
	}()
	return h
}

// SetHooks installs the domain callbacks. Call it before serving connections.
func (h *Hub) SetHooks(hooks Hooks) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.hooks = hooks
}

// Ready is closed once the first broker subscription is established.
func (h *Hub) Ready() <-chan struct{} { return h.ready }

// BrokerReady reports whether the hub has completed its initial broker
// subscription (non-blocking).
func (h *Hub) BrokerReady() bool {
	select {
	case <-h.ready:
		return true
	default:
		return false
	}
}

// ConnectionStats snapshots active WebSocket connections on this instance,
// broken down by channel namespace.
type ConnectionStats struct {
	Total   int
	Quiz    int
	Forum   int
	Proctor int
}

// ConnectionStats returns the live WebSocket counts on this instance in O(1).
func (h *Hub) ConnectionStats() ConnectionStats {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return ConnectionStats{
		Total:   len(h.clients),
		Quiz:    h.byNamespace["quiz"],
		Forum:   h.byNamespace["forum"],
		Proctor: h.byNamespace["proctor"],
	}
}

// Publish sends msg to the connections of room on every instance. A nil error
// means the broker accepted it, not that anybody received it.
func (h *Hub) Publish(ctx context.Context, room string, msg Message) error {
	if !ValidRoom(room) {
		return fmt.Errorf("realtime.Hub.Publish: %w", apperr.Invalid("room", "is not a valid room name"))
	}
	if h.isClosing() {
		return ErrClosed
	}
	msg.Room = room
	if msg.ServerTime.IsZero() {
		msg.ServerTime = now()
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("realtime.Hub.Publish: %w", err)
	}
	if err := h.broker.Publish(ctx, room, data); err != nil {
		return fmt.Errorf("realtime.Hub.Publish: %w", err)
	}
	return nil
}

// ForceSubmit orders the clients of room, on every instance, to submit.
func (h *Hub) ForceSubmit(ctx context.Context, room string, attemptID uuid.UUID, reason string) error {
	msg, err := NewMessage(TypeForceSubmit, room, ForceSubmitPayload{Reason: reason, AttemptID: attemptID})
	if err != nil {
		return err
	}
	return h.Publish(ctx, room, msg)
}

// TerminateAttempt announces that an active attempt is being deleted to both
// AttemptRoom(attemptID) and QuizRoom(quizID) on every instance. Clients
// subscribed to the attempt room receive the closing frame and are disconnected
// cleanly immediately afterwards so autosave and timers stop.
func (h *Hub) TerminateAttempt(ctx context.Context, quizID, attemptID uuid.UUID, reason string) error {
	if reason == "" {
		reason = ReasonDeleted
	}
	payload := AttemptDeletedPayload{AttemptID: attemptID, QuizID: quizID, Reason: reason}
	attemptRoom := AttemptRoom(attemptID)
	attemptMsg, err := NewMessage(TypeAttemptDeleted, attemptRoom, payload)
	if err != nil {
		return err
	}
	quizRoom := QuizRoom(quizID)
	quizMsg, err := NewMessage(TypeAttemptDeleted, quizRoom, payload)
	if err != nil {
		return err
	}
	return errors.Join(
		h.Publish(ctx, attemptRoom, attemptMsg),
		h.Publish(ctx, quizRoom, quizMsg),
	)
}

// TimerSync publishes an updated authoritative exam deadline to room on every
// instance (for example immediately after a proctor extends an attempt's time).
func (h *Hub) TimerSync(ctx context.Context, room string, deadlineAt time.Time) error {
	at := now()
	remaining := max(deadlineAt.Sub(at), 0)
	msg, err := NewMessage(TypeTimerSync, room, TimerSyncPayload{
		DeadlineAt:  deadlineAt.UTC(),
		RemainingMS: int64((remaining + time.Millisecond - 1) / time.Millisecond),
	})
	if err != nil {
		return err
	}
	msg.ServerTime = at
	return h.Publish(ctx, room, msg)
}

// ConnectedUsers returns the distinct users of room connected to this instance,
// in a stable order.
func (h *Hub) ConnectedUsers(room string) []uuid.UUID {
	h.mu.RLock()
	defer h.mu.RUnlock()
	users := make([]uuid.UUID, 0, len(h.rooms[room]))
	for c := range h.rooms[room] {
		users = append(users, c.info.UserID)
	}
	slices.SortFunc(users, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	return slices.Compact(users)
}

// ConnectionCount is the number of connections of room on this instance.
func (h *Hub) ConnectionCount(room string) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.rooms[room])
}

// TotalConnections is the number of connections on this instance.
func (h *Hub) TotalConnections() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

// Close closes every connection with StatusGoingAway, stops the broker
// subscription and heartbeats, and waits for all goroutines, letting running
// hooks finish. If ctx ends first, the hooks are cancelled and the ctx error is
// returned without waiting; close handshakes still in progress end by themselves
// within the timeouts of the websocket library. It may be called more than once.
func (h *Hub) Close(ctx context.Context) error {
	h.mu.Lock()
	first := !h.closing
	h.closing = true
	for c := range h.clients {
		c.shutdown(websocket.StatusGoingAway, "server shutting down")
	}
	h.mu.Unlock()
	h.cancelStop()

	if first {
		go func() {
			h.wg.Wait()
			close(h.drained)
		}()
	}

	select {
	case <-h.drained:
		h.cancelAbort()
		return nil
	case <-ctx.Done():
		h.cancelAbort()
		return fmt.Errorf("realtime.Hub.Close: %w", ctx.Err())
	}
}

func (h *Hub) isClosing() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.closing
}

// deliver queues data for the local connections of room. It never blocks.
// An exam.attempt_deleted notification on an attempt room delivers the frame
// and then closes those connections cleanly across every cluster node.
func (h *Hub) deliver(room string, data []byte) {
	closeRoom := strings.HasPrefix(room, "attempt:") && isAttemptDeletedFrame(data)
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.rooms[room] {
		if closeRoom {
			c.enqueueAndClose(data, websocket.StatusNormalClosure, "attempt deleted")
			continue
		}
		c.enqueue(data)
	}
}

func isAttemptDeletedFrame(data []byte) bool {
	var env struct {
		Type MessageType `json:"type"`
	}
	return json.Unmarshal(data, &env) == nil && env.Type == TypeAttemptDeleted
}

// reserve claims a connection slot before the upgrade within the given
// namespace. Every successful call must be paired with release using the same
// userID and namespace.
func (h *Hub) reserve(userID uuid.UUID, namespace string) error {
	key := userQuotaKey{userID: userID, namespace: normalizeNamespace(namespace)}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closing {
		return ErrClosed
	}
	if h.users[key] >= h.opts.MaxConnectionsPerUser {
		return errTooManyConnections
	}
	h.users[key]++
	h.wg.Add(1)
	return nil
}

func (h *Hub) release(userID uuid.UUID, namespace string) {
	key := userQuotaKey{userID: userID, namespace: normalizeNamespace(namespace)}
	h.mu.Lock()
	h.users[key]--
	if h.users[key] <= 0 {
		delete(h.users, key)
	}
	h.mu.Unlock()
	h.wg.Done()
}

func normalizeNamespace(namespace string) string {
	if namespace == "" {
		return defaultNamespace
	}
	return namespace
}

// register makes c reachable. It reports false if the hub started closing.
func (h *Hub) register(c *client) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closing {
		return false
	}
	h.clients[c] = struct{}{}
	h.byNamespace[c.namespace]++
	for _, room := range c.info.Rooms {
		if h.rooms[room] == nil {
			h.rooms[room] = make(map[*client]struct{})
		}
		h.rooms[room][c] = struct{}{}
	}
	for timer := range h.timers {
		timer.add(c)
	}
	return true
}

func (h *Hub) unregister(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.clients[c]; ok {
		delete(h.clients, c)
		h.byNamespace[c.namespace]--
		if h.byNamespace[c.namespace] <= 0 {
			delete(h.byNamespace, c.namespace)
		}
	}
	for _, room := range c.info.Rooms {
		delete(h.rooms[room], c)
		if len(h.rooms[room]) == 0 {
			delete(h.rooms, room)
		}
	}
}

func (h *Hub) currentHooks() Hooks {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.hooks
}

func (h *Hub) setOnPing(fn func(conn ConnInfo, err error)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.onPing = fn
}

func (h *Hub) reportPing(conn ConnInfo, err error) {
	h.mu.RLock()
	fn := h.onPing
	h.mu.RUnlock()
	if fn != nil {
		fn(conn, err)
	}
}

// guard calls into domain code with the hook timeout and turns a panic into an
// error, so that a faulty hook cannot take the process down.
func (h *Hub) guard(parent context.Context, call func(ctx context.Context) error) (err error) {
	ctx, cancel := context.WithTimeout(parent, h.opts.HookTimeout)
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("hook panic: %v\n%s", r, debug.Stack())
		}
	}()
	return call(ctx)
}
