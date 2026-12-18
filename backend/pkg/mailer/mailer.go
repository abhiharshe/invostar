// Package mailer sends transactional email. Sender is the seam handlers and the outbox worker
// depend on; SMTPSender talks to a real server and LogSender is the safe default when SMTP is
// not configured (it never logs message bodies, which can hold password-reset links).
package mailer

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"time"
)

// Message is one outgoing email. Text is required; HTML is optional (multipart/alternative).
type Message struct {
	To      []string
	Subject string
	Text    string
	HTML    string
}

// Sender delivers a message. Implementations must be safe for concurrent use.
type Sender interface {
	Send(ctx context.Context, msg Message) error
}

// TLS modes.
const (
	TLSStartTLS = "starttls" // plain connect, then require STARTTLS (default, port 587)
	TLSImplicit = "tls"      // TLS from the first byte (port 465)
	TLSNone     = "none"     // no encryption (local relays and tests only)
)

// Config is the SMTP configuration. Password is a secret: it comes from the environment only.
type Config struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string // address, e.g. no-reply@example.com
	FromName string
	TLSMode  string
	Timeout  time.Duration

	// TLSConfig overrides the TLS settings (tests with self-signed certificates). Nil in production.
	TLSConfig *tls.Config
}

// ConfigFromEnv reads SMTP_HOST, SMTP_PORT, SMTP_USERNAME, SMTP_PASSWORD, SMTP_FROM,
// SMTP_FROM_NAME, SMTP_TLS_MODE and SMTP_TIMEOUT_SECONDS.
func ConfigFromEnv() Config {
	port, _ := strconv.Atoi(os.Getenv("SMTP_PORT"))
	if port == 0 {
		port = 587
	}
	timeout, _ := strconv.Atoi(os.Getenv("SMTP_TIMEOUT_SECONDS"))
	if timeout <= 0 {
		timeout = 15
	}
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("SMTP_TLS_MODE")))
	if mode == "" {
		mode = TLSStartTLS
	}
	name := os.Getenv("SMTP_FROM_NAME")
	if name == "" {
		name = "Invostar"
	}
	return Config{
		Host:     strings.TrimSpace(os.Getenv("SMTP_HOST")),
		Port:     port,
		Username: os.Getenv("SMTP_USERNAME"),
		Password: os.Getenv("SMTP_PASSWORD"),
		From:     strings.TrimSpace(os.Getenv("SMTP_FROM")),
		FromName: name,
		TLSMode:  mode,
		Timeout:  time.Duration(timeout) * time.Second,
	}
}

// NewFromEnv returns an SMTPSender when SMTP_HOST and SMTP_FROM are set, otherwise a LogSender.
func NewFromEnv() (Sender, bool) {
	cfg := ConfigFromEnv()
	if cfg.Host == "" || cfg.From == "" {
		return LogSender{}, false
	}
	return NewSMTP(cfg), true
}

// LogSender records that a mail would have been sent, without its body. It reports success so
// the outbox drains in development.
type LogSender struct{}

// Send implements Sender.
func (LogSender) Send(_ context.Context, msg Message) error {
	slog.Info("mailer: SMTP not configured, email not sent",
		slog.Int("recipients", len(msg.To)), slog.String("subject", msg.Subject))
	return nil
}

// SMTPSender sends through an SMTP server.
type SMTPSender struct{ cfg Config }

// NewSMTP builds an SMTPSender.
func NewSMTP(cfg Config) *SMTPSender {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 15 * time.Second
	}
	if cfg.TLSMode == "" {
		cfg.TLSMode = TLSStartTLS
	}
	return &SMTPSender{cfg: cfg}
}

// Send implements Sender. It honours ctx cancellation and the configured timeout.
func (s *SMTPSender) Send(ctx context.Context, msg Message) error {
	if len(msg.To) == 0 {
		return errors.New("mailer: no recipients")
	}
	from, err := mail.ParseAddress(s.cfg.From)
	if err != nil {
		return fmt.Errorf("mailer: invalid SMTP_FROM: %w", err)
	}
	rcpts := make([]string, 0, len(msg.To))
	for _, to := range msg.To {
		a, err := mail.ParseAddress(to)
		if err != nil {
			return fmt.Errorf("mailer: invalid recipient: %w", err)
		}
		rcpts = append(rcpts, a.Address)
	}
	data, err := s.build(from.Address, rcpts, msg)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, s.cfg.Timeout)
	defer cancel()

	addr := net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port))
	d := net.Dialer{}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("mailer: dial: %w", err)
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	// Unblock a stuck exchange when ctx is cancelled.
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	tlsCfg := s.cfg.TLSConfig
	if tlsCfg == nil {
		tlsCfg = &tls.Config{ServerName: s.cfg.Host, MinVersion: tls.VersionTLS12}
	}
	if s.cfg.TLSMode == TLSImplicit {
		conn = tls.Client(conn, tlsCfg)
	}
	c, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("mailer: smtp handshake: %w", err)
	}
	defer c.Close()

	if s.cfg.TLSMode == TLSStartTLS {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("mailer: server does not offer STARTTLS (set SMTP_TLS_MODE=none only for trusted local relays)")
		}
		if err := c.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("mailer: starttls: %w", err)
		}
	}
	if s.cfg.Username != "" {
		// PlainAuth itself refuses to send credentials over an unencrypted non-local connection.
		if err := c.Auth(smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)); err != nil {
			return fmt.Errorf("mailer: auth: %w", err)
		}
	}
	if err := c.Mail(from.Address); err != nil {
		return fmt.Errorf("mailer: MAIL FROM: %w", err)
	}
	for _, r := range rcpts {
		if err := c.Rcpt(r); err != nil {
			return fmt.Errorf("mailer: RCPT TO: %w", err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("mailer: DATA: %w", err)
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("mailer: write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mailer: end of data: %w", err)
	}
	return c.Quit()
}

// header strips CR/LF so user-influenced values cannot inject headers.
func header(v string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(v)
}

func (s *SMTPSender) build(from string, to []string, msg Message) ([]byte, error) {
	var b bytes.Buffer
	fromHdr := (&mail.Address{Name: s.cfg.FromName, Address: from}).String()
	fmt.Fprintf(&b, "From: %s\r\n", header(fromHdr))
	fmt.Fprintf(&b, "To: %s\r\n", header(strings.Join(to, ", ")))
	fmt.Fprintf(&b, "Subject: %s\r\n", mimeQ(header(msg.Subject)))
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().UTC().Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\n")
	if msg.HTML == "" {
		b.WriteString("Content-Type: text/plain; charset=utf-8\r\n\r\n")
		b.WriteString(crlf(msg.Text))
		return b.Bytes(), nil
	}
	const boundary = "invostar-alt-boundary"
	fmt.Fprintf(&b, "Content-Type: multipart/alternative; boundary=%s\r\n\r\n", boundary)
	fmt.Fprintf(&b, "--%s\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n", boundary, crlf(msg.Text))
	fmt.Fprintf(&b, "--%s\r\nContent-Type: text/html; charset=utf-8\r\n\r\n%s\r\n", boundary, crlf(msg.HTML))
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return b.Bytes(), nil
}

func crlf(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\n", "\r\n")
}

func mimeQ(s string) string {
	for _, r := range s {
		if r > 126 || r < 32 {
			return mime.QEncoding.Encode("utf-8", s)
		}
	}
	return s
}
