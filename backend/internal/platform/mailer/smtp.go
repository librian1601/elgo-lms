package mailer

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"net/textproto"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// sendTimeout bounds the whole conversation with the SMTP server. It fits in
	// the write timeout of the HTTP server, so a request that waits for it can
	// still report the failure.
	sendTimeout = 15 * time.Second
	// maxReplyLen bounds how much of a server's answer is kept, in bytes.
	maxReplyLen = 300
)

// SMTPSender is a Sender that opens a connection per message.
type SMTPSender struct {
	cfg     Config
	timeout time.Duration
	// rootCAs is nil for the certificates the host trusts.
	rootCAs *x509.CertPool
}

// NewSMTPSender creates an SMTPSender. It does not connect.
func NewSMTPSender(cfg Config) *SMTPSender {
	return &SMTPSender{cfg: cfg, timeout: sendTimeout}
}

// Send implements Sender. Every failure is a *SendError.
func (s *SMTPSender) Send(ctx context.Context, msg Message) error {
	mail, err := compose(s.cfg, msg, time.Now())
	if err != nil {
		return &SendError{Reason: ReasonInvalidMessage, Err: err}
	}
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port)))
	if err != nil {
		return failure(ctx, ReasonConnectionFailed, err)
	}
	// By then the message is delivered or lost, and Quit has usually closed the
	// connection already: this error would tell nothing new.
	defer conn.Close() //nolint:errcheck // see above
	// The SMTP client knows no context: once ctx ends, every read and write on
	// the connection fails at once. Setting it fails only on a closed one.
	stop := context.AfterFunc(ctx, func() {
		conn.SetDeadline(time.Unix(1, 0)) //nolint:errcheck,gosec // see above
	})
	defer stop()

	client, err := s.open(ctx, conn)
	if err != nil {
		return err
	}
	if err = s.deliver(ctx, client, mail); err != nil {
		return err
	}
	// The server has taken the message: a failed goodbye does not undo that, and
	// reporting it would have the caller send the message again.
	if err = client.Quit(); err != nil {
		return nil
	}
	return nil
}

// open greets the server and protects the connection as configured.
func (s *SMTPSender) open(ctx context.Context, conn net.Conn) (*smtp.Client, error) {
	tlsConfig := &tls.Config{ServerName: s.cfg.Host, RootCAs: s.rootCAs, MinVersion: tls.VersionTLS12}
	if s.cfg.Encryption == EncryptionTLS {
		secured := tls.Client(conn, tlsConfig)
		if err := secured.HandshakeContext(ctx); err != nil {
			return nil, failure(ctx, ReasonTLSFailed, err)
		}
		conn = secured
	}
	client, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		return nil, failure(ctx, ReasonConnectionFailed, err)
	}
	if err = client.Hello("localhost"); err != nil {
		return nil, failure(ctx, ReasonConnectionFailed, err)
	}
	if s.cfg.Encryption != EncryptionSTARTTLS {
		return client, nil
	}
	// Without this, whoever strips the offer from the server's greeting would
	// read the password.
	if offered, _ := client.Extension("STARTTLS"); !offered {
		return nil, &SendError{Reason: ReasonSTARTTLSUnsupported}
	}
	if err = client.StartTLS(tlsConfig); err != nil {
		return nil, failure(ctx, ReasonTLSFailed, err)
	}
	return client, nil
}

func (s *SMTPSender) deliver(ctx context.Context, client *smtp.Client, mail envelope) error {
	if s.cfg.Username != "" {
		if err := s.signIn(ctx, client); err != nil {
			return err
		}
	}
	if err := client.Mail(mail.from); err != nil {
		return failure(ctx, ReasonSenderRejected, err)
	}
	if err := client.Rcpt(mail.to); err != nil {
		return failure(ctx, ReasonRecipientRejected, err)
	}
	data, err := client.Data()
	if err != nil {
		return failure(ctx, ReasonMessageRejected, err)
	}
	if _, err = data.Write(mail.raw); err != nil {
		return failure(ctx, ReasonMessageRejected, err)
	}
	// The server accepts or refuses the message here.
	if err = data.Close(); err != nil {
		return failure(ctx, ReasonMessageRejected, err)
	}
	return nil
}

func (s *SMTPSender) signIn(ctx context.Context, client *smtp.Client) error {
	if _, secured := client.TLSConnectionState(); !secured && !isLocalhost(s.cfg.Host) {
		return &SendError{Reason: ReasonInsecureAuth}
	}
	auth := smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)
	// Some servers, Microsoft's among them, offer LOGIN but not PLAIN.
	if _, offered := client.Extension("AUTH"); offered != "" {
		mechanisms := strings.Fields(strings.ToUpper(offered))
		if !slices.Contains(mechanisms, "PLAIN") && slices.Contains(mechanisms, "LOGIN") {
			auth = &loginAuth{username: s.cfg.Username, password: s.cfg.Password}
		}
	}
	if err := client.Auth(auth); err != nil {
		return failure(ctx, ReasonAuthFailed, err)
	}
	return nil
}

// isLocalhost matches the hosts smtp.PlainAuth trusts without encryption.
func isLocalhost(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// loginAuth implements the LOGIN mechanism, which net/smtp leaves out. signIn
// has made sure that the connection may carry the password.
type loginAuth struct{ username, password string }

func (a *loginAuth) Start(*smtp.ServerInfo) (proto string, toServer []byte, err error) {
	return "LOGIN", nil, nil
}

func (a *loginAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	switch prompt := strings.ToLower(string(fromServer)); {
	case strings.HasPrefix(prompt, "username"):
		return []byte(a.username), nil
	case strings.HasPrefix(prompt, "password"):
		return []byte(a.password), nil
	default:
		return nil, errors.New("unexpected LOGIN prompt")
	}
}

// failure explains err, which happened at the step reason names. Running out of
// time or not finding the host says more than the step does.
func failure(ctx context.Context, reason Reason, err error) *SendError {
	var reply *textproto.Error
	if errors.As(err, &reply) {
		return &SendError{Reason: reason, Reply: replyLine(reply), Err: err}
	}
	var dns *net.DNSError
	var timeout net.Error
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded), errors.Is(err, os.ErrDeadlineExceeded),
		errors.As(err, &timeout) && timeout.Timeout():
		reason = ReasonTimeout
	case errors.As(err, &dns):
		reason = ReasonHostNotFound
	}
	return &SendError{Reason: reason, Err: err}
}

func replyLine(reply *textproto.Error) string {
	line := cleanHeader(fmt.Sprintf("%d %s", reply.Code, reply.Msg))
	if len(line) <= maxReplyLen {
		return line
	}
	line = line[:maxReplyLen]
	for !utf8.ValidString(line) {
		line = line[:len(line)-1]
	}
	return line + "…"
}
