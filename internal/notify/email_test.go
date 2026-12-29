package notify

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http/httptest"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mailServer is a small SMTP server that remembers what it has got.
type mailServer struct {
	cert      *tls.Certificate // nil turns STARTTLS off
	directTLS bool
	refuse    string // command that gets an error

	encrypted bool
	auth      string
	message   string
}

// serve handles one connection.
func (s *mailServer) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()

	if s.directTLS {
		conn = tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{*s.cert}})
		s.encrypted = true
	}

	r := bufio.NewReader(conn)
	reply := func(line string) { _, _ = io.WriteString(conn, line+"\r\n") }
	reply("220 test")

	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}

		command, argument, _ := strings.Cut(strings.TrimSpace(line), " ")
		switch {
		case command == s.refuse:
			reply("550 refused")
		case command == "EHLO" && s.cert != nil && !s.encrypted:
			reply("250-test\r\n250 STARTTLS")
		case command == "EHLO":
			reply("250-test\r\n250 AUTH PLAIN")
		case command == "STARTTLS":
			reply("220 ready")
			conn = tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{*s.cert}})
			r = bufio.NewReader(conn)
			s.encrypted = true
		case command == "AUTH":
			s.auth = strings.TrimPrefix(argument, "PLAIN ")
			reply("235 ok")
		case command == "DATA":
			reply("354 go on")
			for {
				line, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if line == ".\r\n" {
					break
				}
				s.message += line
			}
			reply("250 accepted")
		case command == "QUIT":
			return // without an answer: the message is accepted already
		default:
			reply("250 ok")
		}
	}
}

// send delivers one message to the server and waits until the connection is closed.
func (s *mailServer) send(t *testing.T, tlsConfig *tls.Config, password string) error {
	t.Helper()

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	done := make(chan struct{})
	go func() {
		defer close(done)
		if conn, err := listener.Accept(); err == nil {
			s.serve(conn)
		}
	}()

	cfg := EmailConfig{Addr: listener.Addr().String(), From: "Uptime <uptime@example.com>", To: "me@example.org"}
	if password != "" {
		cfg.Username, cfg.Password = "user", password
	}

	email, err := NewEmail(cfg)
	require.NoError(t, err)
	email.directTLS = s.directTLS
	if tlsConfig != nil {
		email.tlsConfig = tlsConfig
	}

	err = email.Send(t.Context(), downAlert)
	require.NoError(t, listener.Close())
	<-done

	return err
}

// newCertificate returns a certificate for 127.0.0.1 and client settings that trust it.
func newCertificate(t *testing.T) (*tls.Certificate, *tls.Config) {
	t.Helper()

	server := httptest.NewTLSServer(nil)
	t.Cleanup(server.Close)

	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())

	return &server.TLS.Certificates[0], &tls.Config{ServerName: "127.0.0.1", RootCAs: roots}
}

func TestEmailSend(t *testing.T) {
	cert, tlsConfig := newCertificate(t)

	for name, server := range map[string]*mailServer{
		"STARTTLS":   {cert: cert},
		"direct TLS": {cert: cert, directTLS: true},
	} {
		t.Run(name, func(t *testing.T) {
			require.NoError(t, server.send(t, tlsConfig, "SECRET"))
			assert.True(t, server.encrypted)

			auth, err := base64.StdEncoding.DecodeString(server.auth)
			require.NoError(t, err)
			assert.Equal(t, "\x00user\x00SECRET", string(auth))

			msg, err := mail.ReadMessage(strings.NewReader(server.message))
			require.NoError(t, err)
			assert.Equal(t, `"Uptime" <uptime@example.com>`, msg.Header.Get("From"))
			assert.Equal(t, "<me@example.org>", msg.Header.Get("To"))

			for _, r := range server.message {
				require.Less(t, r, rune(128), "an email must be sent as ASCII")
			}

			subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
			require.NoError(t, err)
			assert.Equal(t, downAlert.Title(), subject)

			_, err = msg.Header.Date()
			require.NoError(t, err)

			parts := readParts(t, msg)
			require.Len(t, parts, 2)
			assert.Equal(t, downAlert.Text()+"\n", parts["text/plain; charset=utf-8"])
			assert.Contains(t, parts["text/html; charset=utf-8"], "A &amp; &lt;B&gt;")
		})
	}
}

// readParts returns the versions of the message by their type.
func readParts(t *testing.T, msg *mail.Message) map[string]string {
	t.Helper()

	kind, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	require.NoError(t, err)
	require.Equal(t, "multipart/alternative", kind)

	parts := make(map[string]string)
	reader := multipart.NewReader(msg.Body, params["boundary"])
	for {
		// NextPart also decodes quoted-printable.
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			return parts
		}
		require.NoError(t, err)

		body, err := io.ReadAll(part)
		require.NoError(t, err)
		parts[part.Header.Get("Content-Type")] = strings.ReplaceAll(string(body), "\r\n", "\n")
	}
}

func TestEmailHTML(t *testing.T) {
	render := func(a Alert) string {
		var page strings.Builder
		require.NoError(t, emailTemplate.Execute(&page, a))
		assert.NotContains(t, page.String(), "<B>", "the name must be escaped")
		assert.NotContains(t, page.String(), "<nil>", "the reason must be escaped")

		return page.String()
	}

	down := render(downAlert)
	assert.Contains(t, down, ">Down<")
	assert.Contains(t, down, "29 Dec 2026, 10:14:05 UTC")

	up := render(upAlert)
	assert.Contains(t, up, ">Up again<")
	assert.Contains(t, up, "was down for 2 h 5 min")
	assert.Contains(t, up, "29 Dec 2026, 12:19:05 UTC")
}

func TestEmailWithoutTLS(t *testing.T) {
	server := &mailServer{}
	require.ErrorContains(t, server.send(t, nil, "SECRET"), "STARTTLS")
	assert.Empty(t, server.auth, "the password must not be sent in plain text")

	server = &mailServer{}
	require.NoError(t, server.send(t, nil, ""))
	assert.Contains(t, server.message, "multipart/alternative")
}

func TestEmailErrors(t *testing.T) {
	cert, tlsConfig := newCertificate(t)

	t.Run("wrong password", func(t *testing.T) {
		err := (&mailServer{cert: cert, refuse: "AUTH"}).send(t, tlsConfig, "SECRET")
		require.ErrorContains(t, err, "log in: 550")
		assert.NotContains(t, err.Error(), "SECRET")
	})

	t.Run("unknown recipient", func(t *testing.T) {
		err := (&mailServer{refuse: "RCPT"}).send(t, nil, "")
		assert.ErrorContains(t, err, "recipient: 550")
	})

	t.Run("untrusted certificate", func(t *testing.T) {
		err := (&mailServer{cert: cert}).send(t, nil, "SECRET")
		assert.ErrorContains(t, err, "certificate")
	})
}

// A server that accepts the connection and keeps silent must not block the channel forever.
func TestEmailStopsWithContext(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = listener.Close() }()

	email, err := NewEmail(EmailConfig{Addr: listener.Addr().String(), From: "a@example.com", To: "b@example.com"})
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	started := time.Now()
	require.ErrorIs(t, email.Send(ctx, downAlert), context.DeadlineExceeded)
	assert.Less(t, time.Since(started), 5*time.Second)
}

func TestNewEmail(t *testing.T) {
	valid := EmailConfig{Addr: "smtp.example.com:465", From: "a@example.com", To: "b@example.com"}
	email, err := NewEmail(valid)
	require.NoError(t, err)
	assert.True(t, email.directTLS)

	for want, change := range map[string]func(*EmailConfig){
		"mail server":       func(c *EmailConfig) { c.Addr = "smtp.example.com" },
		"sender address":    func(c *EmailConfig) { c.From = "uptime" },
		"recipient address": func(c *EmailConfig) { c.To = "a@example.com, b@example.com" },
	} {
		cfg := valid
		change(&cfg)
		_, err := NewEmail(cfg)
		assert.ErrorContains(t, err, want)
	}
}
