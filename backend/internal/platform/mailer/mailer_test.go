package mailer

import (
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/mailer/mailertest"
)

func testConfig() Config {
	return Config{
		Host: "127.0.0.1", Port: 25, Encryption: EncryptionNone,
		FromName: "Portal Belajar", FromAddress: "no-reply@example.test",
	}
}

func testMessage() Message {
	return Message{To: "user@example.test", Subject: "Hello", Text: "Plain body", HTML: "<p>HTML body</p>"}
}

// parsed is a composed message read back the way a mail client would.
type parsed struct {
	header     mail.Header
	text, html string
}

func parseMessage(t *testing.T, raw string) parsed {
	t.Helper()
	msg, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("read message: %v", err)
	}
	mediaType, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/alternative" {
		t.Fatalf("Content-Type = %q, %v", msg.Header.Get("Content-Type"), err)
	}
	result := parsed{header: msg.Header}
	parts := multipart.NewReader(msg.Body, params["boundary"])
	for _, body := range []struct {
		contentType string
		into        *string
	}{{"text/plain; charset=utf-8", &result.text}, {"text/html; charset=utf-8", &result.html}} {
		part, partErr := parts.NextRawPart()
		if partErr != nil {
			t.Fatalf("next part: %v", partErr)
		}
		if got := part.Header.Get("Content-Type"); got != body.contentType {
			t.Errorf("part Content-Type = %q, want %q", got, body.contentType)
		}
		content, readErr := io.ReadAll(quotedprintable.NewReader(part))
		if readErr != nil {
			t.Fatalf("read part: %v", readErr)
		}
		*body.into = string(content)
	}
	if _, err = parts.NextPart(); !errors.Is(err, io.EOF) {
		t.Errorf("a third part: %v", err)
	}
	return result
}

func TestComposeUTF8(t *testing.T) {
	t.Parallel()
	cfg, msg := testConfig(), testMessage()
	cfg.FromName = `Sekolah "Übung", Ltd.`
	msg.Subject = "Verifikasi – 你好"
	msg.Text = "Baris satu\r\nÜmlaut = 你好 " + strings.Repeat("x", 200)
	msg.ReplyTo = "help@example.test"
	composed, err := compose(cfg, msg, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	if err != nil {
		t.Fatalf("compose: %v", err)
	}
	for line := range strings.SplitSeq(string(composed.raw), "\r\n") {
		if len(line) > 998 || strings.ContainsAny(line, "\r\n") {
			t.Errorf("bad line %q", line)
		}
	}

	got := parseMessage(t, string(composed.raw))
	if got.text != msg.Text || got.html != msg.HTML {
		t.Errorf("bodies = %q, %q", got.text, got.html)
	}
	if subject, decodeErr := new(mime.WordDecoder).DecodeHeader(got.header.Get("Subject")); decodeErr != nil || subject != msg.Subject {
		t.Errorf("Subject = %q, %v", subject, decodeErr)
	}
	from, err := got.header.AddressList("From")
	if err != nil || len(from) != 1 || from[0].Name != cfg.FromName || from[0].Address != cfg.FromAddress {
		t.Errorf("From = %v, %v", from, err)
	}
	for name, want := range map[string]string{
		"To": "<user@example.test>", "Reply-To": "<help@example.test>", "Mime-Version": "1.0",
		"Auto-Submitted": "auto-generated", "Date": "Fri, 02 Jan 2026 03:04:05 +0000",
	} {
		if value := got.header.Get(name); value != want {
			t.Errorf("%s = %q, want %q", name, value, want)
		}
	}
	if id := got.header.Get("Message-Id"); !strings.HasSuffix(id, "@example.test>") {
		t.Errorf("Message-ID = %q", id)
	}
}

func TestComposePreventsHeaderInjection(t *testing.T) {
	t.Parallel()
	for _, breakLine := range []string{"\r\n", "\n", "\r", "\r\n\r\n", "\u2028", "\x00\n"} {
		attack := breakLine + "Bcc: victim@example.test"

		// Free text is kept on its line.
		cfg, msg := testConfig(), testMessage()
		cfg.FromName += attack
		msg.Subject += attack
		composed, err := compose(cfg, msg, time.Now())
		if err != nil {
			t.Fatalf("%q: compose: %v", breakLine, err)
		}
		got := parseMessage(t, string(composed.raw))
		if got.header.Get("Bcc") != "" || got.text != msg.Text {
			t.Errorf("%q: injected a header or body:\n%s", breakLine, composed.raw)
		}
		if subject := got.header.Get("Subject"); subject != "Hello Bcc: victim@example.test" {
			t.Errorf("%q: Subject = %q", breakLine, subject)
		}

		// An address with a line break is refused, wherever it is used.
		for field, change := range map[string]func(*Config, *Message){
			"from":     func(c *Config, _ *Message) { c.FromAddress += attack },
			"to":       func(_ *Config, m *Message) { m.To += attack },
			"reply-to": func(_ *Config, m *Message) { m.ReplyTo = "help@example.test" + attack },
		} {
			cfg, msg = testConfig(), testMessage()
			change(&cfg, &msg)
			sendErr := NewSMTPSender(cfg).Send(t.Context(), msg)
			var failed *SendError
			if !errors.As(sendErr, &failed) || failed.Reason != ReasonInvalidMessage {
				t.Errorf("%q in %s: err = %v, want %s", breakLine, field, sendErr, ReasonInvalidMessage)
			}
		}
	}
}

func TestComposeRefusesOtherAddresses(t *testing.T) {
	t.Parallel()
	for _, to := range []string{"", "nobody", "Name <a@example.test>", "a@example.test, b@example.test", "<a@example.test>"} {
		msg := testMessage()
		msg.To = to
		if _, err := compose(testConfig(), msg, time.Now()); err == nil {
			t.Errorf("recipient %q was accepted", to)
		}
	}
}

// senderFor is an SMTPSender that trusts the test server.
func senderFor(server *mailertest.Server, encryption Encryption, username, password string) *SMTPSender {
	cfg := testConfig()
	cfg.Host, cfg.Port, cfg.Encryption = server.Host, server.Port, encryption
	cfg.Username, cfg.Password = username, password
	sender := NewSMTPSender(cfg)
	sender.rootCAs = server.RootCAs
	return sender
}

func TestSendModes(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name       string
		opts       mailertest.Options
		encryption Encryption
		username   string
	}{
		{"plain without sign-in", mailertest.Options{}, EncryptionNone, ""},
		{"plain sign-in on this host", mailertest.Options{Auth: "PLAIN"}, EncryptionNone, "mailer"},
		{"starttls", mailertest.Options{STARTTLS: true, Auth: "LOGIN PLAIN"}, EncryptionSTARTTLS, "mailer"},
		{"starttls with LOGIN only", mailertest.Options{STARTTLS: true, Auth: "LOGIN"}, EncryptionSTARTTLS, "mailer"},
		{"implicit tls", mailertest.Options{TLS: true, Auth: "PLAIN"}, EncryptionTLS, "mailer"},
		// The message was accepted, so the lost goodbye is no failure.
		{"dropped after the message", mailertest.Options{DropOnQuit: true}, EncryptionNone, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server := mailertest.Start(t, tt.opts)
			password := ""
			if tt.username != "" {
				password = "pa ss-wörd"
			}
			msg := testMessage()
			msg.Text = "First\n.\n..dots"
			if err := senderFor(server, tt.encryption, tt.username, password).Send(t.Context(), msg); err != nil {
				t.Fatalf("Send: %v", err)
			}
			mails := server.Mails()
			if len(mails) != 1 {
				t.Fatalf("%d mails, want 1", len(mails))
			}
			got := mails[0]
			if got.From != "no-reply@example.test" || got.To != msg.To || got.Username != tt.username || got.Password != password {
				t.Errorf("mail = %+v", got)
			}
			if got.Secured != (tt.encryption != EncryptionNone) {
				t.Errorf("secured = %v with %s", got.Secured, tt.encryption)
			}
			if text := strings.ReplaceAll(parseMessage(t, got.Data).text, "\r\n", "\n"); text != msg.Text {
				t.Errorf("text = %q, want %q", text, msg.Text)
			}
		})
	}
}

func TestSendFailures(t *testing.T) {
	t.Parallel()
	const password = "the-smtp-password"
	reply := func(command, answer string) mailertest.Options {
		return mailertest.Options{Auth: "PLAIN", Replies: map[string]string{command: answer}}
	}
	for _, tt := range []struct {
		name       string
		opts       mailertest.Options
		encryption Encryption
		change     func(*SMTPSender)
		reason     Reason
		reply      string
	}{
		{"starttls is never skipped", mailertest.Options{Auth: "PLAIN"}, EncryptionSTARTTLS, nil, ReasonSTARTTLSUnsupported, ""},
		{"untrusted certificate", mailertest.Options{TLS: true}, EncryptionTLS, func(s *SMTPSender) { s.rootCAs = nil }, ReasonTLSFailed, ""},
		{"untrusted certificate after starttls", mailertest.Options{STARTTLS: true}, EncryptionSTARTTLS, func(s *SMTPSender) { s.rootCAs = nil }, ReasonTLSFailed, ""},
		{"tls to a plain port", mailertest.Options{}, EncryptionTLS, nil, ReasonTLSFailed, ""},
		{"wrong password", reply("AUTH", "535 5.7.8 bad credentials"), EncryptionNone, nil, ReasonAuthFailed, "535 5.7.8 bad credentials"},
		{"sender refused", reply("MAIL", "553 not yours"), EncryptionNone, nil, ReasonSenderRejected, "553 not yours"},
		{"recipient refused", reply("RCPT", "550 no such user"), EncryptionNone, nil, ReasonRecipientRejected, "550 no such user"},
		{"message refused", reply(".", "554 looks like spam"), EncryptionNone, nil, ReasonMessageRejected, "554 looks like spam"},
		{"silent server", mailertest.Options{Silent: true}, EncryptionNone, func(s *SMTPSender) { s.timeout = 100 * time.Millisecond }, ReasonTimeout, ""},
		{"nobody listening", mailertest.Options{}, EncryptionNone, func(s *SMTPSender) { s.cfg.Port = 1 }, ReasonConnectionFailed, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server := mailertest.Start(t, tt.opts)
			sender := senderFor(server, tt.encryption, "mailer", password)
			if tt.change != nil {
				tt.change(sender)
			}
			err := sender.Send(t.Context(), testMessage())
			var failed *SendError
			if !errors.As(err, &failed) {
				t.Fatalf("err = %v, want a SendError", err)
			}
			if failed.Reason != tt.reason || failed.Reply != tt.reply {
				t.Errorf("failure = %s %q, want %s %q (%v)", failed.Reason, failed.Reply, tt.reason, tt.reply, err)
			}
			if strings.Contains(err.Error(), password) {
				t.Errorf("the error shows the password: %v", err)
			}
			if len(server.Mails()) != 0 {
				t.Error("a message was delivered")
			}
			if tt.reason == ReasonSTARTTLSUnsupported && slices.Contains(server.Commands(), "AUTH") {
				t.Error("signed in over a plain connection")
			}
		})
	}
}

func TestSendKeepsPasswordOffPlainConnections(t *testing.T) {
	t.Parallel()
	server := mailertest.Start(t, mailertest.Options{Auth: "PLAIN LOGIN"})
	sender := senderFor(server, EncryptionNone, "mailer", "password")
	// Another name of the same address, which nothing proves to be this host.
	sender.cfg.Host = "127.0.0.1."
	if isLocalhost(sender.cfg.Host) {
		t.Fatal("the host counts as local")
	}
	conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", net.JoinHostPort(server.Host, strconv.Itoa(server.Port)))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := conn.Close(); closeErr != nil {
			t.Errorf("close: %v", closeErr)
		}
	})
	client, err := sender.open(t.Context(), conn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	var failed *SendError
	if err = sender.signIn(t.Context(), client); !errors.As(err, &failed) || failed.Reason != ReasonInsecureAuth {
		t.Errorf("err = %v, want %s", err, ReasonInsecureAuth)
	}
	if slices.Contains(server.Commands(), "AUTH") {
		t.Error("the password was sent")
	}
}

func TestSendStopsWithContext(t *testing.T) {
	t.Parallel()
	server := mailertest.Start(t, mailertest.Options{Silent: true})
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(50*time.Millisecond, cancel)
	start := time.Now()
	if err := senderFor(server, EncryptionNone, "", "").Send(ctx, testMessage()); err == nil {
		t.Error("sent to a silent server")
	}
	if waited := time.Since(start); waited > 5*time.Second {
		t.Errorf("waited %s after the request ended", waited)
	}
}

func TestReplyIsOneShortLine(t *testing.T) {
	t.Parallel()
	server := mailertest.Start(t, mailertest.Options{Replies: map[string]string{"MAIL": "550 " + strings.Repeat("ü", 400)}})
	var failed *SendError
	if err := senderFor(server, EncryptionNone, "", "").Send(t.Context(), testMessage()); !errors.As(err, &failed) {
		t.Fatalf("err = %v, want a SendError", err)
	}
	if len(failed.Reply) > maxReplyLen+len("…") || !strings.HasSuffix(failed.Reply, "ü…") {
		t.Errorf("reply = %q", failed.Reply)
	}
}

func TestNoopSender(t *testing.T) {
	t.Parallel()
	if err := (NoopSender{}).Send(t.Context(), testMessage()); !errors.Is(err, ErrSMTPDisabled) {
		t.Errorf("err = %v, want ErrSMTPDisabled", err)
	}
}
