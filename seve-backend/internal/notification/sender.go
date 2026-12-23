package notification

import (
	"context"
	"fmt"
	"net"
	"net/smtp"
	"strings"
)

// Message is one queued email.
type Message struct {
	ID      string
	To      string
	Subject string
	Body    string
}

// Sender delivers mail over SMTP.
type Sender struct {
	host     string
	port     string
	username string
	password string
	from     string
}

// NewSender builds an SMTP sender. Credentials stay in this package.
func NewSender(host, port, username, password, from string) Sender {
	return Sender{host: host, port: port, username: username, password: password, from: from}
}

// Send delivers one message. The context is checked before the network call.
func (s Sender) Send(ctx context.Context, msg Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	addr := net.JoinHostPort(s.host, s.port)
	var auth smtp.Auth
	if s.username != "" {
		auth = smtp.PlainAuth("", s.username, s.password, s.host)
	}
	payload := strings.Join([]string{
		"From: " + s.from,
		"To: " + msg.To,
		"Subject: " + msg.Subject,
		"",
		msg.Body,
	}, "\r\n")
	if err := smtp.SendMail(addr, auth, s.from, []string{msg.To}, []byte(payload)); err != nil {
		return fmt.Errorf("send mail: %w", err)
	}
	return nil
}
