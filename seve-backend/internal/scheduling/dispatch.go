package scheduling

import (
	"context"
	"errors"
	"time"

	"seve/internal/platform"
)

// DispatchReminders sends or skips every reminder that is due at the scheduling clock.
// It does not read cancellation notices, time blocks, or location and professional state.
func (s *Service) DispatchReminders(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	now := s.clock.Now()
	due, err := s.repo.DueCandidates(ctx, now, reminderBatch)
	if err != nil {
		return err
	}
	var failed error
	for _, candidate := range due {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.deliver(ctx, candidate, now); err != nil && failed == nil {
			failed = err
		}
	}
	return failed
}

func (s *Service) deliver(ctx context.Context, candidate ReminderCandidate, now time.Time) error {
	return s.repo.DeliverReminder(ctx, candidate.AppointmentID, candidate.Kind, now, func(rec Record) (Decision, error) {
		decision := Decide(rec, candidate.Kind, now)
		if decision.Action != ActionSend {
			return decision, nil
		}
		id, err := platform.NewMailID(s.ids)
		if err != nil {
			return Decision{}, err
		}
		decision.Mail.ID = id
		decision.Mail.CreatedAt = now.UTC()
		if s.sender == nil {
			return Decision{}, errors.New("reminder sender is not configured")
		}
		if err := s.sender.Send(ctx, decision.Mail); err != nil {
			return Decision{}, err
		}
		return decision, nil
	})
}

// RunReminders delivers due reminders until the context is cancelled.
// A call waits for the previous one to return before it starts another.
func (s *Service) RunReminders(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		_ = s.DispatchReminders(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
