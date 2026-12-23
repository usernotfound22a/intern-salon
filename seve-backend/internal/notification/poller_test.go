package notification

import (
	"context"
	"errors"
	"testing"
	"time"
)

type memStore struct {
	pending []Message
	sent    map[string]time.Time
}

func (m *memStore) Pending(context.Context, int) ([]Message, error) {
	return m.pending, nil
}

func (m *memStore) MarkSent(_ context.Context, id string, at time.Time) error {
	if m.sent == nil {
		m.sent = map[string]time.Time{}
	}
	m.sent[id] = at
	return nil
}

type scripted struct{ fails int }

func (s *scripted) Send(context.Context, Message) error {
	if s.fails > 0 {
		s.fails--
		return errors.New("smtp refused")
	}
	return nil
}

func TestPollRetriesThenMarksSent(t *testing.T) {
	store := &memStore{pending: []Message{{ID: "1", To: "blair@example.com", Subject: "Visit", Body: "Haircut"}}}
	sender := &scripted{fails: 1}
	poller := NewPoller(store, sender, func() time.Time { return time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC) })
	if err := poller.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.sent["1"]; ok {
		t.Fatal("failed send was marked sent")
	}
	if err := poller.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.sent["1"]; !ok {
		t.Fatal("successful send was not marked")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := poller.Poll(ctx); err == nil {
		t.Fatal("cancelled poll continued")
	}
}
