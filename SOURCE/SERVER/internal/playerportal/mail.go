package playerportal

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"
)

// Mailer sends one plain-text message. An error never contains the address.
type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}

// SMTPMailer uses the submission service of an email provider. It sends
// nothing without TLS: a message contains a recovery link.
type SMTPMailer struct {
	address, host, username, password string
	from                              *mail.Address
	implicitTLS                       bool
	tls                               *tls.Config
}

// NewSMTPMailer returns nil when no value is set, which disables recovery.
func NewSMTPMailer(address, username, password, from string) (*SMTPMailer, error) {
	if address == "" && username == "" && password == "" && from == "" {
		return nil, nil
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || port == "" || username == "" || password == "" {
		return nil, errors.New("portal: email needs WYD_SMTP_ADDRESS (host:port), WYD_SMTP_USERNAME, WYD_SMTP_PASSWORD and WYD_SMTP_FROM")
	}
	sender, err := mail.ParseAddress(from)
	if err != nil || !validEmail(strings.ToLower(sender.Address)) {
		return nil, errors.New("portal: WYD_SMTP_FROM is not an email address")
	}
	return &SMTPMailer{address: address, host: host, username: username, password: password, from: sender,
		implicitTLS: port == "465", tls: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}}, nil
}

// errEmailRefused marks a permanent answer of the provider.
var errEmailRefused = errors.New("refused")

func (m *SMTPMailer) Send(ctx context.Context, to, subject, body string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	step, err := m.send(ctx, to, m.message(to, subject, body, time.Now()))
	if err == nil {
		return nil
	}
	// The answer of a provider can repeat the address. Keep only its code.
	var refused *textproto.Error
	if errors.As(err, &refused) {
		if refused.Code >= 500 {
			return fmt.Errorf("email %s %w with code %d", step, errEmailRefused, refused.Code)
		}
		return fmt.Errorf("email %s refused with code %d", step, refused.Code)
	}
	return fmt.Errorf("email %s failed", step)
}

func (m *SMTPMailer) send(ctx context.Context, to string, message []byte) (step string, err error) {
	connection, err := (&net.Dialer{}).DialContext(ctx, "tcp", m.address)
	if err != nil {
		return "connection", err
	}
	defer connection.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = connection.SetDeadline(deadline)
	}
	if m.implicitTLS {
		connection = tls.Client(connection, m.tls)
	}
	client, err := smtp.NewClient(connection, m.host)
	if err != nil {
		return "greeting", err
	}
	defer client.Close()
	if !m.implicitTLS {
		if err := client.StartTLS(m.tls); err != nil {
			return "encryption", err
		}
	}
	if err := client.Auth(smtp.PlainAuth("", m.username, m.password, m.host)); err != nil {
		return "sign-in", err
	}
	if err := client.Mail(m.from.Address); err != nil {
		return "sender", err
	}
	if err := client.Rcpt(to); err != nil {
		return "recipient", err
	}
	writer, err := client.Data()
	if err != nil {
		return "content", err
	}
	if _, err := writer.Write(message); err != nil {
		return "content", err
	}
	if err := writer.Close(); err != nil {
		return "content", err
	}
	// The provider accepted the message. A failed QUIT does not change that.
	_ = client.Quit()
	return "", nil
}

func (m *SMTPMailer) message(to, subject, body string, now time.Time) []byte {
	var out bytes.Buffer
	_, domain, _ := strings.Cut(m.from.Address, "@")
	for _, header := range [][2]string{
		{"From", m.from.String()}, {"To", to}, {"Subject", mime.QEncoding.Encode("utf-8", subject)},
		{"Date", now.Format(time.RFC1123Z)}, {"Message-ID", "<" + token()[:32] + "@" + domain + ">"},
		{"Auto-Submitted", "auto-generated"}, {"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"}, {"Content-Transfer-Encoding", "quoted-printable"},
	} {
		out.WriteString(header[0] + ": " + header[1] + "\r\n")
	}
	out.WriteString("\r\n")
	encoder := quotedprintable.NewWriter(&out)
	_, _ = encoder.Write([]byte(strings.ReplaceAll(body, "\n", "\r\n")))
	_ = encoder.Close()
	return out.Bytes()
}

// resetToken returns the secret for the link and the value for the database.
func resetToken() (secret string, hash []byte) {
	secret = token()
	return secret, resetTokenHash(secret)
}

func resetTokenHash(secret string) []byte {
	raw, err := hex.DecodeString(secret)
	if err != nil || len(raw) != 32 || strings.ToLower(secret) != secret {
		return nil
	}
	return sha256Sum(raw)
}
