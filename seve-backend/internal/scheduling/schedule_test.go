package scheduling

import (
	"context"
	"errors"
	"testing"
	"time"

	"seve/internal/platform"
)

func TestScheduleAndOutcome(t *testing.T) {
	ctx := context.Background()
	salon := newSalon(t)
	booked, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(11, 0))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := salon.svc.Schedule(ctx, salon.owner, "2026-11-16", nil, nil)
	if err != nil || len(rows) != 1 || rows[0].LocationName == "" || rows[0].ProfessionalName == "" {
		t.Fatalf("owner schedule %v %d", err, len(rows))
	}
	one, err := salon.svc.Schedule(ctx, salon.owner, "2026-11-16", &salon.location.ID, nil)
	if err != nil || len(one) != 1 {
		t.Fatalf("one location %v", err)
	}
	pro := Actor{AccountID: platform.AccountID{15: 7}, Email: "sam@example.com", Name: "Sam"}
	mine, err := salon.svc.Schedule(ctx, pro, "2026-11-16", nil, nil)
	if err != nil || len(mine) != 1 || mine[0].Appointment.LocationID() != salon.location.ID {
		t.Fatalf("professional schedule %v %d", err, len(mine))
	}
	if _, err := salon.svc.Complete(ctx, salon.owner, booked.Appointment.ID()); !errors.Is(err, ErrNotStarted) {
		t.Fatalf("early complete %v", err)
	}
	salon.clock.At = booked.Appointment.Starts()
	done, err := salon.svc.Complete(ctx, pro, booked.Appointment.ID())
	if err != nil || done.Appointment.Status() != statusCompleted {
		t.Fatalf("complete %v", err)
	}
	again, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.jo.ID, salon.at(15, 0))
	if err != nil {
		t.Fatal(err)
	}
	salon.clock.At = again.Appointment.Starts().Add(time.Minute)
	missed, err := salon.svc.NoShow(ctx, salon.owner, again.Appointment.ID())
	if err != nil || missed.Appointment.Status() != statusNoShow {
		t.Fatalf("no show %v", err)
	}
}

func TestScheduleCapacity(t *testing.T) {
	ctx := context.Background()
	base := newSalon(t)
	gen := &seqGen{n: 1000}
	var people []ProfessionalView
	for i := 0; i < 20; i++ {
		id, err := platform.NewProfessionalID(gen)
		if err != nil {
			t.Fatal(err)
		}
		people = append(people, ProfessionalView{
			ID: id, BusinessID: base.location.BusinessID, Name: "P", State: "active",
			ServiceIDs:  []platform.ServiceID{base.service.ID},
			Assignments: []AssignmentView{{LocationID: base.location.ID, Hours: mondayHours()}},
		})
	}
	catalog := base.svc.reader.(fakeCatalog)
	catalog.professionals = people
	base.svc.reader = catalog
	starts := []int{9 * 60, 9*60 + 45, 10*60 + 30, 11*60 + 15, 12 * 60, 12*60 + 45, 13*60 + 30, 14*60 + 15, 15 * 60, 15*60 + 45}
	client := base.client
	for _, person := range people {
		id := person.ID
		for _, min := range starts {
			client.AccountID[14]++
			if _, err := base.svc.Book(ctx, client, base.location.ID, []platform.ServiceID{base.service.ID}, &id, base.at(min/60, min%60)); err != nil {
				t.Fatalf("book %v", err)
			}
		}
	}
	rows, err := base.svc.Schedule(ctx, base.owner, "2026-11-16", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 200 {
		t.Fatalf("visits %d", len(rows))
	}
	for _, row := range rows {
		if row.LocationName == "" || row.Appointment.ServiceName() == "" || row.ProfessionalName == "" {
			t.Fatal("missing schedule fields")
		}
	}
}

func TestScheduleShowsOneVisitForASequence(t *testing.T) {
	ctx := context.Background()
	salon, colorID := colorSalon(t)
	if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID, colorID}, &salon.jo.ID, salon.at(11, 0)); err != nil {
		t.Fatal(err)
	}
	rows, err := salon.svc.Schedule(ctx, salon.owner, "2026-11-16", nil, nil)
	if err != nil || len(rows) != 1 || len(rows[0].Appointment.Lines()) != 2 {
		t.Fatalf("schedule %v %d", err, len(rows))
	}
	filtered, err := salon.svc.Schedule(ctx, salon.owner, "2026-11-16", &salon.location.ID, nil)
	if err != nil || len(filtered) != 1 || filtered[0].Appointment.Lines()[1].Name() != "Color" {
		t.Fatalf("location %v", err)
	}
	pro := Actor{AccountID: platform.AccountID{15: 7}, Email: "jo@example.com", Name: "Jo"}
	mine, err := salon.svc.Schedule(ctx, pro, "2026-11-16", nil, nil)
	if err != nil || len(mine) != 1 || len(mine[0].Appointment.Lines()) != 2 || mine[0].Appointment.ProfessionalID() != salon.jo.ID {
		t.Fatalf("professional %v %d", err, len(mine))
	}
}
