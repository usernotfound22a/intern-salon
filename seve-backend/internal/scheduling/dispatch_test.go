package scheduling

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"seve/internal/platform"
)

type fakeSender struct {
	fail int
	sent []Mail
}

func (f *fakeSender) Send(_ context.Context, mail Mail) error {
	if f.fail > 0 {
		f.fail--
		return errors.New("smtp refused")
	}
	f.sent = append(f.sent, mail)
	return nil
}

func reminderService(at time.Time) (*Service, *MemRepository, *fakeSender, *platform.FixedClock) {
	repo := NewMemRepository()
	clock := &platform.FixedClock{At: at}
	sender := &fakeSender{}
	return NewService(repo, fakeCatalog{}, clock, &seqGen{}, sender), repo, sender, clock
}

func TestDispatchOnTime(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	svc, repo, sender, clock := reminderService(now)
	dayStart := now.Add(24 * time.Hour)
	dayAgreed := dayStart.Add(-48 * time.Hour)
	dayVisit := putVisit(repo, 1, dayStart, &dayAgreed, statusBooked, "blair@example.com", "Jo", "Main", "UTC")
	hourStart := now.Add(time.Hour)
	hourAgreed := hourStart.Add(-48 * time.Hour)
	hourVisit := putVisit(repo, 2, hourStart, &hourAgreed, statusBooked, "cam@example.com", "Sam", "East", "UTC")
	block, err := NewTimeBlock(platform.TimeBlockID{15: 1}, dayVisit.Appointment.BusinessID(), "professional", dayVisit.Appointment.ProfessionalID(), platform.LocationID{}, dayStart, dayStart.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateBlock(ctx, block); err != nil {
		t.Fatal(err)
	}
	repo.Mail = append(repo.Mail, Mail{Subject: "Visit cancelled", To: "blair@example.com", Body: "notice"})

	if err := svc.DispatchReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 2 {
		t.Fatalf("sent %v", mailSubjects(sender))
	}
	if sender.sent[0].To != "cam@example.com" || sender.sent[0].Subject != "Your visit is one hour away" {
		t.Fatalf("first %s %s", sender.sent[0].To, sender.sent[0].Subject)
	}
	if sender.sent[1].To != "blair@example.com" || sender.sent[1].Subject != "Your visit is one day away" {
		t.Fatalf("second %s %s", sender.sent[1].To, sender.sent[1].Subject)
	}
	for _, mail := range sender.sent {
		for _, label := range []string{"Location: ", "Service: ", "Professional: ", "Start: ", "End: "} {
			if !strings.Contains(mail.Body, label) {
				t.Fatalf("body %s", mail.Body)
			}
		}
	}

	clock.At = dayStart.Add(-time.Hour)
	if err := svc.DispatchReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 3 || sender.sent[2].To != "blair@example.com" || sender.sent[2].Subject != "Your visit is one hour away" {
		t.Fatalf("hour %v", mailSubjects(sender))
	}
	if err := svc.DispatchReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 3 {
		t.Fatalf("second dispatch sent %v", mailSubjects(sender))
	}
	for _, before := range []Record{dayVisit, hourVisit} {
		after, err := repo.Get(ctx, before.Appointment.ID())
		if err != nil {
			t.Fatal(err)
		}
		assertVisitUnchanged(t, before, after)
	}
}

func TestDispatchSkipsClosedAndEmpty(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	svc, repo, sender, _ := reminderService(now)
	start := now.Add(24 * time.Hour)
	agreed := start.Add(-48 * time.Hour)
	closed := putVisit(repo, 1, start, &agreed, statusBooked, "blair@example.com", "Jo", "Main", "UTC")
	closed.ClientClosed = true
	repo.visits[closed.Appointment.ID()] = closed
	empty := putVisit(repo, 2, start, &agreed, statusBooked, "", "Jo", "Main", "UTC")
	if err := svc.DispatchReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 0 {
		t.Fatalf("sender called: %v", mailSubjects(sender))
	}
	if len(repo.reminders) != 2 {
		t.Fatalf("decisions %d", len(repo.reminders))
	}
	for _, row := range repo.reminders {
		if row.outcome != "skipped" || row.mailID != (platform.MailID{}) {
			t.Fatalf("row %+v", row)
		}
	}
	for _, before := range []Record{closed, empty} {
		after, err := repo.Get(ctx, before.Appointment.ID())
		if err != nil {
			t.Fatal(err)
		}
		assertVisitUnchanged(t, before, after)
	}
}

func TestDispatchStopsForOldStart(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	svc, repo, sender, _ := reminderService(now)
	start := now.Add(24 * time.Hour)
	agreed := start.Add(-48 * time.Hour)
	for i, status := range []string{statusOnTime, statusByBusiness, statusCompleted, statusNoShow} {
		putVisit(repo, byte(i+1), start, &agreed, status, "blair@example.com", "Jo", "Main", "UTC")
	}
	moved := putVisit(repo, 5, start.Add(10*24*time.Hour), &now, statusBooked, "blair@example.com", "Jo", "Main", "UTC")
	if err := svc.DispatchReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 0 || len(repo.reminders) != 0 {
		t.Fatalf("sent %d decisions %d", len(sender.sent), len(repo.reminders))
	}
	for _, id := range []platform.AppointmentID{moved.Appointment.ID(), {15: 1}} {
		if err := repo.DeliverReminder(ctx, id, KindDayBefore, now, func(rec Record) (Decision, error) {
			return Decide(rec, KindDayBefore, now), nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if len(repo.reminders) != 0 {
		t.Fatal("old start wrote a decision")
	}
}

func TestDispatchFollowsTheCurrentStart(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	svc, repo, sender, clock := reminderService(now)
	start := now.Add(24 * time.Hour)
	agreed := start.Add(-48 * time.Hour)
	rec := putVisit(repo, 1, start, &agreed, statusBooked, "blair@example.com", "Jo", "Main", "UTC")
	if err := svc.DispatchReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 1 || sender.sent[0].Subject != "Your visit is one day away" {
		t.Fatalf("day %v", mailSubjects(sender))
	}
	newStart := now.Add(3 * time.Hour)
	repo.visits[rec.Appointment.ID()] = retimed(rec, newStart, &now, statusBooked)
	clock.At = newStart.Add(-time.Hour)
	if err := svc.DispatchReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 2 || sender.sent[1].Subject != "Your visit is one hour away" {
		t.Fatalf("hour %v", mailSubjects(sender))
	}
	clock.At = now
	repo.visits[rec.Appointment.ID()] = retimed(rec, start, &now, statusBooked)
	if err := svc.DispatchReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 2 {
		t.Fatalf("returned start resent %v", mailSubjects(sender))
	}
}

func TestDispatchMoveOntoTheDayWindow(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	svc, repo, sender, _ := reminderService(now)
	far := now.Add(10 * 24 * time.Hour)
	agreed := far.Add(-48 * time.Hour)
	rec := putVisit(repo, 1, far, &agreed, statusBooked, "blair@example.com", "Jo", "Main", "UTC")
	if err := svc.DispatchReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 0 {
		t.Fatal("a far visit was reminded")
	}
	start := now.Add(24 * time.Hour)
	repo.visits[rec.Appointment.ID()] = retimed(rec, start, &now, statusBooked)
	if err := svc.DispatchReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 1 || sender.sent[0].Subject != "Your visit is one day away" || sender.sent[0].To != "blair@example.com" {
		t.Fatalf("moved day %v", mailSubjects(sender))
	}
}

func TestDispatchUsesLockedNamesOnce(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	svc, repo, sender, _ := reminderService(now)
	start := now.Add(24 * time.Hour)
	agreed := start.Add(-48 * time.Hour)
	rec := putVisit(repo, 1, start, &agreed, statusBooked, "blair@example.com", "Jo", "Main", "UTC")
	renamed := rec
	a := renamed.Appointment
	renamed.Appointment = LoadAppointment(
		a.ID(), a.BusinessID(), platform.LocationID{13: 9}, platform.ProfessionalID{12: 9}, a.ClientID(), a.Lines(),
		a.Currency(), a.Starts(), a.Ends(), a.TimeZone(), a.Status(), a.StartAgreedAt(),
	)
	renamed.ProfessionalName = "Renamed"
	renamed.LocationName = "Annex"
	repo.visits[a.ID()] = renamed
	if err := svc.DispatchReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 1 || !strings.Contains(sender.sent[0].Body, "Professional: Renamed") || !strings.Contains(sender.sent[0].Body, "Location: Annex") {
		t.Fatalf("mail %v", sender.sent)
	}
	renamed.ProfessionalName = "Other"
	renamed.LocationName = "Elsewhere"
	repo.visits[a.ID()] = renamed
	if err := svc.DispatchReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 1 || len(repo.reminders) != 1 {
		t.Fatalf("sent %d decisions %d", len(sender.sent), len(repo.reminders))
	}
}

func TestDispatchRetriesAFailedSend(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	svc, repo, sender, _ := reminderService(now)
	start := now.Add(45 * time.Minute)
	agreed := start.Add(-48 * time.Hour)
	putVisit(repo, 1, start, &agreed, statusBooked, "blair@example.com", "Jo", "Main", "UTC")
	sender.fail = 1
	if err := svc.DispatchReminders(ctx); err == nil {
		t.Fatal("expected smtp error")
	}
	if len(sender.sent) != 0 || len(repo.reminders) != 0 {
		t.Fatalf("failure stored sent %d decisions %d", len(sender.sent), len(repo.reminders))
	}
	if err := svc.DispatchReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 1 {
		t.Fatalf("retry %v", mailSubjects(sender))
	}
	if err := svc.DispatchReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 1 {
		t.Fatal("retry sent twice")
	}
}

func TestDispatchLateAndExpiry(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	svc, repo, sender, _ := reminderService(now)
	start := now.Add(2 * time.Hour)
	agreed := start.Add(-72 * time.Hour)
	putVisit(repo, 1, start, &agreed, statusBooked, "blair@example.com", "Jo", "Main", "UTC")
	if err := svc.DispatchReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 1 || sender.sent[0].Subject != "Your visit is coming up" {
		t.Fatalf("late day %v", mailSubjects(sender))
	}
	if strings.Contains(sender.sent[0].Subject, "one day away") || strings.Contains(sender.sent[0].Body, "one day away") || strings.Contains(sender.sent[0].Body, "one hour away") {
		t.Fatal(sender.sent[0].Body)
	}

	lateSvc, lateRepo, lateSender, _ := reminderService(now)
	hourStart := now.Add(30 * time.Minute)
	hourAgreed := hourStart.Add(-72 * time.Hour)
	putVisit(lateRepo, 1, hourStart, &hourAgreed, statusBooked, "blair@example.com", "Jo", "Main", "UTC")
	if err := lateSvc.DispatchReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if len(lateSender.sent) != 1 || lateSender.sent[0].Subject != "Your visit is coming up soon" {
		t.Fatalf("late hour %v", mailSubjects(lateSender))
	}

	expiredSvc, expiredRepo, expiredSender, _ := reminderService(now)
	putVisit(expiredRepo, 1, now, &agreed, statusBooked, "blair@example.com", "Jo", "Main", "UTC")
	if err := expiredSvc.DispatchReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if len(expiredSender.sent) != 0 {
		t.Fatalf("start instant sent %v", mailSubjects(expiredSender))
	}
}

func TestRunRemindersStopsWhenCancelled(t *testing.T) {
	svc, _, _, _ := reminderService(time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan struct{})
	go func() {
		svc.RunReminders(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("RunReminders did not return")
	}
}

func putVisit(repo *MemRepository, n byte, start time.Time, agreed *time.Time, status, email, professional, location, zone string) Record {
	end := start.Add(45 * time.Minute)
	appt := LoadAppointment(
		platform.AppointmentID{15: n}, platform.BusinessID{14: 1}, platform.LocationID{13: 1}, platform.ProfessionalID{12: n},
		platform.AccountID{11: n}, []Line{LoadLine(platform.ServiceID{10: 1}, "Haircut", 45, 2500)}, "USD",
		start, end, zone, status, agreed,
	)
	rec := Record{
		Appointment: appt, LocationName: location, ProfessionalName: professional,
		ClientName: "Cam", ClientEmail: email, ClientPhone: "555-0100",
	}
	repo.visits[appt.ID()] = rec
	return rec
}

func retimed(rec Record, start time.Time, agreed *time.Time, status string) Record {
	a := rec.Appointment
	rec.Appointment = LoadAppointment(
		a.ID(), a.BusinessID(), a.LocationID(), a.ProfessionalID(), a.ClientID(), a.Lines(),
		a.Currency(), start, start.Add(time.Duration(a.Duration())*time.Minute),
		a.TimeZone(), status, agreed,
	)
	return rec
}

func assertVisitUnchanged(t *testing.T, before, after Record) {
	t.Helper()
	if after.Appointment.Status() != before.Appointment.Status() ||
		!after.Appointment.Starts().Equal(before.Appointment.Starts()) ||
		after.Appointment.ProfessionalID() != before.Appointment.ProfessionalID() ||
		after.Appointment.LocationID() != before.Appointment.LocationID() ||
		!sameAgreed(before.Appointment.StartAgreedAt(), after.Appointment.StartAgreedAt()) {
		t.Fatalf("visit changed")
	}
}

func sameAgreed(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

func mailSubjects(sender *fakeSender) []string {
	out := make([]string, len(sender.sent))
	for i, mail := range sender.sent {
		out[i] = mail.To + " " + mail.Subject
	}
	return out
}
