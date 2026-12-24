package playerportal

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http/httptest"
	"net/mail"
	"strings"
	"testing"
)

type smtpSession struct {
	commands []string
	message  string
}

// smtpServer accepts one session. refuse maps a command to its answer.
func smtpServer(t *testing.T, implicit, startTLS bool, refuse map[string]string) (*SMTPMailer, chan smtpSession) {
	t.Helper()
	issuer := httptest.NewTLSServer(nil)
	t.Cleanup(issuer.Close)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	config := &tls.Config{Certificates: issuer.TLS.Certificates}
	sessions := make(chan smtpSession, 1)
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		defer connection.Close()
		var session smtpSession
		defer func() { sessions <- session }()
		if implicit {
			connection = tls.Server(connection, config)
		}
		reader := bufio.NewReader(connection)
		fmt.Fprint(connection, "220 ready\r\n")
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimSpace(line)
			session.commands = append(session.commands, line)
			verb, _, _ := strings.Cut(line, " ")
			if answer := refuse[verb]; answer != "" {
				fmt.Fprint(connection, answer+"\r\n")
				continue
			}
			switch verb {
			case "EHLO":
				if startTLS {
					fmt.Fprint(connection, "250-local\r\n250-STARTTLS\r\n250 AUTH PLAIN\r\n")
				} else {
					fmt.Fprint(connection, "250-local\r\n250 AUTH PLAIN\r\n")
				}
			case "STARTTLS":
				fmt.Fprint(connection, "220 go\r\n")
				connection = tls.Server(connection, config)
				reader = bufio.NewReader(connection)
			case "AUTH":
				fmt.Fprint(connection, "235 ok\r\n")
			case "DATA":
				fmt.Fprint(connection, "354 go\r\n")
				var text strings.Builder
				for {
					part, err := reader.ReadString('\n')
					if err != nil || part == ".\r\n" {
						break
					}
					text.WriteString(strings.TrimPrefix(part, "."))
				}
				session.message = text.String()
				fmt.Fprint(connection, "250 queued\r\n")
			case "QUIT":
				fmt.Fprint(connection, "221 bye\r\n")
				return
			default:
				fmt.Fprint(connection, "250 ok\r\n")
			}
		}
	}()
	mailer, err := NewSMTPMailer(listener.Addr().String(), "mail-user", "mail-secret", "WYD <no-reply@example.com>")
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(issuer.Certificate())
	mailer.tls.RootCAs, mailer.implicitTLS = roots, implicit
	return mailer, sessions
}

func TestSMTPMailerSendsThroughTLS(t *testing.T) {
	body := "Olá!\n\nConta Ação:\nhttps://wyd.example.com/pt/new-password/#token=" + strings.Repeat("0123456789abcdef", 4) + "\n.\nFim\n"
	for name, implicit := range map[string]bool{"STARTTLS": false, "implicit": true} {
		t.Run(name, func(t *testing.T) {
			mailer, sessions := smtpServer(t, implicit, !implicit, nil)
			if err := mailer.Send(context.Background(), "one@example.com", "WYD: criar uma nova senha é fácil", body); err != nil {
				t.Fatal(err)
			}
			session := <-sessions
			parsed, err := mail.ReadMessage(strings.NewReader(session.message))
			if err != nil {
				t.Fatal(err)
			}
			subject, _ := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
			text, err := io.ReadAll(quotedprintable.NewReader(parsed.Body))
			if err != nil || strings.ReplaceAll(string(text), "\r\n", "\n") != body || subject != "WYD: criar uma nova senha é fácil" ||
				parsed.Header.Get("To") != "one@example.com" || !strings.Contains(parsed.Header.Get("From"), "no-reply@example.com") {
				t.Fatalf("subject=%q body=%q err=%v", subject, text, err)
			}
			if _, err := parsed.Header.Date(); err != nil || !strings.HasSuffix(parsed.Header.Get("Message-Id"), "@example.com>") {
				t.Fatalf("headers %v", parsed.Header)
			}
		})
	}
}

func TestSMTPMailerFailures(t *testing.T) {
	mailer, sessions := smtpServer(t, false, false, map[string]string{"STARTTLS": "502 not available"})
	if err := mailer.Send(context.Background(), "one@example.com", "x", "x"); err == nil {
		t.Fatal("sent a recovery link without TLS")
	}
	if text := fmt.Sprint((<-sessions).commands); strings.Contains(text, "AUTH") || strings.Contains(text, "MAIL") {
		t.Fatalf("sent %s without TLS", text)
	}
	mailer, _ = smtpServer(t, false, true, map[string]string{"RCPT": "550 one@example.com is unknown"})
	if err := mailer.Send(context.Background(), "one@example.com", "x", "x"); err == nil || err.Error() != "email recipient refused with code 550" {
		t.Fatalf("refused recipient: %v", err)
	}
	mailer, _ = smtpServer(t, true, false, nil)
	mailer.tls.RootCAs = x509.NewCertPool()
	if err := mailer.Send(context.Background(), "one@example.com", "x", "x"); err == nil {
		t.Fatal("accepted an unknown certificate")
	}
}

func TestSMTPMailerConfiguration(t *testing.T) {
	if mailer, err := NewSMTPMailer("", "", "", ""); mailer != nil || err != nil {
		t.Fatalf("empty configuration: %v %v", mailer, err)
	}
	for _, values := range [][4]string{{"smtp.example.com", "u", "p-secret", "a@example.com"}, {"smtp.example.com:587", "", "p-secret", "a@example.com"},
		{"smtp.example.com:587", "u", "", "a@example.com"}, {"smtp.example.com:587", "u", "p-secret", "nobody"}, {"", "u", "p-secret", "a@example.com"}} {
		if mailer, err := NewSMTPMailer(values[0], values[1], values[2], values[3]); mailer != nil || err == nil || strings.Contains(err.Error(), "p-secret") {
			t.Errorf("%v: %v %v", values, mailer, err)
		}
	}
	if mailer, err := NewSMTPMailer("smtp.example.com:465", "u", "p", "a@example.com"); err != nil || !mailer.implicitTLS {
		t.Fatalf("port 465: %v", err)
	}
}
