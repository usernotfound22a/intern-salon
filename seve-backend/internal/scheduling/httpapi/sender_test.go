package httpapi_test

import (
	"context"

	"seve/internal/scheduling"
)

type nopSender struct{}

func (nopSender) Send(context.Context, scheduling.Mail) error { return nil }
