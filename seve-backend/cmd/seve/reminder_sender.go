package main

import (
	"context"

	"seve/internal/notification"
	"seve/internal/scheduling"
)

// reminderSender adapts the SMTP sender to the scheduling reminder port.
type reminderSender struct {
	sender notification.Sender
}

func (s reminderSender) Send(ctx context.Context, mail scheduling.Mail) error {
	return s.sender.Send(ctx, notification.Message{
		ID: mail.ID.String(), To: mail.To, Subject: mail.Subject, Body: mail.Body,
	})
}
