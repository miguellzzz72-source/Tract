package mailer

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"io"
	"math/big"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeServer takes one message, over STARTTLS when it has a certificate.
type fakeServer struct {
	addr string
	got  chan string
	auth chan string
}

func startServer(t *testing.T, cert *tls.Certificate) *fakeServer {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })
	s := &fakeServer{addr: l.Addr().String(), got: make(chan string, 1), auth: make(chan string, 1)}
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		r, say := bufio.NewReader(conn), func(line string) { _, _ = io.WriteString(conn, line+"\r\n") }
		say("220 test")
		secure := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			switch verb := strings.ToUpper(strings.Fields(line + " x")[0]); verb {
			case "EHLO":
				if cert != nil && !secure {
					say("250-test")
					say("250 STARTTLS")
				} else {
					say("250-test")
					say("250 AUTH PLAIN")
				}
			case "STARTTLS":
				say("220 go")
				conn = tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{*cert}})
				r, secure = bufio.NewReader(conn), true
			case "AUTH":
				s.auth <- strings.TrimSpace(line)
				say("235 ok")
			case "DATA":
				say("354 go")
				var b strings.Builder
				for {
					l, err := r.ReadString('\n')
					if err != nil || l == ".\r\n" {
						break
					}
					b.WriteString(l)
				}
				s.got <- b.String()
				say("250 ok")
			case "QUIT":
				say("221 bye")
				return
			default:
				say("250 ok")
			}
		}
	}()
	return s
}

func selfSigned(t *testing.T) (*tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.NoError(t, err)
	leaf, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}

func TestSendOverTLS(t *testing.T) {
	cert, pool := selfSigned(t)
	server := startServer(t, cert)
	m, err := New(Config{Address: server.addr, Username: "u", Password: "p", From: "Tract <no-reply@tract.com>",
		TLS: &tls.Config{RootCAs: pool, ServerName: "127.0.0.1"}})
	require.NoError(t, err)

	long := "https://app.tract.com/app/#/nova-senha/" + strings.Repeat("a1B2=", 30)
	require.NoError(t, m.Send(t.Context(), "ana@empresa.com", "Senha nova\r\nBcc: outro@x.com", "Olá!\n\n"+long+"\n.\nfim\n"))
	assert.Contains(t, <-server.auth, "AUTH PLAIN")

	msg, err := mail.ReadMessage(strings.NewReader(strings.ReplaceAll(<-server.got, "\r\n..", "\r\n.")))
	require.NoError(t, err)
	assert.Equal(t, `"Tract" <no-reply@tract.com>`, msg.Header.Get("From"))
	assert.Equal(t, "<ana@empresa.com>", msg.Header.Get("To"))
	assert.Empty(t, msg.Header.Get("Bcc"), "a subject must not start a header")
	subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	require.NoError(t, err)
	assert.Equal(t, "Senha nova Bcc: outro@x.com", subject)
	assert.Contains(t, msg.Header.Get("Message-Id"), "@tract.com>")
	body, err := io.ReadAll(quotedprintable.NewReader(msg.Body))
	require.NoError(t, err)
	text := strings.ReplaceAll(string(body), "\r\n", "\n")
	assert.Contains(t, text, "Olá!")
	assert.Contains(t, text, long+"\n", "the link must survive the line limit of email")
	assert.Contains(t, text, "\n.\nfim")
}

func TestSendRefusesACertificateItDoesNotTrust(t *testing.T) {
	cert, _ := selfSigned(t)
	server := startServer(t, cert)
	m, err := New(Config{Address: server.addr, From: "no-reply@tract.com"})
	require.NoError(t, err)
	assert.ErrorContains(t, m.Send(t.Context(), "ana@empresa.com", "x", "y"), "TLS")
}

func TestPlaintextIsForThisMachineOnly(t *testing.T) {
	server := startServer(t, nil)
	m, err := New(Config{Address: server.addr, From: "no-reply@tract.com"})
	require.NoError(t, err)
	assert.NoError(t, m.Send(t.Context(), "ana@empresa.com", "x", "y"))

	other := startServer(t, nil)
	m, err = New(Config{Address: other.addr, From: "no-reply@tract.com"})
	require.NoError(t, err)
	m.host = "mail.example.com"
	assert.ErrorIs(t, m.Send(t.Context(), "ana@empresa.com", "x", "y"), ErrPlaintext)
}

func TestNewRefusesABadConfiguration(t *testing.T) {
	for _, cfg := range []Config{
		{Address: "smtp.example.com", From: "a@b.com"}, {Address: ":587", From: "a@b.com"}, {Address: "smtp.example.com:587", From: "Tract"},
	} {
		_, err := New(cfg)
		assert.Error(t, err, "%+v", cfg)
	}
}
