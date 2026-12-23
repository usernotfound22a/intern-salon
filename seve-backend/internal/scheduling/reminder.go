package scheduling

import (
	"context"
	"strings"
	"time"

	"seve/internal/platform"
)

const (
	KindDayBefore  = "day_before"
	KindHourBefore = "hour_before"
	ActionNone     = ""
	ActionSend     = "send"
	ActionSkip     = "skip"
	reminderGrace  = 15 * time.Minute
	reminderBatch  = 200
)

// Sender delivers one reminder while the visit row is locked.
type Sender interface {
	Send(ctx context.Context, mail Mail) error
}

// ReminderCandidate is one visit and one reminder kind whose window is open.
type ReminderCandidate struct {
	AppointmentID platform.AppointmentID
	Kind          string
}

// Decision is the outcome of rechecking one locked visit.
type Decision struct {
	Action string
	Mail   Mail
}

func reminderWindow(start time.Time, kind string, now time.Time) (time.Time, bool) {
	switch kind {
	case KindDayBefore:
		due := start.Add(-24 * time.Hour)
		return due, !now.Before(due) && now.Before(start.Add(-time.Hour))
	case KindHourBefore:
		due := start.Add(-time.Hour)
		return due, !now.Before(due) && now.Before(start)
	default:
		return time.Time{}, false
	}
}

func eligibleAgreement(agreed *time.Time, due time.Time) bool {
	if agreed == nil {
		return true
	}
	return !agreed.UTC().After(due.UTC())
}

// Decide reports whether a locked visit gets a reminder, a skip, or nothing.
// It reads the visit, the agreement time, and the client email. It does not
// read notices, time blocks, or location and professional state.
func Decide(rec Record, kind string, now time.Time) Decision {
	due, open := reminderWindow(rec.Appointment.Starts(), kind, now)
	if !open || rec.Appointment.Status() != statusBooked || !eligibleAgreement(rec.Appointment.StartAgreedAt(), due) {
		return Decision{}
	}
	if rec.ClientClosed || strings.TrimSpace(rec.ClientEmail) == "" {
		return Decision{Action: ActionSkip}
	}
	return Decision{Action: ActionSend, Mail: reminderMessage(rec, kind, due, now)}
}

func reminderMessage(rec Record, kind string, due, now time.Time) Mail {
	late := now.After(due.Add(reminderGrace))
	var subject, lead string
	switch kind {
	case KindDayBefore:
		if late {
			subject, lead = "Your visit is coming up", "Your visit is coming up."
		} else {
			subject, lead = "Your visit is one day away", "Your visit is one day away."
		}
	default:
		if late {
			subject, lead = "Your visit is coming up soon", "Your visit is coming up soon."
		} else {
			subject, lead = "Your visit is one hour away", "Your visit is one hour away."
		}
	}
	loc := time.UTC
	if loaded, err := time.LoadLocation(rec.Appointment.TimeZone()); err == nil {
		loc = loaded
	}
	body := lead + "\nLocation: " + rec.LocationName + "\n" + serviceLines(rec.Appointment) + "\nProfessional: " + rec.ProfessionalName +
		"\nStart: " + rec.Appointment.Starts().In(loc).Format(time.RFC3339) + "\nEnd: " + rec.Appointment.Ends().In(loc).Format(time.RFC3339)
	return Mail{To: rec.ClientEmail, Subject: subject, Body: body}
}
