package mailer_test

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/invostar/invostar/pkg/mailer"
)

type captured struct {
	mu       sync.Mutex
	from     string
	rcpts    []string
	data     string
	authLine string
	tlsUsed  bool
}

func selfSigned(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "127.0.0.1"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// fakeSMTP serves one connection. mode: "starttls", "tls" or "none".
func fakeSMTP(t *testing.T, mode string, cert tls.Certificate) (port string, cap *captured) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	cap = &captured{}
	tlsCfg := &tls.Config{Certificates: []tls.Certificate{cert}}
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		if mode == "tls" {
			conn = tls.Server(conn, tlsCfg)
			cap.tlsUsed = true
		}
		r := bufio.NewReader(conn)
		w := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
		w("220 fake ESMTP")
		inData := false
		var body strings.Builder
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if inData {
				if line == "." {
					inData = false
					cap.mu.Lock()
					cap.data = body.String()
					cap.mu.Unlock()
					w("250 queued")
					continue
				}
				body.WriteString(strings.TrimPrefix(line, ".") + "\n")
				continue
			}
			up := strings.ToUpper(line)
			switch {
			case strings.HasPrefix(up, "EHLO"):
				ext := "250-fake\r\n250-AUTH PLAIN"
				if mode == "starttls" && !cap.tlsUsed {
					ext += "\r\n250-STARTTLS"
				}
				w(ext + "\r\n250 8BITMIME")
			case up == "STARTTLS":
				w("220 go ahead")
				conn = tls.Server(conn, tlsCfg)
				r = bufio.NewReader(conn)
				w = func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
				cap.tlsUsed = true
			case strings.HasPrefix(up, "AUTH PLAIN"):
				cap.authLine = line
				w("235 ok")
			case strings.HasPrefix(up, "MAIL FROM:"):
				cap.from = line
				w("250 ok")
			case strings.HasPrefix(up, "RCPT TO:"):
				cap.rcpts = append(cap.rcpts, line)
				w("250 ok")
			case up == "DATA":
				inData = true
				w("354 go")
			case up == "QUIT":
				w("221 bye")
				return
			default:
				w("250 ok")
			}
		}
	}()
	_, p, _ := net.SplitHostPort(ln.Addr().String())
	return p, cap
}

func portInt(p string) int {
	n := 0
	for _, c := range p {
		n = n*10 + int(c-'0')
	}
	return n
}

func TestSMTPSenderModes(t *testing.T) {
	cert := selfSigned(t)
	pool := x509.NewCertPool()
	leaf, _ := x509.ParseCertificate(cert.Certificate[0])
	pool.AddCert(leaf)
	clientTLS := &tls.Config{RootCAs: pool, ServerName: "127.0.0.1", MinVersion: tls.VersionTLS12}

	for _, mode := range []string{"none", "starttls", "tls"} {
		t.Run(mode, func(t *testing.T) {
			port, cap := fakeSMTP(t, mode, cert)
			s := mailer.NewSMTP(mailer.Config{
				Host: "127.0.0.1", Port: portInt(port), Username: "user", Password: "secret",
				From: "no-reply@example.com", FromName: "Invostar", TLSMode: mode, Timeout: 5 * time.Second, TLSConfig: clientTLS,
			})
			err := s.Send(context.Background(), mailer.Message{
				To: []string{"jane@example.com"}, Subject: "Reset\r\nBcc: evil@example.com", Text: "Hello\n.dot line\nlink",
			})
			if err != nil {
				t.Fatalf("send: %v", err)
			}
			cap.mu.Lock()
			defer cap.mu.Unlock()
			if !strings.Contains(cap.from, "no-reply@example.com") || len(cap.rcpts) != 1 || !strings.Contains(cap.rcpts[0], "jane@example.com") {
				t.Fatalf("envelope wrong: from=%q rcpts=%v", cap.from, cap.rcpts)
			}
			if mode != "none" && !cap.tlsUsed {
				t.Fatal("expected an encrypted session")
			}
			if !strings.Contains(cap.data, "Subject: Reset  Bcc: evil@example.com") || strings.Contains(cap.data, "\nBcc:") {
				t.Fatalf("header injection not neutralised:\n%s", cap.data)
			}
			if !strings.Contains(cap.data, ".dot line") {
				t.Fatalf("body dot line lost:\n%s", cap.data)
			}
			want := base64.StdEncoding.EncodeToString([]byte("\x00user\x00secret"))
			if !strings.HasSuffix(cap.authLine, want) {
				t.Fatalf("auth line %q", cap.authLine)
			}
		})
	}
}

func TestSMTPSenderRequiresSTARTTLSWhenConfigured(t *testing.T) {
	port, _ := fakeSMTP(t, "none", tls.Certificate{}) // server never offers STARTTLS
	s := mailer.NewSMTP(mailer.Config{Host: "127.0.0.1", Port: portInt(port), From: "a@example.com", TLSMode: "starttls", Timeout: 3 * time.Second})
	if err := s.Send(context.Background(), mailer.Message{To: []string{"b@example.com"}, Subject: "x", Text: "y"}); err == nil {
		t.Fatal("expected refusal to send in clear when STARTTLS is required")
	}
}

func TestNewFromEnvFallsBackToLogSender(t *testing.T) {
	t.Setenv("SMTP_HOST", "")
	t.Setenv("SMTP_FROM", "")
	s, configured := mailer.NewFromEnv()
	if configured {
		t.Fatal("expected unconfigured")
	}
	if err := s.Send(context.Background(), mailer.Message{To: []string{"a@example.com"}, Subject: "s", Text: "secret-body"}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SMTP_HOST", "smtp.example.com")
	t.Setenv("SMTP_FROM", "x@example.com")
	if _, configured := mailer.NewFromEnv(); !configured {
		t.Fatal("expected configured")
	}
}
