package notification

import (
	"context"
	"time"
)

// Store reads mail that has not been sent and records delivery.
type Store interface {
	Pending(ctx context.Context, limit int) ([]Message, error)
	MarkSent(ctx context.Context, id string, at time.Time) error
}

// Delivery sends one message.
type Delivery interface {
	Send(ctx context.Context, msg Message) error
}

// Poller delivers pending mail and leaves a failed send queued.
type Poller struct {
	store    Store
	delivery Delivery
	now      func() time.Time
}

// NewPoller wires the mail poller. now may be nil and then uses the system clock.
func NewPoller(store Store, delivery Delivery, now func() time.Time) *Poller {
	if now == nil {
		now = time.Now
	}
	return &Poller{store: store, delivery: delivery, now: now}
}

// Run polls until the context is cancelled.
func (p *Poller) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		_ = p.Poll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Poll sends the current pending batch. A send failure leaves that row for a later poll.
func (p *Poller) Poll(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	pending, err := p.store.Pending(ctx, 20)
	if err != nil {
		return err
	}
	for _, msg := range pending {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := p.delivery.Send(ctx, msg); err != nil {
			continue
		}
		if err := p.store.MarkSent(ctx, msg.ID, p.now().UTC()); err != nil {
			return err
		}
	}
	return nil
}
