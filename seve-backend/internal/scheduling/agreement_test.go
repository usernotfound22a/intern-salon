package scheduling

import (
	"context"
	"testing"
	"time"

	"seve/internal/platform"
)

func TestBookSetsAgreementTime(t *testing.T) {
	salon := newSalon(t)
	booked, err := salon.svc.Book(context.Background(), salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.jo.ID, salon.at(9, 0))
	if err != nil {
		t.Fatal(err)
	}
	got := booked.Appointment.StartAgreedAt()
	if got == nil || !got.Equal(salon.clock.At) {
		t.Fatalf("agreement = %v, want %v", got, salon.clock.At)
	}
}

func TestMoveWritesAgreementOnlyWhenTheInstantChanges(t *testing.T) {
	start := time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)
	agreed := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	location := platform.LocationID{15: 1}
	otherLocation := platform.LocationID{15: 2}
	professional := platform.ProfessionalID{14: 1}
	otherProfessional := platform.ProfessionalID{14: 2}
	appt := LoadAppointment(
		platform.AppointmentID{13: 1}, platform.BusinessID{12: 1}, location, professional,
		platform.AccountID{11: 1}, []Line{LoadLine(platform.ServiceID{10: 1}, "Haircut", 45, 2500)}, "USD",
		start, start.Add(45*time.Minute), "UTC", statusBooked, &agreed,
	)
	later := agreed.Add(5 * time.Hour)
	zone, err := time.LoadLocation("Asia/Kathmandu")
	if err != nil {
		t.Fatal(err)
	}
	kept, err := appt.Move(otherLocation, otherProfessional, start.In(zone), "Asia/Kathmandu", later)
	if err != nil {
		t.Fatal(err)
	}
	if kept.StartAgreedAt() == nil || !kept.StartAgreedAt().Equal(agreed) {
		t.Fatalf("same instant changed agreement to %v", kept.StartAgreedAt())
	}
	if kept.LocationID() != otherLocation || kept.ProfessionalID() != otherProfessional {
		t.Fatal("same instant did not keep the new professional and location")
	}
	changed, err := kept.Move(otherLocation, otherProfessional, start.Add(time.Hour), "UTC", later)
	if err != nil {
		t.Fatal(err)
	}
	if changed.StartAgreedAt() == nil || !changed.StartAgreedAt().Equal(later) {
		t.Fatalf("agreement = %v, want %v", changed.StartAgreedAt(), later)
	}
}

func TestRescheduleKeepsAgreementWhenStartStays(t *testing.T) {
	ctx := context.Background()
	salon := newSalon(t)
	booked, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.jo.ID, salon.at(9, 0))
	if err != nil {
		t.Fatal(err)
	}
	original := *booked.Appointment.StartAgreedAt()
	salon.clock.At = salon.clock.At.Add(time.Hour)
	moved, err := salon.svc.Reschedule(ctx, salon.owner, booked.Appointment.ID(), salon.at(10, 0), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if moved.Appointment.StartAgreedAt() == nil || !moved.Appointment.StartAgreedAt().Equal(salon.clock.At) {
		t.Fatalf("moved agreement = %v, want %v", moved.Appointment.StartAgreedAt(), salon.clock.At)
	}

	booked, err = salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.jo.ID, salon.at(14, 0))
	if err != nil {
		t.Fatal(err)
	}
	kept := *booked.Appointment.StartAgreedAt()
	salon.clock.At = salon.clock.At.Add(time.Hour)
	same := booked.Appointment.Starts()
	changedPro, err := salon.svc.Reschedule(ctx, salon.owner, booked.Appointment.ID(), same, nil, &salon.sam.ID)
	if err != nil {
		t.Fatal(err)
	}
	if changedPro.Appointment.StartAgreedAt() == nil || !changedPro.Appointment.StartAgreedAt().Equal(kept) {
		t.Fatalf("professional change wrote %v", changedPro.Appointment.StartAgreedAt())
	}
	changedLoc, err := salon.svc.Reschedule(ctx, salon.owner, booked.Appointment.ID(), same, &salon.other.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if changedLoc.Appointment.StartAgreedAt() == nil || !changedLoc.Appointment.StartAgreedAt().Equal(kept) {
		t.Fatalf("location change wrote %v", changedLoc.Appointment.StartAgreedAt())
	}
	if !changedLoc.Appointment.Starts().UTC().Equal(same.UTC()) {
		t.Fatal("start instant changed")
	}
	if original.IsZero() {
		t.Fatal("book agreement was zero")
	}
}

func TestLoadAppointmentKeepsNullAgreement(t *testing.T) {
	start := time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)
	appt := LoadAppointment(
		platform.AppointmentID{13: 1}, platform.BusinessID{12: 1}, platform.LocationID{15: 1}, platform.ProfessionalID{14: 1},
		platform.AccountID{11: 1}, []Line{LoadLine(platform.ServiceID{10: 1}, "Haircut", 45, 2500)}, "USD",
		start, start.Add(45*time.Minute), "UTC", statusBooked, nil,
	)
	if appt.StartAgreedAt() != nil {
		t.Fatal("nil agreement loaded as a time")
	}
}
