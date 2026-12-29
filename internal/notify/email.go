package notify

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	_ "embed" // puts the template into the binary
	"errors"
	"fmt"
	"html/template"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"
)

// Sending an email takes several requests to the server, so it gets more time than the other channels.
const emailTimeout = 30 * time.Second

//go:embed templates/email.html
var emailHTML string

var emailTemplate = template.Must(template.New("email").Funcs(template.FuncMap{
	"row":  func(name, value string) [2]string { return [2]string{name, value} },
	"time": func(t time.Time) string { return t.Format("2 Jan 2006, 15:04:05 UTC") },
}).Parse(emailHTML))

// EmailConfig describes the mail server and the addresses.
type EmailConfig struct {
	Addr     string // host:port of the mail server
	Username string // empty when the server needs no password
	Password string
	From     string
	To       string
}

// Email sends messages to one address through a mail server.
type Email struct {
	addr      string
	auth      smtp.Auth // nil when the server needs no password
	from      *mail.Address
	to        *mail.Address
	tlsConfig *tls.Config
	directTLS bool // the connection is encrypted from the start, without STARTTLS
}

// NewEmail returns a sender for the given server and addresses.
func NewEmail(cfg EmailConfig) (*Email, error) {
	host, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil || host == "" || port == "" {
		return nil, fmt.Errorf("mail server %q must look like smtp.example.com:587", cfg.Addr)
	}

	from, err := mail.ParseAddress(cfg.From)
	if err != nil {
		return nil, fmt.Errorf("sender address %q: %w", cfg.From, err)
	}

	to, err := mail.ParseAddress(cfg.To)
	if err != nil {
		return nil, fmt.Errorf("recipient address %q: %w", cfg.To, err)
	}

	email := &Email{
		addr:      cfg.Addr,
		from:      from,
		to:        to,
		tlsConfig: &tls.Config{ServerName: host},
		directTLS: port == "465" || port == "2465",
	}

	if cfg.Username != "" {
		email.auth = smtp.PlainAuth("", cfg.Username, cfg.Password, host)
	}

	return email, nil
}

// Send delivers one alert.
func (e *Email) Send(ctx context.Context, alert Alert) error {
	msg, err := e.message(alert, time.Now())
	if err != nil {
		return fmt.Errorf("create email: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, emailTimeout)
	defer cancel()

	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", e.addr)
	if err != nil {
		return fmt.Errorf("connect to mail server: %w", err)
	}
	defer func() { _ = conn.Close() }()

	// The smtp package knows nothing about ctx, so the end of ctx closes the connection.
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	if err := e.deliver(conn, msg); err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}

		return fmt.Errorf("send email: %w", err)
	}

	return nil
}

func (e *Email) deliver(conn net.Conn, msg []byte) error {
	if e.directTLS {
		conn = tls.Client(conn, e.tlsConfig)
	}

	client, err := smtp.NewClient(conn, e.tlsConfig.ServerName)
	if err != nil {
		return err
	}

	if !e.directTLS {
		if err := e.startTLS(client); err != nil {
			return err
		}
	}

	if e.auth != nil {
		if err := client.Auth(e.auth); err != nil {
			return fmt.Errorf("log in: %w", err)
		}
	}

	if err := client.Mail(e.from.Address); err != nil {
		return fmt.Errorf("sender: %w", err)
	}

	if err := client.Rcpt(e.to.Address); err != nil {
		return fmt.Errorf("recipient: %w", err)
	}

	w, err := client.Data()
	if err != nil {
		return err
	}

	if _, err := w.Write(msg); err != nil {
		return err
	}

	// The server accepts the message here.
	if err := w.Close(); err != nil {
		return err
	}

	// The message is already delivered, so an error now must not cause a retry.
	_ = client.Quit()

	return nil
}

// startTLS encrypts the connection. Only a server without a password may do without it.
func (e *Email) startTLS(client *smtp.Client) error {
	if ok, _ := client.Extension("STARTTLS"); ok {
		return client.StartTLS(e.tlsConfig)
	}

	if e.auth != nil {
		return errors.New("the server does not support STARTTLS, the password is not sent")
	}

	return nil
}

// message returns the email with its headers. It has a plain and an HTML version, and the mail client picks one.
func (e *Email) message(alert Alert, now time.Time) ([]byte, error) {
	var page bytes.Buffer
	if err := emailTemplate.Execute(&page, alert); err != nil {
		return nil, err
	}

	_, domain, _ := strings.Cut(e.from.Address, "@")

	var b bytes.Buffer
	parts := multipart.NewWriter(&b)

	for _, header := range [][2]string{
		{"From", e.from.String()},
		{"To", e.to.String()},
		{"Subject", mime.QEncoding.Encode("utf-8", alert.Title())},
		{"Date", now.UTC().Format(time.RFC1123Z)},
		{"Message-ID", "<" + rand.Text() + "@" + domain + ">"},
		{"Auto-Submitted", "auto-generated"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "multipart/alternative; boundary=" + parts.Boundary()},
	} {
		fmt.Fprintf(&b, "%s: %s\r\n", header[0], header[1])
	}
	b.WriteString("\r\n")

	// The best version comes last.
	if err := writePart(parts, "text/plain", alert.Text()+"\n"); err != nil {
		return nil, err
	}

	if err := writePart(parts, "text/html", page.String()); err != nil {
		return nil, err
	}

	if err := parts.Close(); err != nil {
		return nil, err
	}

	return b.Bytes(), nil
}

func writePart(parts *multipart.Writer, contentType, text string) error {
	part, err := parts.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {contentType + "; charset=utf-8"},
		"Content-Transfer-Encoding": {"quoted-printable"},
	})
	if err != nil {
		return err
	}

	body := quotedprintable.NewWriter(part)
	if _, err := body.Write([]byte(text)); err != nil {
		return err
	}

	return body.Close()
}
