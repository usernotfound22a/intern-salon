package scheduling

import (
	"context"
	"strings"
	"testing"
	"time"

	"seve/internal/platform"
)

func TestReminderWindowsAndCopy(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Kathmandu")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 11, 18, 15, 0, 0, 0, loc)
	agreed := start.Add(-48 * time.Hour)
	rec := reminderFixture(start, &agreed, "Asia/Kathmandu", statusBooked, "blair@example.com", false)
	dayDue := start.Add(-24 * time.Hour)
	hourDue := start.Add(-time.Hour)
	cases := []struct {
		name    string
		kind    string
		now     time.Time
		action  string
		subject string
		lead    string
		late    bool
	}{
		{name: "before day due", kind: KindDayBefore, now: dayDue.Add(-time.Nanosecond), action: ActionNone},
		{name: "day due", kind: KindDayBefore, now: dayDue, action: ActionSend, subject: "Your visit is one day away", lead: "Your visit is one day away."},
		{name: "day grace", kind: KindDayBefore, now: dayDue.Add(15 * time.Minute), action: ActionSend, subject: "Your visit is one day away", lead: "Your visit is one day away."},
		{name: "day late", kind: KindDayBefore, now: dayDue.Add(15*time.Minute + time.Nanosecond), action: ActionSend, subject: "Your visit is coming up", lead: "Your visit is coming up.", late: true},
		{name: "day still open before the hour", kind: KindDayBefore, now: hourDue.Add(-time.Nanosecond), action: ActionSend, subject: "Your visit is coming up", lead: "Your visit is coming up.", late: true},
		{name: "day expires at one hour", kind: KindDayBefore, now: hourDue, action: ActionNone},
		{name: "before hour due", kind: KindHourBefore, now: hourDue.Add(-time.Nanosecond), action: ActionNone},
		{name: "hour due", kind: KindHourBefore, now: hourDue, action: ActionSend, subject: "Your visit is one hour away", lead: "Your visit is one hour away."},
		{name: "hour grace", kind: KindHourBefore, now: hourDue.Add(15 * time.Minute), action: ActionSend, subject: "Your visit is one hour away", lead: "Your visit is one hour away."},
		{name: "hour late", kind: KindHourBefore, now: hourDue.Add(15*time.Minute + time.Nanosecond), action: ActionSend, subject: "Your visit is coming up soon", lead: "Your visit is coming up soon.", late: true},
		{name: "hour expires at the start", kind: KindHourBefore, now: start, action: ActionNone},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Decide(rec, tc.kind, tc.now)
			if got.Action != tc.action {
				t.Fatalf("action %q, want %q", got.Action, tc.action)
			}
			if tc.action != ActionSend {
				return
			}
			first, rest, _ := strings.Cut(got.Mail.Body, "\n")
			if got.Mail.Subject != tc.subject || first != tc.lead {
				t.Fatalf("subject %q first %q", got.Mail.Subject, first)
			}
			wantRest := "Location: Main\nService: Haircut\nProfessional: Jo\nStart: " + start.In(loc).Format(time.RFC3339) + "\nEnd: " + start.Add(45*time.Minute).In(loc).Format(time.RFC3339)
			if rest != wantRest {
				t.Fatalf("body\n%s\nwant\n%s", rest, wantRest)
			}
			if strings.Contains(got.Mail.Body, "2500") || strings.Contains(got.Mail.Body, "USD") || strings.Contains(got.Mail.Body, "555-0100") || strings.Contains(got.Mail.Body, "Cam") {
				t.Fatalf("body includes a private field: %s", got.Mail.Body)
			}
			if tc.late && (strings.Contains(got.Mail.Subject, "one day away") || strings.Contains(got.Mail.Subject, "one hour away") || strings.Contains(got.Mail.Body, "one day away") || strings.Contains(got.Mail.Body, "one hour away")) {
				t.Fatalf("late copy names a lead time: %s %s", got.Mail.Subject, got.Mail.Body)
			}
		})
	}
}

func TestReminderUsesUTCWhenZoneIsUnknown(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Kathmandu")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 11, 18, 15, 0, 0, 0, loc)
	agreed := start.Add(-48 * time.Hour)
	rec := reminderFixture(start, &agreed, "Not/AZone", statusBooked, "blair@example.com", false)
	got := Decide(rec, KindDayBefore, start.Add(-24*time.Hour))
	if !strings.Contains(got.Mail.Body, "Start: "+start.UTC().Format(time.RFC3339)) || strings.Contains(got.Mail.Body, "+05:45") {
		t.Fatalf("body %s", got.Mail.Body)
	}
}

func TestReminderEligibility(t *testing.T) {
	start := time.Date(2026, 11, 18, 15, 0, 0, 0, time.UTC)
	dayDue := start.Add(-24 * time.Hour)
	hourDue := start.Add(-time.Hour)
	if Decide(reminderFixture(start, nil, "UTC", statusBooked, "blair@example.com", false), KindDayBefore, dayDue).Action != ActionSend {
		t.Fatal("nil agreement was not eligible for the day")
	}
	if Decide(reminderFixture(start, nil, "UTC", statusBooked, "blair@example.com", false), KindHourBefore, hourDue).Action != ActionSend {
		t.Fatal("nil agreement was not eligible for the hour")
	}
	exact := dayDue
	if Decide(reminderFixture(start, &exact, "UTC", statusBooked, "blair@example.com", false), KindDayBefore, dayDue).Action != ActionSend {
		t.Fatal("agreement equal to the due time was not eligible")
	}
	after := dayDue.Add(time.Nanosecond)
	if Decide(reminderFixture(start, &after, "UTC", statusBooked, "blair@example.com", false), KindDayBefore, dayDue).Action != ActionNone {
		t.Fatal("agreement after the due time was eligible")
	}
	short := start.Add(-30 * time.Minute)
	shortVisit := reminderFixture(start, &short, "UTC", statusBooked, "blair@example.com", false)
	if Decide(shortVisit, KindDayBefore, dayDue).Action != ActionNone || Decide(shortVisit, KindHourBefore, hourDue).Action != ActionNone {
		t.Fatal("a start agreed with less than 60 minutes remaining produced a reminder")
	}
	if Decide(reminderFixture(start, nil, "UTC", statusBooked, "blair@example.com", false), KindDayBefore, hourDue).Action != ActionNone {
		t.Fatal("day reminder was still due at 60 minutes")
	}
	if Decide(reminderFixture(start, nil, "UTC", statusBooked, "blair@example.com", false), KindHourBefore, hourDue).Action != ActionSend {
		t.Fatal("hour reminder was not due at 60 minutes")
	}
}

func reminderFixture(start time.Time, agreed *time.Time, zone, status, email string, closed bool) Record {
	end := start.Add(45 * time.Minute)
	appt := LoadAppointment(
		platform.AppointmentID{15: 1}, platform.BusinessID{14: 1}, platform.LocationID{13: 1}, platform.ProfessionalID{12: 1},
		platform.AccountID{11: 1}, []Line{LoadLine(platform.ServiceID{10: 1}, "Haircut", 45, 2500)}, "USD",
		start, end, zone, status, agreed,
	)
	return Record{
		Appointment: appt, LocationName: "Main", ProfessionalName: "Jo",
		ClientName: "Cam", ClientEmail: email, ClientPhone: "555-0100", ClientClosed: closed,
	}
}

func TestReminderNamesEveryLine(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Kathmandu")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 11, 18, 15, 0, 0, 0, loc)
	end := start.Add(135 * time.Minute)
	agreed := start.Add(-48 * time.Hour)
	lines := []Line{
		LoadLine(platform.ServiceID{10: 1}, "Haircut", 45, 2500),
		LoadLine(platform.ServiceID{10: 2}, "Color", 90, 8000),
	}
	appt := LoadAppointment(
		platform.AppointmentID{15: 1}, platform.BusinessID{14: 1}, platform.LocationID{13: 1}, platform.ProfessionalID{12: 1},
		platform.AccountID{11: 1}, lines, "USD", start, end, "Asia/Kathmandu", statusBooked, &agreed,
	)
	rec := Record{Appointment: appt, LocationName: "Main", ProfessionalName: "Jo", ClientEmail: "blair@example.com"}
	got := Decide(rec, KindDayBefore, start.Add(-24*time.Hour))
	if got.Mail.Subject != "Your visit is one day away" || !serviceOrder(got.Mail.Body, "Haircut", "Color") {
		t.Fatalf("mail %s %s", got.Mail.Subject, got.Mail.Body)
	}
	if strings.Count(got.Mail.Body, "\nStart: ") != 1 || !strings.Contains(got.Mail.Body, "Start: "+start.Format(time.RFC3339)) || !strings.Contains(got.Mail.Body, "End: "+end.Format(time.RFC3339)) {
		t.Fatalf("visit times %s", got.Mail.Body)
	}

	ctx := context.Background()
	salon, colorID := colorSalon(t)
	booked, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID, colorID}, &salon.jo.ID, salon.at(11, 0))
	if err != nil {
		t.Fatal(err)
	}
	before := booked.Appointment
	salon.clock.At = before.Starts().Add(-time.Hour)
	if err := salon.svc.DispatchReminders(ctx); err != nil {
		t.Fatal(err)
	}
	again, err := salon.svc.Get(ctx, salon.client, before.ID())
	if err != nil || again.Appointment.Status() != before.Status() || !again.Appointment.Starts().Equal(before.Starts()) || again.Appointment.ProfessionalID() != before.ProfessionalID() || again.Appointment.LocationID() != before.LocationID() || len(again.Appointment.Lines()) != 2 {
		t.Fatalf("reminder changed the visit %v", err)
	}
	var reminder Mail
	for _, mail := range salon.repo.Mail {
		if mail.Subject == "Your visit is one hour away" {
			reminder = mail
		}
	}
	if reminder.Subject == "" || !serviceOrder(reminder.Body, "Haircut", "Color") {
		t.Fatalf("reminder %+v", reminder)
	}
}
