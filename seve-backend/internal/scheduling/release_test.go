package scheduling

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"seve/internal/platform"
)

func TestOpeningMailOnCancel(t *testing.T) {
	ctx := context.Background()
	salon := newSalon(t)
	start := salon.at(9, 0)
	booked, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start)
	if err != nil {
		t.Fatal(err)
	}
	waiter := otherActor(salon.client)
	if _, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start); err != nil {
		t.Fatal(err)
	}
	if _, err := salon.svc.Cancel(ctx, salon.client, booked.Appointment.ID()); err != nil {
		t.Fatal(err)
	}
	opened := openings(salon.repo.Mail)
	if len(opened) != 1 || opened[0].To != waiter.Email || opened[0].Subject != openingSubject {
		t.Fatalf("opening %+v", opened)
	}
	end := start.Add(45 * time.Minute)
	body := opened[0].Body
	for _, line := range []string{
		"A time you asked for is open. It is not reserved. Confirm it to keep it.",
		"Location: Main",
		"Service: Haircut",
		"Duration: 45 minutes",
		"Price: 2500 USD",
		"Professional: Sam",
		"Start: " + start.Format(time.RFC3339),
		"End: " + end.Format(time.RFC3339),
	} {
		if !strings.Contains(body, line) {
			t.Fatalf("missing %q in %s", line, body)
		}
	}
	if strings.Contains(body, "Changed:") {
		t.Fatalf("body %s", body)
	}
	for _, mail := range salon.repo.Mail {
		if mail.Subject == "Visit cancelled" && (mail.To != salon.client.Email || strings.Contains(mail.Subject, openingSubject)) {
			t.Fatalf("cancel mail %+v", mail)
		}
		if mail.Subject == openingSubject && (mail.To == salon.owner.Email || mail.To == salon.sam.Email) {
			t.Fatalf("opening recipient %s", mail.To)
		}
	}
	if _, err := salon.svc.Cancel(ctx, salon.client, booked.Appointment.ID()); err == nil {
		t.Fatal("second cancel succeeded")
	}
}

func TestAnyProfessionalOpeningOmitsTheName(t *testing.T) {
	ctx := context.Background()
	salon := newSalon(t)
	start := salon.at(9, 0)
	samVisit, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start)
	if err != nil {
		t.Fatal(err)
	}
	joVisit, err := salon.svc.Book(ctx, otherActor(salon.client), salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.jo.ID, start)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := salon.svc.JoinWait(ctx, thirdActor(salon.client), salon.location.ID, []platform.ServiceID{salon.service.ID}, nil, start); err != nil {
		t.Fatal(err)
	}
	if _, err := salon.svc.Cancel(ctx, salon.client, samVisit.Appointment.ID()); err != nil {
		t.Fatal(err)
	}
	opened := openings(salon.repo.Mail)
	if len(opened) != 1 {
		t.Fatalf("openings %d", len(opened))
	}
	if !strings.Contains(opened[0].Body, "Professional: A professional who performs every selected service") || strings.Contains(opened[0].Body, "Sam") || strings.Contains(opened[0].Body, "Jo") {
		t.Fatalf("body %s", opened[0].Body)
	}
	if _, err := salon.svc.Cancel(ctx, otherActor(salon.client), joVisit.Appointment.ID()); err != nil {
		t.Fatal(err)
	}
	if len(openings(salon.repo.Mail)) != 1 {
		t.Fatal("a still-open request queued another email")
	}
}

func TestReleaseSkipsUnbookableAndRepeats(t *testing.T) {
	ctx := context.Background()
	salon, colorID := colorSalon(t)
	early, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.jo.ID, salon.at(9, 0))
	if err != nil {
		t.Fatal(err)
	}
	later, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.jo.ID, salon.at(10, 0))
	if err != nil {
		t.Fatal(err)
	}
	waiter := otherActor(salon.client)
	if _, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID, colorID}, &salon.jo.ID, salon.at(9, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := salon.svc.Cancel(ctx, salon.client, early.Appointment.ID()); err != nil {
		t.Fatal(err)
	}
	if len(openings(salon.repo.Mail)) != 0 || later.Appointment.Status() != statusBooked {
		t.Fatal("partial overlap queued mail")
	}
	long, err := salon.svc.Book(ctx, salon.owner, salon.location.ID, []platform.ServiceID{salon.service.ID, colorID}, &salon.sam.ID, salon.at(12, 0))
	if err != nil {
		t.Fatal(err)
	}
	waiting, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(12, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := salon.svc.Cancel(ctx, salon.owner, long.Appointment.ID()); err != nil {
		t.Fatal(err)
	}
	opened := openings(salon.repo.Mail)
	if len(opened) != 1 || !strings.Contains(opened[0].Body, "Duration: 45 minutes") || !strings.Contains(opened[0].Body, "Start: "+salon.at(12, 0).Format(time.RFC3339)) {
		t.Fatalf("long cancel %+v", opened)
	}
	extra, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.jo.ID, salon.at(15, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := salon.svc.Cancel(ctx, salon.client, extra.Appointment.ID()); err != nil {
		t.Fatal(err)
	}
	if len(openings(salon.repo.Mail)) != 1 || salon.repo.waits[waiting.Wait.ID()].Status() != statusActive {
		t.Fatal("second evaluation queued another opening")
	}
	holder := thirdActor(salon.client)
	held, err := salon.svc.Book(ctx, holder, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(12, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := salon.repo.waits[waiting.Wait.ID()].OpeningMailID(); ok || len(openings(salon.repo.Mail)) != 1 {
		t.Fatal("booking the opening queued or kept the mail id")
	}
	if _, err := salon.svc.Cancel(ctx, holder, held.Appointment.ID()); err != nil {
		t.Fatal(err)
	}
	if len(openings(salon.repo.Mail)) != 2 {
		t.Fatalf("later opening count %d", len(openings(salon.repo.Mail)))
	}
}

func TestBookingTheWaitEndsIt(t *testing.T) {
	ctx := context.Background()
	salon := newSalon(t)
	start := salon.at(9, 0)
	booked, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start)
	if err != nil {
		t.Fatal(err)
	}
	waiter := otherActor(salon.client)
	waiting, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := salon.svc.Cancel(ctx, salon.client, booked.Appointment.ID()); err != nil {
		t.Fatal(err)
	}
	before := len(openings(salon.repo.Mail))
	if _, err := salon.svc.Book(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start); err != nil {
		t.Fatal(err)
	}
	if salon.repo.waits[waiting.Wait.ID()].Status() != statusBooked || len(openings(salon.repo.Mail)) != before {
		t.Fatalf("status %s openings %d", salon.repo.waits[waiting.Wait.ID()].Status(), len(openings(salon.repo.Mail)))
	}
	last := salon.repo.Mail[len(salon.repo.Mail)-1]
	if last.Subject != "Visit booked" || last.To != waiter.Email {
		t.Fatalf("book mail %+v", last)
	}
	named, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(14, 0))
	if err == nil {
		t.Fatal("open time was saved")
	}
	if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(14, 0)); err != nil {
		t.Fatal(err)
	}
	named, _, err = salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(14, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := salon.svc.Book(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.jo.ID, salon.at(14, 0)); err != nil {
		t.Fatal(err)
	}
	if salon.repo.waits[named.Wait.ID()].Status() != statusActive {
		t.Fatal("named wait ended for a different professional")
	}
}

func TestOtherOutcomesDoNotOpenAWait(t *testing.T) {
	ctx := context.Background()
	salon := newSalon(t)
	start := salon.at(9, 0)
	booked, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start)
	if err != nil {
		t.Fatal(err)
	}
	waiter := otherActor(salon.client)
	if _, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start); err != nil {
		t.Fatal(err)
	}
	salon.clock.At = start
	if _, err := salon.svc.Cancel(ctx, salon.client, booked.Appointment.ID()); err == nil {
		t.Fatal("cancel after the start succeeded")
	}
	if len(openings(salon.repo.Mail)) != 0 || salon.repo.visits[booked.Appointment.ID()].Appointment.Status() != statusBooked {
		t.Fatal("refused cancel changed the visit or queued mail")
	}
	block, err := salon.svc.CreateBlock(ctx, salon.owner, "professional", &salon.jo.ID, nil, salon.at(15, 0), salon.at(16, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := salon.svc.DeleteBlock(ctx, salon.owner, block.ID()); err != nil {
		t.Fatal(err)
	}
	salon.clock.At = start
	if _, err := salon.svc.Complete(ctx, salon.owner, booked.Appointment.ID()); err != nil {
		t.Fatal(err)
	}
	missed, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.jo.ID, salon.at(11, 0))
	if err != nil {
		t.Fatal(err)
	}
	salon.clock.At = salon.at(11, 0)
	if _, err := salon.svc.NoShow(ctx, salon.owner, missed.Appointment.ID()); err != nil {
		t.Fatal(err)
	}
	if len(openings(salon.repo.Mail)) != 0 {
		t.Fatal("complete, no-show, or block deletion queued opening mail")
	}
}

func TestMoveOpensThePreviousRange(t *testing.T) {
	ctx := context.Background()
	salon := newSalon(t)
	allowClientChanges(salon)
	start := salon.at(9, 0)
	booked, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start)
	if err != nil {
		t.Fatal(err)
	}
	waiter := otherActor(salon.client)
	if _, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start); err != nil {
		t.Fatal(err)
	}
	moved, err := salon.svc.Reschedule(ctx, salon.client, booked.Appointment.ID(), salon.at(11, 0), nil, &salon.sam.ID)
	if err != nil {
		t.Fatal(err)
	}
	opened := openings(salon.repo.Mail)
	if len(opened) != 1 || opened[0].To == salon.client.Email || !strings.Contains(opened[0].Body, "Start: "+start.Format(time.RFC3339)) || strings.Contains(opened[0].Body, salon.at(11, 0).Format(time.RFC3339)) {
		t.Fatalf("move opening %+v", opened)
	}
	if !moved.Appointment.Starts().Equal(salon.at(11, 0)) {
		t.Fatal("visit did not move")
	}
	for _, mail := range salon.repo.Mail {
		if mail.To == salon.client.Email && mail.Subject == openingSubject {
			t.Fatal("mover received the opening")
		}
	}
}

func TestClosedAndExpiredWaitsAreNotMailed(t *testing.T) {
	ctx := context.Background()
	salon := newSalon(t)
	start := salon.at(9, 0)
	booked, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start)
	if err != nil {
		t.Fatal(err)
	}
	waiter := otherActor(salon.client)
	waiting, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start)
	if err != nil {
		t.Fatal(err)
	}
	stored := salon.repo.waits[waiting.Wait.ID()]
	stored.closed = true
	salon.repo.waits[waiting.Wait.ID()] = stored
	if _, err := salon.svc.Cancel(ctx, salon.client, booked.Appointment.ID()); err != nil {
		t.Fatal(err)
	}
	if salon.repo.waits[waiting.Wait.ID()].Status() != statusWaitClosed || len(openings(salon.repo.Mail)) != 0 {
		t.Fatalf("closed %s", salon.repo.waits[waiting.Wait.ID()].Status())
	}
	again, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(12, 0))
	if err != nil {
		t.Fatal(err)
	}
	blank, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(12, 0))
	if err != nil {
		t.Fatal(err)
	}
	row := salon.repo.waits[blank.Wait.ID()]
	row.email = " "
	salon.repo.waits[blank.Wait.ID()] = row
	if _, err := salon.svc.Cancel(ctx, salon.client, again.Appointment.ID()); err != nil {
		t.Fatal(err)
	}
	if salon.repo.waits[blank.Wait.ID()].Status() != statusWaitClosed || len(openings(salon.repo.Mail)) != 0 {
		t.Fatal("blank email queued mail")
	}
	third, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.jo.ID, salon.at(14, 0))
	if err != nil {
		t.Fatal(err)
	}
	expiring, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.jo.ID, salon.at(14, 0))
	if err != nil {
		t.Fatal(err)
	}
	salon.clock.At = salon.at(14, 0).Add(-10 * time.Minute)
	if _, err := salon.svc.Cancel(ctx, salon.client, third.Appointment.ID()); err != nil {
		t.Fatal(err)
	}
	if salon.repo.waits[expiring.Wait.ID()].Status() != statusWaitExpired || len(openings(salon.repo.Mail)) != 0 {
		t.Fatalf("expired %s", salon.repo.waits[expiring.Wait.ID()].Status())
	}
}

func TestInactiveWaitGetsNoOpening(t *testing.T) {
	ctx := context.Background()
	salon := newSalon(t)
	start := salon.at(9, 0)
	booked, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start)
	if err != nil {
		t.Fatal(err)
	}
	waiter := otherActor(salon.client)
	waiting, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start)
	if err != nil {
		t.Fatal(err)
	}
	if err := salon.svc.LeaveWait(ctx, waiter, waiting.Wait.ID()); err != nil {
		t.Fatal(err)
	}
	rec, err := salon.repo.Get(ctx, booked.Appointment.ID())
	if err != nil {
		t.Fatal(err)
	}
	next, err := rec.Appointment.CancelByClient(salon.clock.Now(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	rec.Appointment = next
	mailID, _ := platform.NewMailID(&seqGen{})
	openingID, _ := platform.NewMailID(&seqGen{})
	decide := func(context.Context, Snapshot, Snapshot) (Effect, error) {
		return Effect{Openings: []Opening{{WaitID: waiting.Wait.ID(), Mail: Mail{
			ID: openingID, To: waiter.Email, Subject: openingSubject, Body: "skipped", CreatedAt: salon.clock.Now(),
		}}}}, nil
	}
	if err := salon.repo.SaveStatus(ctx, rec, &Mail{ID: mailID, To: salon.client.Email, Subject: "Visit cancelled", Body: "cancelled", CreatedAt: salon.clock.Now()}, decide); err != nil {
		t.Fatal(err)
	}
	if len(openings(salon.repo.Mail)) != 0 {
		t.Fatal("inactive wait was emailed")
	}
	fresh, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.jo.ID, salon.at(14, 0))
	if err != nil {
		t.Fatal(err)
	}
	fail := func(context.Context, Snapshot, Snapshot) (Effect, error) {
		return Effect{}, errors.New("stop")
	}
	current, _ := salon.repo.Get(ctx, fresh.Appointment.ID())
	cancelled, err := current.Appointment.CancelByClient(salon.clock.Now(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	current.Appointment = cancelled
	mails := len(salon.repo.Mail)
	if err := salon.repo.SaveStatus(ctx, current, &Mail{ID: mailID, To: salon.client.Email, Subject: "Visit cancelled", Body: "cancelled", CreatedAt: salon.clock.Now()}, fail); err == nil {
		t.Fatal("decide error was ignored")
	}
	kept, _ := salon.repo.Get(ctx, fresh.Appointment.ID())
	if kept.Appointment.Status() != statusBooked || len(salon.repo.Mail) != mails {
		t.Fatalf("rollback status %s mails %d", kept.Appointment.Status(), len(salon.repo.Mail))
	}
}

func TestQueuedOpeningSurvivesLeaveAndClose(t *testing.T) {
	ctx := context.Background()
	salon := newSalon(t)
	start := salon.at(9, 0)
	booked, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start)
	if err != nil {
		t.Fatal(err)
	}
	waiter := otherActor(salon.client)
	waiting, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := salon.svc.Cancel(ctx, salon.client, booked.Appointment.ID()); err != nil {
		t.Fatal(err)
	}
	if err := salon.svc.LeaveWait(ctx, waiter, waiting.Wait.ID()); err != nil {
		t.Fatal(err)
	}
	if len(openings(salon.repo.Mail)) != 1 {
		t.Fatal("leave removed the queued opening")
	}
	if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(12, 0)); err != nil {
		t.Fatal(err)
	}
	second, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(12, 0))
	if err != nil {
		t.Fatal(err)
	}
	held, err := salon.svc.Book(ctx, thirdActor(salon.client), salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.jo.ID, salon.at(15, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := salon.svc.Cancel(ctx, thirdActor(salon.client), held.Appointment.ID()); err != nil {
		t.Fatal(err)
	}
	if len(openings(salon.repo.Mail)) != 1 {
		t.Fatal("a left wait was mailed again")
	}
	_ = second
}

func openings(mails []Mail) []Mail {
	var out []Mail
	for _, mail := range mails {
		if mail.Subject == openingSubject {
			out = append(out, mail)
		}
	}
	return out
}

func allowClientChanges(s salon) {
	cat := s.svc.reader.(fakeCatalog)
	cat.business.Cancellation = 0
	s.svc.reader = cat
}
