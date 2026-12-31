// Package mailer sends plain-text email over SMTP.
//
// It exists for the few messages the console sends to one person, such as a link to
// choose a new password. Any provider that speaks SMTP works; there is no other
// dependency.
package mailer

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

// sendTimeout bounds one message, from the connection to the server taking it.
const sendTimeout = 30 * time.Second

// ErrPlaintext refuses to send a password reset link, or the SMTP password, in the clear.
var ErrPlaintext = errors.New("mailer: the SMTP server does not offer TLS")

// Config says how to reach the SMTP server.
type Config struct {
	// Address is host:port. Port 465 is TLS from the start; any other must offer STARTTLS.
	Address  string
	Username string
	Password string
	// From is the sender, as in "Tract <no-reply@example.com>".
	From string
	// TLS adjusts the connection. Nil is what production uses.
	TLS *tls.Config
}

// SMTP sends messages through one server.
type SMTP struct {
	cfg  Config
	host string
	port string
	from *mail.Address
}

// New checks the configuration without connecting.
func New(cfg Config) (*SMTP, error) {
	host, port, err := net.SplitHostPort(cfg.Address)
	if err != nil || host == "" || port == "" {
		return nil, fmt.Errorf("mailer: the SMTP address must be host:port, got %q", cfg.Address)
	}
	from, err := mail.ParseAddress(cfg.From)
	if err != nil {
		return nil, fmt.Errorf("mailer: the sender must be an address like \"Tract <no-reply@example.com>\": %w", err)
	}
	return &SMTP{cfg: cfg, host: host, port: port, from: from}, nil
}

// Send delivers one message to one address.
func (s *SMTP) Send(ctx context.Context, to, subject, text string) error {
	rcpt, err := mail.ParseAddress(to)
	if err != nil {
		return fmt.Errorf("mailer: recipient: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()

	client, err := s.connect(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	if s.cfg.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.host)); err != nil {
			return fmt.Errorf("mailer: sign in to %s: %w", s.host, err)
		}
	}
	if err := client.Mail(s.from.Address); err != nil {
		return fmt.Errorf("mailer: %w", err)
	}
	if err := client.Rcpt(rcpt.Address); err != nil {
		return fmt.Errorf("mailer: %w", err)
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("mailer: %w", err)
	}
	if _, err := w.Write(s.message(rcpt, subject, text, time.Now())); err != nil {
		return fmt.Errorf("mailer: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mailer: %w", err)
	}
	// The message is accepted; a server that is rude about goodbyes changes nothing.
	_ = client.Quit()
	return nil
}

func (s *SMTP) connect(ctx context.Context) (*smtp.Client, error) {
	tlsConfig := &tls.Config{ServerName: s.host, MinVersion: tls.VersionTLS12}
	if s.cfg.TLS != nil {
		tlsConfig = s.cfg.TLS
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", s.cfg.Address)
	if err != nil {
		return nil, fmt.Errorf("mailer: connect: %w", err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	implicit := s.port == "465"
	if implicit {
		conn = tls.Client(conn, tlsConfig)
	}
	client, err := smtp.NewClient(conn, s.host)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("mailer: greet: %w", err)
	}
	if implicit {
		return client, nil
	}
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(tlsConfig); err != nil {
			_ = client.Close()
			return nil, fmt.Errorf("mailer: start TLS: %w", err)
		}
	} else if !isLoopback(s.host) {
		_ = client.Close()
		return nil, ErrPlaintext
	}
	return client, nil
}

// isLoopback lets a local mail catcher work in development without TLS.
func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (s *SMTP) message(to *mail.Address, subject, text string, at time.Time) []byte {
	var b bytes.Buffer
	header := func(name, value string) { fmt.Fprintf(&b, "%s: %s\r\n", name, value) }
	domain := s.from.Address[strings.LastIndex(s.from.Address, "@")+1:]
	header("From", s.from.String())
	header("To", (&mail.Address{Address: to.Address}).String())
	// Encoding also takes out line breaks, which would otherwise start a new header.
	header("Subject", mime.QEncoding.Encode("utf-8", oneLine(subject)))
	header("Date", at.Format(time.RFC1123Z))
	header("Message-ID", "<"+rand.Text()+"@"+domain+">")
	header("Auto-Submitted", "auto-generated")
	header("MIME-Version", "1.0")
	header("Content-Type", "text/plain; charset=utf-8")
	header("Content-Transfer-Encoding", "quoted-printable")
	b.WriteString("\r\n")
	body := quotedprintable.NewWriter(&b)
	_, _ = body.Write([]byte(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")))
	_ = body.Close()
	b.WriteString("\r\n")
	return b.Bytes()
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
