// Package realtime is the WebSocket hub for live exams: timer sync, forced
// submission, autosave transport and proctoring signals, fanned out across
// server instances through a Broker.
//
// It is a platform primitive. Domain modules plug in through Authenticator,
// RoomAuthorizer, DeadlineSource and Hooks; the package never imports them.
//
// # Wire protocol
//
// Every frame is a text frame holding one JSON Message. Servers always set
// server_time (UTC, RFC 3339 with milliseconds); it is ignored from clients.
//
// # Handshake
//
//	GET <path>?room=attempt:<id>&room=quiz:<id>
//
// Rooms are fixed for the lifetime of a connection and each one is checked by the
// RoomAuthorizer before the upgrade. They are identifiers, not secrets. An
// endpoint configured with a RoomResolver takes no room parameter: the server
// derives the rooms from the URL, such as /api/v1/ws/quiz-attempts/<id>.
//
// Browsers cannot set an Authorization header on a WebSocket, so they present a
// ticket: an opaque, single-use credential that lives for TicketTTL. The domain
// module hands it out from an authenticated REST endpoint (TicketStore.Issue),
// and the client offers it as a subprotocol:
//
//	new WebSocket(url, ["elgo.v1", "elgo.ticket." + ticket])
//
// The server selects "elgo.v1" and never echoes the ticket. Unlike a query
// string, the header is not written to access logs, and the long-lived access
// token never leaves the REST channel. Fetch a new ticket before every
// reconnect. Browser requests must come from the configured frontend origin.
//
// Non-browser clients may send "Authorization: Bearer <access token>" instead.
//
// The identity is checked at the upgrade only: an open connection outlives its
// ticket or access token, and ending a session does not close it.
//
// # Delivery
//
// Delivery is at most once. A message published while a client, or an instance's
// Redis subscription, is disconnected is lost. State that must not be lost (an
// answer, a forced submission) has to be persisted by the domain module and
// re-derived on reconnect, for instance through the DeadlineSource.
package realtime

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// MessageType names the kind of a Message.
type MessageType string

// Server to client.
const (
	TypeConnected           MessageType = "connected"
	TypePong                MessageType = "pong"
	TypeTimerSync           MessageType = "timer.sync"
	TypeForceSubmit         MessageType = "exam.force_submit"
	TypeAttemptDeleted      MessageType = "exam.attempt_deleted"
	TypeAutosaveAck         MessageType = "autosave.ack"
	TypeProctorPresence     MessageType = "proctor.presence"
	TypeProctorProgress     MessageType = "proctor.progress"
	TypeProctorSubmitted    MessageType = "proctor.submitted"
	TypeProctorAction       MessageType = "proctor.action"
	TypeNotificationCreated MessageType = "notification.created"
	TypeNotificationRead    MessageType = "notification.read"
	TypeNotificationReadAll MessageType = "notification.read_all"
	TypeError               MessageType = "error"
)

// Client to server.
const (
	TypePing     MessageType = "ping"
	TypeAutosave MessageType = "autosave"
	TypePresence MessageType = "presence.event"
)

// Reasons of an exam.force_submit or exam.attempt_deleted.
const (
	ReasonTimeExpired = "time_expired"
	ReasonInstructor  = "instructor"
	// ReasonSubmitted tells the other tabs of a student that one of them
	// submitted the attempt.
	ReasonSubmitted = "submitted"
	// ReasonDeleted tells connected exam clients that the instructor deleted
	// the active attempt, so autosave and timers must stop immediately.
	ReasonDeleted = "deleted"
)

// Presence events reported by the browser.
const (
	PresenceTabHidden  = "tab_hidden"
	PresenceTabVisible = "tab_visible"
)

// Codes of error messages sent by the hub itself.
const (
	CodeBadMessage  = "bad_message"
	CodeForbidden   = "forbidden_room"
	CodeUnsupported = "unsupported"
	CodeInternal    = "internal"
)

// Message is the envelope of every frame in both directions.
type Message struct {
	Type       MessageType     `json:"type"`
	Room       string          `json:"room,omitempty"`
	Payload    json.RawMessage `json:"payload,omitempty"`
	ServerTime time.Time       `json:"server_time,omitzero"`
}

// ConnectedPayload confirms a connection.
type ConnectedPayload struct {
	ConnectionID uuid.UUID `json:"connection_id"`
	Rooms        []string  `json:"rooms"`
}

// TimerSyncPayload is the authoritative state of an exam timer at server_time.
type TimerSyncPayload struct {
	DeadlineAt  time.Time `json:"deadline_at"`
	RemainingMS int64     `json:"remaining_ms"`
}

// ForceSubmitPayload orders the client to submit its attempt now.
type ForceSubmitPayload struct {
	Reason    string    `json:"reason"`
	AttemptID uuid.UUID `json:"attempt_id"`
}

// AttemptDeletedPayload informs connected clients that an active attempt was
// deleted by an instructor and the session is being terminated.
type AttemptDeletedPayload struct {
	AttemptID uuid.UUID `json:"attempt_id"`
	QuizID    uuid.UUID `json:"quiz_id"`
	Reason    string    `json:"reason"`
}

// AutosaveAckPayload confirms that an answer is stored.
type AutosaveAckPayload struct {
	QuestionID uuid.UUID `json:"question_id"`
	Seq        int64     `json:"seq"`
	SavedAt    time.Time `json:"saved_at"`
}

// ErrorPayload reports a rejected client message.
type ErrorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// PresencePayload is the payload of a presence.event.
type PresencePayload struct {
	Event string `json:"event"`
}

// ClientError is an error whose code and message may be shown to the client.
// Hooks return it to explain a rejection; any other error is reported as
// CodeInternal without details.
type ClientError struct {
	Code    string
	Message string
}

func (e *ClientError) Error() string { return e.Code + ": " + e.Message }

// NewMessage builds a message for room. A nil payload is omitted.
func NewMessage(typ MessageType, room string, payload any) (Message, error) {
	msg := Message{Type: typ, Room: room, ServerTime: now()}
	if payload == nil {
		return msg, nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return Message{}, fmt.Errorf("realtime.NewMessage: %s: %w", typ, err)
	}
	msg.Payload = raw
	return msg, nil
}

const maxRoomLen = 128

// QuizRoom is the room of everybody taking a quiz.
func QuizRoom(quizID uuid.UUID) string { return "quiz:" + quizID.String() }

// AttemptRoom is the private room of one attempt.
func AttemptRoom(attemptID uuid.UUID) string { return "attempt:" + attemptID.String() }

// ForumRoom is the room of everybody reading a forum.
func ForumRoom(forumID uuid.UUID) string { return "forum:" + forumID.String() }

// ProctorRoom is the dedicated room of proctors monitoring a quiz. Students are
// never permitted to join this room.
func ProctorRoom(quizID uuid.UUID) string { return "proctor:" + quizID.String() }

// UserRoom is the private realtime notification room of one signed-in user.
func UserRoom(userID uuid.UUID) string { return "user:" + userID.String() }

// ValidRoom reports whether room is a usable room name. The restricted alphabet
// keeps names safe inside Redis channel names and log lines.
func ValidRoom(room string) bool {
	if room == "" || len(room) > maxRoomLen {
		return false
	}
	for _, r := range room {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == ':', r == '-', r == '_':
		default:
			return false
		}
	}
	return true
}

// now is the server clock as it appears on the wire.
func now() time.Time { return time.Now().UTC().Truncate(time.Millisecond) }
