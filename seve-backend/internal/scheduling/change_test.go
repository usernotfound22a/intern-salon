package scheduling

import (
	"context"
	"errors"
	"testing"
	"time"

	"seve/internal/platform"
)

func TestChangeAndCancel(t *testing.T) {
	ctx := context.Background()
	salon := newSalon(t)
	cat := salon.svc.reader.(fakeCatalog)
	cat.business.Cancellation = 0
	salon.svc.reader = cat
	booked, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(11, 0))
	if err != nil {
		t.Fatal(err)
	}
	moved, err := salon.svc.Reschedule(ctx, salon.client, booked.Appointment.ID(), salon.at(12, 0), nil, nil)
	if err != nil || !moved.Appointment.Starts().Equal(salon.at(12, 0)) || moved.Appointment.LocationID() != salon.location.ID {
		t.Fatalf("move %v", err)
	}
	if _, err := salon.svc.Reschedule(ctx, salon.client, booked.Appointment.ID(), salon.at(13, 0), &salon.other.ID, nil); err != ErrLocationMismatch {
		t.Fatalf("client location %v", err)
	}
	same, err := salon.svc.Get(ctx, salon.owner, booked.Appointment.ID())
	if err != nil || same.Appointment.LocationID() != salon.location.ID {
		t.Fatal("location changed")
	}
	ownerMoved, err := salon.svc.Reschedule(ctx, salon.owner, booked.Appointment.ID(), salon.at(13, 0), &salon.other.ID, &salon.sam.ID)
	if err != nil || ownerMoved.Appointment.LocationID() != salon.other.ID {
		t.Fatalf("owner move %v", err)
	}
	cat.business.Cancellation = 60
	salon.svc.reader = cat
	salon.clock.At = salon.at(13, 0).Add(-time.Minute)
	if _, err := salon.svc.Reschedule(ctx, salon.client, booked.Appointment.ID(), salon.at(15, 0), nil, nil); !errors.Is(err, ErrNoticePassed) {
		t.Fatalf("notice %v", err)
	}
	late, err := salon.svc.Cancel(ctx, salon.client, booked.Appointment.ID())
	if err != nil || late.Appointment.Status() != statusLate {
		t.Fatalf("late %v %s", err, late.Appointment.Status())
	}
	if _, err := salon.svc.Cancel(ctx, salon.client, booked.Appointment.ID()); !errors.Is(err, ErrStatusFinal) {
		t.Fatalf("second cancel %v", err)
	}

	early, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.jo.ID, salon.at(15, 0))
	if err != nil {
		t.Fatal(err)
	}
	salon.clock.At = early.Appointment.Starts().Add(-48 * time.Hour)
	onTime, err := salon.svc.Cancel(ctx, salon.client, early.Appointment.ID())
	if err != nil || onTime.Appointment.Status() != statusOnTime {
		t.Fatalf("on time %v %s", err, onTime.Appointment.Status())
	}

	third, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(9, 0))
	if err != nil {
		t.Fatal(err)
	}
	salon.clock.At = time.Date(2026, 11, 15, 1, 0, 0, 0, time.UTC)
	byBusiness, err := salon.svc.Cancel(ctx, salon.owner, third.Appointment.ID())
	if err != nil || byBusiness.Appointment.Status() != statusByBusiness {
		t.Fatalf("business cancel %v %s", err, byBusiness.Appointment.Status())
	}
}

func TestRescheduleKeepsTheSequence(t *testing.T) {
	ctx := context.Background()
	salon, colorID := colorSalon(t)
	cat := salon.svc.reader.(fakeCatalog)
	cat.business.Cancellation = 60
	for i := range cat.professionals {
		if cat.professionals[i].ID == salon.sam.ID {
			cat.professionals[i].ServiceIDs = []platform.ServiceID{salon.service.ID}
		}
	}
	salon.svc.reader = cat
	ids := []platform.ServiceID{salon.service.ID, colorID}
	booked, err := salon.svc.Book(ctx, salon.client, salon.location.ID, ids, &salon.jo.ID, salon.at(10, 0))
	if err != nil {
		t.Fatal(err)
	}
	doneVisit, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(9, 0))
	if err != nil {
		t.Fatal(err)
	}
	missedVisit, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(11, 0))
	if err != nil {
		t.Fatal(err)
	}
	changed := cat.services[salon.service.ID]
	changed.Duration = 15
	cat.services[salon.service.ID] = changed
	salon.svc.reader = cat
	if _, err := salon.svc.Reschedule(ctx, salon.client, booked.Appointment.ID(), salon.at(12, 0), &salon.other.ID, nil); err != ErrLocationMismatch {
		t.Fatalf("client location %v", err)
	}
	moved, err := salon.svc.Reschedule(ctx, salon.client, booked.Appointment.ID(), salon.at(12, 0), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	lines := moved.Appointment.Lines()
	if len(lines) != 2 || lines[0].Name() != "Haircut" || lines[0].Duration() != 45 || lines[1].Name() != "Color" || lines[1].PriceMinor() != 8000 {
		t.Fatalf("lines %+v", lines)
	}
	if !moved.Appointment.Ends().Equal(salon.at(12, 0).Add(135 * time.Minute)) {
		t.Fatalf("end %s", moved.Appointment.Ends())
	}
	if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, ids, &salon.jo.ID, salon.at(10, 0)); err != nil {
		t.Fatalf("previous range %v", err)
	}
	salon.clock.At = salon.at(11, 30)
	if _, err := salon.svc.Reschedule(ctx, salon.client, booked.Appointment.ID(), salon.at(15, 0), nil, nil); err != ErrNoticePassed {
		t.Fatalf("notice %v", err)
	}
	kept, err := salon.svc.Get(ctx, salon.owner, booked.Appointment.ID())
	if err != nil || !kept.Appointment.Starts().Equal(salon.at(12, 0)) {
		t.Fatal("notice changed the visit")
	}
	for _, id := range ids {
		view := cat.services[id]
		view.State = "withdrawn"
		view.Name = "Renamed"
		cat.services[id] = view
	}
	salon.svc.reader = cat
	ownerMoved, err := salon.svc.Reschedule(ctx, salon.owner, booked.Appointment.ID(), salon.at(14, 45), &salon.other.ID, &salon.jo.ID)
	if err != nil || ownerMoved.Appointment.LocationID() != salon.other.ID || len(ownerMoved.Appointment.Lines()) != 2 || ownerMoved.Appointment.Lines()[0].Name() != "Haircut" {
		t.Fatalf("owner move %v", err)
	}
	if _, err := salon.svc.Reschedule(ctx, salon.owner, booked.Appointment.ID(), salon.at(9, 0), nil, &salon.sam.ID); err != ErrProfessionalUnavailable {
		t.Fatalf("partial professional %v", err)
	}
	stayed, err := salon.svc.Get(ctx, salon.owner, booked.Appointment.ID())
	if err != nil || !stayed.Appointment.Starts().Equal(salon.at(14, 45)) || stayed.Appointment.ProfessionalID() != salon.jo.ID {
		t.Fatal("refused move changed the visit")
	}
	cancelled, err := salon.svc.Cancel(ctx, salon.owner, booked.Appointment.ID())
	if err != nil || len(cancelled.Appointment.Lines()) != 2 || cancelled.Appointment.Status() == statusBooked {
		t.Fatalf("cancel %v", err)
	}
	if _, err := salon.svc.Reschedule(ctx, salon.owner, booked.Appointment.ID(), salon.at(16, 0), nil, nil); err != ErrStatusFinal {
		t.Fatalf("finished %v", err)
	}
	salon.clock.At = doneVisit.Appointment.Starts()
	completed, err := salon.svc.Complete(ctx, salon.owner, doneVisit.Appointment.ID())
	if err != nil || len(completed.Appointment.Lines()) != 1 || completed.Appointment.Lines()[0].Name() != "Haircut" {
		t.Fatalf("complete %v", err)
	}
	salon.clock.At = missedVisit.Appointment.Starts()
	missed, err := salon.svc.NoShow(ctx, salon.owner, missedVisit.Appointment.ID())
	if err != nil || len(missed.Appointment.Lines()) != 1 {
		t.Fatalf("no show %v", err)
	}
}

func TestLostMoveKeepsTheOriginalVisit(t *testing.T) {
	ctx := context.Background()
	salon := newSalon(t)
	allowClientChanges(salon)
	original, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(11, 0))
	if err != nil {
		t.Fatal(err)
	}
	held, err := salon.svc.Book(ctx, otherActor(salon.client), salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(9, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := salon.svc.Reschedule(ctx, salon.client, original.Appointment.ID(), salon.at(9, 0), nil, &salon.sam.ID); !errors.Is(err, ErrTimeTaken) {
		t.Fatalf("move %v", err)
	}
	kept, err := salon.svc.Get(ctx, salon.client, original.Appointment.ID())
	if err != nil || !kept.Appointment.Starts().Equal(salon.at(11, 0)) || kept.Appointment.Status() != statusBooked {
		t.Fatalf("original changed %v", err)
	}
	waiting, created, err := salon.svc.JoinWait(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(9, 0))
	if err != nil || !created {
		t.Fatalf("wait %v", err)
	}
	if rows := mustList(t, salon); len(rows) != 2 {
		t.Fatalf("visits %d", len(rows))
	}
	if _, err := salon.svc.Cancel(ctx, otherActor(salon.client), held.Appointment.ID()); err != nil {
		t.Fatal(err)
	}
	if len(openings(salon.repo.Mail)) != 1 || !keptStarts(salon, original.Appointment.ID(), salon.at(11, 0)) {
		t.Fatal("destination opening moved the original visit")
	}
	if salon.repo.waits[waiting.Wait.ID()].Status() != statusActive {
		t.Fatal("wait ended before the client moved")
	}
	if _, err := salon.svc.Reschedule(ctx, salon.client, original.Appointment.ID(), salon.at(16, 30), nil, nil); !errors.Is(err, ErrProfessionalUnavailable) {
		t.Fatalf("hours %v", err)
	}
	cat := salon.svc.reader.(fakeCatalog)
	cat.business.Cancellation = 1440
	salon.svc.reader = cat
	if _, err := salon.svc.Reschedule(ctx, salon.client, original.Appointment.ID(), salon.at(14, 0), nil, nil); !errors.Is(err, ErrNoticePassed) {
		t.Fatalf("notice %v", err)
	}
	jo := salon.jo
	jo.ServiceIDs = nil
	cat.professionals = []ProfessionalView{jo, salon.sam}
	salon.svc.reader = cat
	if _, err := salon.svc.Reschedule(ctx, salon.owner, original.Appointment.ID(), salon.at(14, 0), nil, &jo.ID); !errors.Is(err, ErrProfessionalUnavailable) {
		t.Fatalf("professional %v", err)
	}
	if !keptStarts(salon, original.Appointment.ID(), salon.at(11, 0)) {
		t.Fatal("refused move changed the visit")
	}
}

func TestMoveOutsideHoursOverlapsAVisit(t *testing.T) {
	ctx := context.Background()
	salon := newSalon(t)
	allowClientChanges(salon)
	original, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(11, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := salon.svc.Book(ctx, otherActor(salon.client), salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(16, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := salon.svc.Reschedule(ctx, salon.client, original.Appointment.ID(), salon.at(16, 30), nil, nil); !errors.Is(err, ErrProfessionalUnavailable) {
		t.Fatalf("hours %v", err)
	}
	if !keptStarts(salon, original.Appointment.ID(), salon.at(11, 0)) {
		t.Fatal("refused move changed the visit")
	}
	if _, created, err := salon.svc.JoinWait(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(16, 30)); err == nil || created || len(salon.repo.waits) != 0 {
		t.Fatalf("wait %v created %v", err, created)
	}
}

func keptStarts(s salon, id platform.AppointmentID, start time.Time) bool {
	rec, err := s.repo.Get(context.Background(), id)
	return err == nil && rec.Appointment.Starts().Equal(start) && rec.Appointment.Status() == statusBooked
}
