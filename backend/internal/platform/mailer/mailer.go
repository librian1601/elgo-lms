// Package mailer sends the emails of the server, one message to one recipient,
// through the SMTP server an administrator configured.
package mailer

import (
	"context"
	"errors"
	"fmt"
)

// Encryption is how the connection to the SMTP server is protected.
type Encryption string

// The supported kinds of Encryption.
const (
	// EncryptionSTARTTLS upgrades a plain connection, usually on port 587. A
	// server that does not offer the upgrade is refused, never used in plain.
	EncryptionSTARTTLS Encryption = "starttls"
	// EncryptionTLS speaks TLS from the first byte, usually on port 465.
	EncryptionTLS Encryption = "tls"
	// EncryptionNone is plain text, for a server on the same host such as
	// Mailpit. The password is only ever sent to a loopback address this way.
	EncryptionNone Encryption = "none"
)

// Valid reports whether e is a supported Encryption.
func (e Encryption) Valid() bool {
	return e == EncryptionSTARTTLS || e == EncryptionTLS || e == EncryptionNone
}

// Config is how to reach the SMTP server and who the emails are from.
type Config struct {
	Host       string
	Port       int
	Encryption Encryption
	// Username is empty for a server that needs no sign-in.
	Username    string
	Password    string
	FromName    string
	FromAddress string
}

// Message is one email to one recipient. Both bodies say the same.
type Message struct {
	To      string
	ReplyTo string
	Subject string
	Text    string
	HTML    string
}

// Sender delivers a message to the mail server. Delivery to the recipient's
// mailbox is up to that server.
type Sender interface {
	Send(ctx context.Context, msg Message) error
}

// ErrSMTPDisabled reports that no SMTP server is set up.
var ErrSMTPDisabled = errors.New("mailer: smtp is not enabled")

// NoopSender stands in for a mail server that is not set up: it sends nothing
// and says so with ErrSMTPDisabled.
type NoopSender struct{}

// Send implements Sender.
func (NoopSender) Send(context.Context, Message) error { return ErrSMTPDisabled }

// Reason says at which step sending failed, in terms an administrator can act
// on.
type Reason string

// The reasons of a SendError.
const (
	ReasonHostNotFound        Reason = "host_not_found"
	ReasonConnectionFailed    Reason = "connection_failed"
	ReasonTimeout             Reason = "timeout"
	ReasonSTARTTLSUnsupported Reason = "starttls_unsupported"
	ReasonTLSFailed           Reason = "tls_failed"
	// ReasonInsecureAuth: signing in would send the password in plain text.
	ReasonInsecureAuth      Reason = "insecure_auth"
	ReasonAuthFailed        Reason = "auth_failed"
	ReasonSenderRejected    Reason = "sender_rejected"
	ReasonRecipientRejected Reason = "recipient_rejected"
	ReasonMessageRejected   Reason = "message_rejected"
	// ReasonInvalidMessage: an address or the message itself is malformed.
	ReasonInvalidMessage Reason = "invalid_message"
)

// SendError is a failure to hand a message to the SMTP server.
type SendError struct {
	Reason Reason
	// Reply is what the SMTP server answered, on one line, or empty. It is safe
	// to show to an administrator: it never holds the password.
	Reply string
	Err   error
}

func (e *SendError) Error() string {
	if e.Err == nil {
		return "mailer: " + string(e.Reason)
	}
	return fmt.Sprintf("mailer: %s: %v", e.Reason, e.Err)
}

func (e *SendError) Unwrap() error { return e.Err }
