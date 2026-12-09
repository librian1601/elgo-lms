package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
)

// errSocketClosed reports a socket that ended before the reply came.
var errSocketClosed = errors.New("exam socket closed")

// socketError is an error frame of the hub.
type socketError struct {
	Code    string
	Message string
}

func (e *socketError) Error() string { return "ws error " + e.Code + ": " + e.Message }

// outcome of an error frame: "internal" is the server's fault, any other code
// the client's.
func (e *socketError) outcome() outcome {
	if e.Code == realtime.CodeInternal {
		return outcomeServer
	}
	return outcomeClient
}

// examSocket is the live exam WebSocket of one attempt, as the exam runner
// opens it: a ticket from the REST API, offered as a subprotocol from the
// frontend origin.
type examSocket struct {
	conn    *websocket.Conn
	replies chan realtime.Message
	// forced is closed when exam.force_submit arrives.
	forced     chan struct{}
	forcedOnce atomic.Bool
	readDone   chan struct{}
	stopRead   context.CancelFunc
}

// dialExam opens the exam socket of attempt and waits for the hub's
// "connected" message. The ticket request is recorded in tickets, the
// handshake in connects.
func dialExam(ctx context.Context, a *api, origin, token string, attemptID uuid.UUID, tickets, connects *series, timeout time.Duration) (*examSocket, error) {
	var ticket generated.RealtimeTicket
	if err := a.timed(ctx, tickets, http.MethodPost,
		"/api/v1/quiz-attempts/"+attemptID.String()+"/ws-ticket", token, nil, &ticket); err != nil {
		return nil, fmt.Errorf("ws ticket: %w", err)
	}

	start := time.Now()
	dialCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	header := http.Header{}
	header.Set("Origin", origin)
	conn, res, err := websocket.Dial(dialCtx, "ws"+strings.TrimPrefix(a.base, "http")+ticket.Path,
		&websocket.DialOptions{HTTPHeader: header, Subprotocols: ticket.Subprotocols})
	if res != nil && res.Body != nil {
		err = errors.Join(err, res.Body.Close())
	}
	if err != nil {
		status := 0
		if res != nil {
			status = res.StatusCode
		}
		result := classify(status, err)
		if status >= http.StatusBadRequest {
			result = classify(status, nil)
		}
		connects.observe(start, result, fmt.Sprintf("dial %d", status))
		if conn != nil {
			err = errors.Join(err, conn.CloseNow())
		}
		return nil, fmt.Errorf("dial exam socket: %w", err)
	}
	conn.SetReadLimit(1 << 20)

	readCtx, stopRead := context.WithCancel(context.WithoutCancel(ctx))
	socket := &examSocket{
		conn: conn, replies: make(chan realtime.Message, 16), forced: make(chan struct{}),
		readDone: make(chan struct{}), stopRead: stopRead,
	}
	connected := make(chan struct{})
	go socket.read(readCtx, connected)

	select {
	case <-connected:
		connects.observe(start, outcomeOK, "")
		return socket, nil
	case <-socket.readDone:
		connects.observe(start, outcomeTransport, "closed before connected")
		return nil, errors.Join(errSocketClosed, socket.close())
	case <-dialCtx.Done():
		connects.observe(start, outcomeTimeout, "timeout")
		return nil, errors.Join(dialCtx.Err(), socket.close())
	}
}

// read consumes every frame: acknowledgements and errors go to replies, a
// forced submit closes forced, timer syncs and pongs are dropped.
func (s *examSocket) read(ctx context.Context, connected chan<- struct{}) {
	defer close(s.readDone)
	defer close(s.replies)
	announced := false
	for {
		typ, data, err := s.conn.Read(ctx)
		if err != nil {
			return
		}
		var msg realtime.Message
		if typ != websocket.MessageText || json.Unmarshal(data, &msg) != nil {
			continue
		}
		switch msg.Type {
		case realtime.TypeConnected:
			if !announced {
				announced = true
				close(connected)
			}
		case realtime.TypeForceSubmit:
			if s.forcedOnce.CompareAndSwap(false, true) {
				close(s.forced)
			}
		case realtime.TypeAutosaveAck, realtime.TypeError:
			select {
			case s.replies <- msg:
			case <-ctx.Done():
				return
			}
		}
	}
}

// autosave sends one answer and waits for its acknowledgement. The hub runs
// the messages of a connection in order, so the next reply is this one's. It
// returns the seq the server stores for the question.
func (s *examSocket) autosave(ctx context.Context, room string, questionID uuid.UUID, seq int64, answer generated.AnswerPayload, timeout time.Duration) (int64, error) {
	payload, err := json.Marshal(generated.AnswerInput{QuestionId: questionID, Seq: seq, AnswerPayload: answer})
	if err != nil {
		return 0, fmt.Errorf("encode autosave: %w", err)
	}
	frame, err := json.Marshal(realtime.Message{Type: realtime.TypeAutosave, Room: room, Payload: payload})
	if err != nil {
		return 0, fmt.Errorf("encode autosave: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err = s.conn.Write(ctx, websocket.MessageText, frame); err != nil {
		return 0, fmt.Errorf("send autosave: %w", err)
	}
	select {
	case msg, ok := <-s.replies:
		if !ok {
			return 0, errSocketClosed
		}
		if msg.Type == realtime.TypeError {
			var problem realtime.ErrorPayload
			if err = json.Unmarshal(msg.Payload, &problem); err != nil {
				return 0, fmt.Errorf("decode ws error: %w", err)
			}
			return 0, &socketError{Code: problem.Code, Message: problem.Message}
		}
		var ack realtime.AutosaveAckPayload
		if err = json.Unmarshal(msg.Payload, &ack); err != nil {
			return 0, fmt.Errorf("decode autosave ack: %w", err)
		}
		if ack.QuestionID != questionID {
			return 0, fmt.Errorf("ack for question %s, sent %s", ack.QuestionID, questionID)
		}
		return ack.Seq, nil
	case <-ctx.Done():
		return 0, fmt.Errorf("await autosave ack: %w", ctx.Err())
	}
}

// close ends the socket with a normal closure and stops the reader.
func (s *examSocket) close() error {
	err := s.conn.Close(websocket.StatusNormalClosure, "exam over")
	s.stopRead()
	<-s.readDone
	// The server may have closed first; that is not a failure.
	var closeErr websocket.CloseError
	if err == nil || errors.As(err, &closeErr) || errors.Is(err, context.Canceled) ||
		strings.Contains(err.Error(), "already wrote close") || strings.Contains(err.Error(), "use of closed network connection") {
		return nil
	}
	return fmt.Errorf("close exam socket: %w", err)
}

// wsOutcome classifies an autosave over the socket.
func wsOutcome(err error) (outcome, string) {
	var frame *socketError
	switch {
	case err == nil:
		return outcomeOK, ""
	case errors.As(err, &frame):
		return frame.outcome(), "ws " + frame.Code
	case isTimeout(err):
		return outcomeTimeout, "timeout"
	default:
		return outcomeTransport, "transport"
	}
}
