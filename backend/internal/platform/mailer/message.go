package mailer

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"strings"
	"time"
	"unicode"
)

var errBadAddress = errors.New("not a bare email address on one line")

// cleanHeader makes s safe as the value of a header. A line break would start
// another header, or the body, of the sender's choosing (SMTP header
// injection), so every control character becomes a space.
func cleanHeader(s string) string {
	s = strings.Map(func(r rune) rune {
		// U+2028 and U+2029 separate lines too.
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	return strings.Join(strings.Fields(s), " ")
}

// parseAddress accepts a bare address only. One with a line break is refused
// rather than repaired: it would name another recipient than was asked for.
func parseAddress(s string) (string, error) {
	if strings.ContainsFunc(s, unicode.IsControl) {
		return "", errBadAddress
	}
	address, err := mail.ParseAddress(s)
	if err != nil || address.Address != strings.TrimSpace(s) {
		return "", errBadAddress
	}
	return address.Address, nil
}

// envelope is a message ready to send.
type envelope struct {
	from, to string
	raw      []byte
}

// compose builds the RFC 5322 message: UTF-8, with a plain text and an HTML
// version of the same content.
func compose(cfg Config, msg Message, now time.Time) (envelope, error) {
	from, err := parseAddress(cfg.FromAddress)
	if err != nil {
		return envelope{}, fmt.Errorf("from: %w", err)
	}
	to, err := parseAddress(msg.To)
	if err != nil {
		return envelope{}, fmt.Errorf("to: %w", err)
	}
	id := make([]byte, 16)
	if _, err = rand.Read(id); err != nil {
		return envelope{}, fmt.Errorf("message id: %w", err)
	}

	var body bytes.Buffer
	parts := multipart.NewWriter(&body)
	headers := [][2]string{
		// String encodes a name that is not ASCII.
		{"From", (&mail.Address{Name: cleanHeader(cfg.FromName), Address: from}).String()},
		{"To", (&mail.Address{Address: to}).String()},
		{"Subject", mime.QEncoding.Encode("utf-8", cleanHeader(msg.Subject))},
		{"Date", now.Format(time.RFC1123Z)},
		{"Message-ID", "<" + hex.EncodeToString(id) + "@" + from[strings.LastIndexByte(from, '@')+1:] + ">"},
		{"MIME-Version", "1.0"},
		// Keeps vacation responders from answering.
		{"Auto-Submitted", "auto-generated"},
		{"Content-Type", `multipart/alternative; boundary="` + parts.Boundary() + `"`},
	}
	if msg.ReplyTo != "" {
		replyTo, replyErr := parseAddress(msg.ReplyTo)
		if replyErr != nil {
			return envelope{}, fmt.Errorf("reply-to: %w", replyErr)
		}
		headers = append(headers, [2]string{"Reply-To", (&mail.Address{Address: replyTo}).String()})
	}
	// The last part is the one mail clients prefer.
	if err = writePart(parts, "text/plain", msg.Text); err != nil {
		return envelope{}, err
	}
	if err = writePart(parts, "text/html", msg.HTML); err != nil {
		return envelope{}, err
	}
	if err = parts.Close(); err != nil {
		return envelope{}, fmt.Errorf("close parts: %w", err)
	}

	var raw bytes.Buffer
	for _, header := range headers {
		raw.WriteString(header[0] + ": " + header[1] + "\r\n")
	}
	raw.WriteString("\r\n")
	raw.Write(body.Bytes())
	return envelope{from: from, to: to, raw: raw.Bytes()}, nil
}

func writePart(parts *multipart.Writer, contentType, content string) error {
	part, err := parts.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {contentType + "; charset=utf-8"},
		"Content-Transfer-Encoding": {"quoted-printable"},
	})
	if err != nil {
		return fmt.Errorf("%s part: %w", contentType, err)
	}
	encoder := quotedprintable.NewWriter(part)
	if _, err = encoder.Write([]byte(content)); err != nil {
		return fmt.Errorf("%s part: %w", contentType, err)
	}
	if err = encoder.Close(); err != nil {
		return fmt.Errorf("%s part: %w", contentType, err)
	}
	return nil
}
