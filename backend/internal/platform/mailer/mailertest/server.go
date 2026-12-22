// Package mailertest runs an SMTP server for tests, on a loopback port.
package mailertest

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"net"
	"net/textproto"
	"strings"
	"sync"
	"testing"
	"time"
)

// Mail is a message the server has accepted.
type Mail struct {
	From, To string
	Data     string
	// Secured is set when the message came over TLS.
	Secured bool
	// Username and Password are what the client signed in with, if it did.
	Username, Password string
}

// Options change how the server behaves.
type Options struct {
	// TLS speaks TLS from the first byte; STARTTLS offers the upgrade.
	TLS, STARTTLS bool
	// Auth lists the mechanisms offered, such as "PLAIN LOGIN".
	Auth string
	// Replies replace the answer to a command, by its name in upper case, such
	// as "RCPT": "550 no such user". "." is the answer to the message itself.
	Replies map[string]string
	// Silent accepts connections but never says a word.
	Silent bool
	// DropOnQuit closes the connection instead of answering QUIT.
	DropOnQuit bool
}

// Server is a running SMTP server.
type Server struct {
	Host string
	Port int
	// RootCAs trusts the server's certificate.
	RootCAs *x509.CertPool

	opts Options
	cert tls.Certificate

	mu       sync.Mutex
	mails    []Mail
	commands []string
}

// Start runs a server until the test ends.
func Start(t *testing.T, opts Options) *Server {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("mailertest: listen: %v", err)
	}
	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("mailertest: listening on %v", listener.Addr())
	}
	s := &Server{Host: "127.0.0.1", Port: address.Port, opts: opts}
	s.cert, s.RootCAs = certificate(t)

	var connections sync.WaitGroup
	done := make(chan struct{})
	connections.Go(func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			connections.Go(func() {
				finished := make(chan struct{})
				defer close(finished)
				// Ends a client that is still connected when the test is over.
				go func() {
					select {
					case <-done:
					case <-finished:
					}
					if closeErr := conn.Close(); closeErr != nil {
						return
					}
				}()
				s.serve(conn)
			})
		}
	})
	t.Cleanup(func() {
		close(done)
		if closeErr := listener.Close(); closeErr != nil {
			t.Errorf("mailertest: close: %v", closeErr)
		}
		connections.Wait()
	})
	return s
}

// Mails returns the messages accepted so far.
func (s *Server) Mails() []Mail {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Mail(nil), s.mails...)
}

// Commands returns the names of the commands received so far.
func (s *Server) Commands() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.commands...)
}

func (s *Server) tlsConfig() *tls.Config {
	return &tls.Config{Certificates: []tls.Certificate{s.cert}, MinVersion: tls.VersionTLS12}
}

// serve speaks as much SMTP as a client that sends one message needs. A failed
// read or write means that the client has left.
func (s *Server) serve(conn net.Conn) {
	secured := false
	if s.opts.TLS {
		conn, secured = tls.Server(conn, s.tlsConfig()), true
	}
	text := textproto.NewConn(conn)
	say := func(line string) bool { return text.PrintfLine("%s", line) == nil }
	if s.opts.Silent {
		if _, err := text.ReadLine(); err != nil {
			return
		}
		return
	}
	if !say("220 mailertest ESMTP") {
		return
	}
	var mail Mail
	for {
		line, err := text.ReadLine()
		if err != nil {
			return
		}
		verb, argument, _ := strings.Cut(line, " ")
		verb = strings.ToUpper(verb)
		s.mu.Lock()
		s.commands = append(s.commands, verb)
		s.mu.Unlock()
		if reply, replaced := s.opts.Replies[verb]; replaced {
			if !say(reply) {
				return
			}
			continue
		}
		ok := true
		switch verb {
		case "EHLO":
			// The first line is a greeting; the extensions follow.
			ok = say("250-mailertest")
			for _, extension := range s.extensions(secured) {
				ok = ok && say("250-"+extension)
			}
			ok = ok && say("250 8BITMIME")
		case "STARTTLS":
			if !say("220 go ahead") {
				return
			}
			conn, secured = tls.Server(conn, s.tlsConfig()), true
			text = textproto.NewConn(conn)
		case "AUTH":
			mail.Username, mail.Password, ok = signIn(text, argument)
			ok = ok && say("235 welcome")
		case "MAIL":
			mail.From = address(argument)
			ok = say("250 ok")
		case "RCPT":
			mail.To = address(argument)
			ok = say("250 ok")
		case "DATA":
			if !say("354 go ahead") {
				return
			}
			data, readErr := readData(text.R)
			if readErr != nil {
				return
			}
			if reply, replaced := s.opts.Replies["."]; replaced {
				ok = say(reply)
				break
			}
			mail.Data, mail.Secured = data, secured
			s.mu.Lock()
			s.mails = append(s.mails, mail)
			s.mu.Unlock()
			ok = say("250 queued")
		case "QUIT":
			if !s.opts.DropOnQuit && !say("221 bye") {
				return
			}
			return
		default:
			ok = say("502 not implemented")
		}
		if !ok {
			return
		}
	}
}

func (s *Server) extensions(secured bool) []string {
	var extensions []string
	if s.opts.STARTTLS && !secured {
		extensions = append(extensions, "STARTTLS")
	}
	if s.opts.Auth != "" {
		extensions = append(extensions, "AUTH "+s.opts.Auth)
	}
	return extensions
}

// signIn accepts every name and password.
func signIn(text *textproto.Conn, argument string) (username, password string, ok bool) {
	mechanism, initial, _ := strings.Cut(argument, " ")
	if mechanism == "PLAIN" {
		raw, err := base64.StdEncoding.DecodeString(initial)
		parts := strings.Split(string(raw), "\x00")
		if err != nil || len(parts) != 3 {
			return "", "", false
		}
		return parts[1], parts[2], true
	}
	ask := func(prompt string) string {
		if text.PrintfLine("334 %s", base64.StdEncoding.EncodeToString([]byte(prompt))) != nil {
			return ""
		}
		line, err := text.ReadLine()
		if err != nil {
			return ""
		}
		answer, err := base64.StdEncoding.DecodeString(line)
		if err != nil {
			return ""
		}
		return string(answer)
	}
	username, password = ask("Username:"), ask("Password:")
	return username, password, username != ""
}

// address returns the part of "FROM:<a@b> BODY=8BITMIME" in angle brackets.
func address(argument string) string {
	_, rest, _ := strings.Cut(argument, "<")
	value, _, _ := strings.Cut(rest, ">")
	return value
}

// readData returns the message as it was sent, line endings included.
func readData(r *bufio.Reader) (string, error) {
	var data strings.Builder
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return "", err
		}
		if line == ".\r\n" {
			return data.String(), nil
		}
		data.WriteString(strings.TrimPrefix(line, "."))
	}
}

func certificate(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("mailertest: key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "mailertest"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("mailertest: certificate: %v", err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("mailertest: certificate: %v", err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}
