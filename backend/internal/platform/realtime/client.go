package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

// outboundFrame is one frame queued for a client's writeLoop. When closeAfter
// is set, writeLoop performs a clean close handshake immediately after sending
// data so the client receives the final notification before disconnect.
type outboundFrame struct {
	data        []byte
	closeAfter  bool
	closeCode   websocket.StatusCode
	closeReason string
}

// client is one WebSocket connection. Three goroutines serve it: the upgrading
// one reads, writeLoop owns data frames and the close handshake, and pingLoop
// detects dead peers.
type client struct {
	hub       *Hub
	conn      *websocket.Conn
	info      ConnInfo
	namespace string
	logger    *slog.Logger

	send chan outboundFrame

	// done is closed by shutdown/drop after closeCode, closeReason, and
	// forceClose are set. cancelWrite interrupts an in-flight Write when a
	// connection is forcibly dropped (such as a slow consumer or dead peer).
	done        chan struct{}
	closeOnce   sync.Once
	closeCode   websocket.StatusCode
	closeReason string
	forceClose  bool
	cancelWrite context.CancelFunc

	// handling and received tell pingLoop that the reader is alive even when a
	// pong is stuck behind data it has not read yet.
	handling atomic.Bool
	received atomic.Uint64

	expiredMu sync.Mutex
	// expired holds the deadline for which each room was already told to submit.
	expired map[string]time.Time
}

func newClient(h *Hub, conn *websocket.Conn, info ConnInfo, namespace string, logger *slog.Logger) *client {
	return &client{
		hub:       h,
		conn:      conn,
		info:      info,
		namespace: normalizeNamespace(namespace),
		logger: logger.With(
			slog.String("connection_id", info.ID.String()), slog.String("user_id", info.UserID.String())),
		send:    make(chan outboundFrame, h.opts.SendBuffer),
		done:    make(chan struct{}),
		expired: make(map[string]time.Time),
	}
}

// serve runs a reserved connection until it ends. Cancelling ctx tears the
// connection down without a close handshake.
func (c *client) serve(ctx context.Context) {
	c.conn.SetReadLimit(c.hub.opts.ReadLimit)

	writeCtx, cancelWrite := context.WithCancel(ctx)
	defer cancelWrite()
	c.cancelWrite = cancelWrite

	var pumps sync.WaitGroup
	pumps.Go(func() { c.writeLoop(writeCtx) })
	pumps.Go(func() { c.pingLoop(ctx) })
	defer pumps.Wait()

	// Queued before registration, so that it is always the first message.
	c.reply(ctx, TypeConnected, "", ConnectedPayload{ConnectionID: c.info.ID, Rooms: c.info.Rooms})
	if !c.hub.register(c) {
		c.shutdown(websocket.StatusGoingAway, "server shutting down")
		return
	}
	// Hooks outlive the connection: an answer being saved must not be lost
	// because the student's network dropped.
	hookCtx := context.WithoutCancel(ctx)
	hookCtx, cancelHooks := context.WithCancel(hookCtx)
	defer cancelHooks()
	defer context.AfterFunc(c.hub.abort, cancelHooks)() //nolint:contextcheck // the hub ends hooks

	defer func() {
		c.shutdown(websocket.StatusNormalClosure, "")
		c.hub.unregister(c)
		if hook := c.hub.currentHooks().OnDisconnect; hook != nil {
			c.runHook(hookCtx, "OnDisconnect", func(ctx context.Context) { hook(ctx, c.connInfo()) })
		}
	}()
	if hook := c.hub.currentHooks().OnConnect; hook != nil {
		c.runHook(hookCtx, "OnConnect", func(ctx context.Context) { hook(ctx, c.connInfo()) })
	}

	for {
		typ, data, err := c.conn.Read(ctx)
		if err != nil {
			c.logger.DebugContext(ctx, "realtime: connection ended", slog.Any("error", err))
			return
		}
		c.received.Add(1)
		c.handling.Store(true)
		c.handle(ctx, hookCtx, typ, data)
		c.handling.Store(false)
	}
}

// connInfo is a copy that hooks may keep or modify.
func (c *client) connInfo() ConnInfo {
	info := c.info
	info.Rooms = slices.Clone(info.Rooms)
	return info
}

func (c *client) handle(ctx, hookCtx context.Context, typ websocket.MessageType, data []byte) {
	var msg Message
	if typ != websocket.MessageText || json.Unmarshal(data, &msg) != nil {
		c.replyError(ctx, "", CodeBadMessage, "messages must be JSON text frames")
		return
	}
	if msg.Room != "" && !slices.Contains(c.info.Rooms, msg.Room) {
		c.replyError(ctx, "", CodeForbidden, "this connection has not joined that room")
		return
	}
	msg.ServerTime = now()

	switch msg.Type {
	case TypePing:
		c.reply(ctx, TypePong, msg.Room, nil)
	case TypeAutosave:
	case TypePresence:
		var presence PresencePayload
		if json.Unmarshal(msg.Payload, &presence) != nil ||
			(presence.Event != PresenceTabHidden && presence.Event != PresenceTabVisible) {
			c.replyError(ctx, msg.Room, CodeBadMessage, "unknown presence event")
			return
		}
	default:
		c.replyError(ctx, msg.Room, CodeBadMessage, "unknown message type")
		return
	}

	hooks := c.hub.currentHooks()
	if hook := hooks.OnMessage; hook != nil {
		c.runHook(hookCtx, "OnMessage", func(ctx context.Context) { hook(ctx, c.connInfo(), msg) })
	}
	if msg.Type == TypeAutosave {
		c.autosave(ctx, hookCtx, hooks.OnAutosave, msg)
	}
}

func (c *client) autosave(ctx, hookCtx context.Context,
	hook func(context.Context, ConnInfo, Message) (AutosaveAckPayload, error), msg Message,
) {
	if hook == nil {
		c.replyError(ctx, msg.Room, CodeUnsupported, "autosave is not available")
		return
	}
	var ack AutosaveAckPayload
	err := c.hub.guard(hookCtx, func(ctx context.Context) (err error) {
		ack, err = hook(ctx, c.connInfo(), msg)
		return err
	})
	if err != nil {
		var rejected *ClientError
		if errors.As(err, &rejected) {
			c.replyError(ctx, msg.Room, rejected.Code, rejected.Message)
			return
		}
		c.logger.ErrorContext(ctx, "realtime: autosave failed", slog.Any("error", err))
		c.replyError(ctx, msg.Room, CodeInternal, "the answer was not saved")
		return
	}
	ack.SavedAt = ack.SavedAt.UTC()
	c.reply(ctx, TypeAutosaveAck, msg.Room, ack)
}

func (c *client) runHook(ctx context.Context, name string, hook func(ctx context.Context)) {
	if err := c.hub.guard(ctx, func(ctx context.Context) error { hook(ctx); return nil }); err != nil {
		c.logger.ErrorContext(ctx, "realtime: hook failed", slog.String("hook", name), slog.Any("error", err))
	}
}

func (c *client) reply(ctx context.Context, typ MessageType, room string, payload any) {
	msg, err := NewMessage(typ, room, payload)
	if err != nil {
		c.logger.ErrorContext(ctx, "realtime: encode reply", slog.Any("error", err))
		return
	}
	data, err := json.Marshal(msg)
	if err != nil {
		c.logger.ErrorContext(ctx, "realtime: encode reply", slog.Any("error", err))
		return
	}
	c.enqueue(data)
}

func (c *client) replyError(ctx context.Context, room, code, message string) {
	c.reply(ctx, TypeError, room, ErrorPayload{Code: code, Message: message})
}

// enqueue never blocks. A connection whose buffer is full cannot keep up and is
// dropped; it reconnects and resynchronizes.
func (c *client) enqueue(data []byte) {
	c.enqueueFrame(outboundFrame{data: data})
}

// enqueueAndClose queues one final frame and closes the connection cleanly
// immediately after writing it. If the send buffer is full, it falls back to
// immediate shutdown so termination never blocks.
func (c *client) enqueueAndClose(data []byte, code websocket.StatusCode, reason string) {
	c.enqueueFrame(outboundFrame{data: data, closeAfter: true, closeCode: code, closeReason: reason})
}

func (c *client) enqueueFrame(frame outboundFrame) {
	select {
	case <-c.done:
		return
	default:
	}
	select {
	case <-c.done:
	case c.send <- frame:
	default:
		if frame.closeAfter {
			c.drop(frame.closeCode, frame.closeReason)
			return
		}
		c.drop(websocket.StatusTryAgainLater, "slow consumer")
	}
}

// shutdown asks writeLoop to close the connection gracefully with a WebSocket
// close handshake. It never blocks, and only the first call decides the mode.
func (c *client) shutdown(code websocket.StatusCode, reason string) {
	c.shutdownWithMode(code, reason, false)
}

// drop immediately tears down a stalled or dead connection without waiting for
// WriteTimeout or a close handshake. It never blocks.
func (c *client) drop(code websocket.StatusCode, reason string) {
	c.shutdownWithMode(code, reason, true)
}

func (c *client) shutdownWithMode(code websocket.StatusCode, reason string, force bool) {
	c.closeOnce.Do(func() {
		c.closeCode, c.closeReason, c.forceClose = code, reason, force
		close(c.done)
		if force && c.cancelWrite != nil {
			c.cancelWrite()
		}
	})
}

func (c *client) writeLoop(ctx context.Context) {
	for {
		// Closing wins over messages that are still queued.
		select {
		case <-c.done:
			c.close(ctx)
			return
		default:
		}

		select {
		case <-c.done:
		case frame := <-c.send:
			if err := c.write(ctx, frame.data); err != nil {
				c.logger.DebugContext(ctx, "realtime: write failed", slog.Any("error", err))
				c.drop(websocket.StatusInternalError, "write failed")
				continue
			}
			if frame.closeAfter {
				c.shutdown(frame.closeCode, frame.closeReason)
			}
		}
	}
}

func (c *client) write(ctx context.Context, data []byte) error {
	ctx, cancel := context.WithTimeout(ctx, c.hub.opts.WriteTimeout)
	defer cancel()
	return c.conn.Write(ctx, websocket.MessageText, data)
}

func (c *client) close(ctx context.Context) {
	// A slow consumer or dead peer cannot read or echo a close handshake,
	// which would otherwise stall teardown for coder/websocket's 5s timeout.
	if c.forceClose {
		if err := c.conn.CloseNow(); err != nil {
			c.logger.DebugContext(ctx, "realtime: close", slog.Any("error", err))
		}
		return
	}
	// Fails routinely when the peer is already gone.
	if err := c.conn.Close(c.closeCode, c.closeReason); err != nil {
		c.logger.DebugContext(ctx, "realtime: close", slog.Any("error", err))
	}
}

func (c *client) pingLoop(ctx context.Context) {
	ticker := time.NewTicker(c.hub.opts.PingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-c.done:
			return
		case <-ticker.C:
		}

		before := c.received.Load()
		pingCtx, cancel := context.WithTimeout(ctx, c.hub.opts.PongTimeout)
		// Ping returns early if the connection is closed meanwhile.
		err := c.conn.Ping(pingCtx)
		cancel()
		c.hub.reportPing(c.info, err)
		if err == nil || c.handling.Load() || c.received.Load() != before {
			continue
		}

		select {
		case <-c.done:
		default:
			c.logger.InfoContext(ctx, "realtime: dropping unresponsive connection", slog.Any("error", err))
			c.drop(websocket.StatusPolicyViolation, "ping timeout")
			// A dead peer cannot complete a close handshake.
			if closeErr := c.conn.CloseNow(); closeErr != nil {
				c.logger.DebugContext(ctx, "realtime: close", slog.Any("error", closeErr))
			}
		}
		return
	}
}
