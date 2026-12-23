package scheduling

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"seve/internal/platform"
)

func TestWaitConstructor(t *testing.T) {
	created := time.Date(2000, 1, 2, 3, 4, 5, 0, time.UTC)
	start := time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)
	client := platform.AccountID{15: 1}
	business := platform.BusinessID{15: 2}
	location := platform.LocationID{15: 3}
	haircut := platform.ServiceID{15: 4}
	color := platform.ServiceID{15: 5}
	sam := platform.ProfessionalID{15: 6}
	ids := []platform.ServiceID{haircut, color, haircut}
	wait, err := NewWait(platform.WaitID{15: 7}, client, business, location, &sam, ids, start, created)
	if err != nil {
		t.Fatal(err)
	}
	if wait.Status() != statusActive || !wait.CreatedAt().Equal(created) || !wait.Starts().Equal(start) {
		t.Fatalf("stored %+v", wait)
	}
	if _, ok := wait.OpeningMailID(); ok {
		t.Fatal("opening mail was set")
	}
	if wait.ServiceKey() != haircut.String()+","+color.String()+","+haircut.String() || strings.Contains(wait.ServiceKey(), "{") {
		t.Fatalf("service key %s", wait.ServiceKey())
	}
	anyWait, err := NewWait(platform.WaitID{15: 8}, client, business, location, nil, []platform.ServiceID{haircut}, start, created)
	if err != nil || anyWait.ProfessionalID() != nil || anyWait.ServiceKey() == wait.ServiceKey() {
		t.Fatalf("any %+v %v", anyWait.ProfessionalID(), err)
	}
	named := *wait.ProfessionalID()
	if named != sam {
		t.Fatal("professional was not copied")
	}
	var ten []platform.ServiceID
	for i := 0; i < 10; i++ {
		ten = append(ten, haircut)
	}
	if _, err := NewWait(platform.WaitID{15: 9}, client, business, location, nil, ten, start, created); err != nil {
		t.Fatal(err)
	}
	if _, err := NewWait(platform.WaitID{15: 9}, client, business, location, nil, nil, start, created); err == nil {
		t.Fatal("empty services were accepted")
	}
	ten = append(ten, haircut)
	if _, err := NewWait(platform.WaitID{15: 9}, client, business, location, nil, ten, start, created); err == nil {
		t.Fatal("11 services were accepted")
	}
	left, err := wait.Leave()
	if err != nil || left.Status() != statusWaitLeft {
		t.Fatal(err)
	}
	if _, err := left.MarkBooked(); err == nil || left.Status() != statusWaitLeft {
		t.Fatal("left wait changed again")
	}
	active, _ := NewWait(platform.WaitID{15: 10}, client, business, location, nil, []platform.ServiceID{haircut}, start, created)
	booked, err := active.MarkBooked()
	if err != nil || booked.Status() != statusBooked {
		t.Fatal(err)
	}
	if again, err := booked.Expire(); err == nil || again.Status() != statusBooked {
		t.Fatal("booked wait changed")
	}
	active, _ = NewWait(platform.WaitID{15: 11}, client, business, location, nil, []platform.ServiceID{haircut}, start, created)
	expired, err := active.Expire()
	if err != nil || expired.Status() != statusWaitExpired {
		t.Fatal(err)
	}
	active, _ = NewWait(platform.WaitID{15: 12}, client, business, location, nil, []platform.ServiceID{haircut}, start, created)
	closed, err := active.Close()
	if err != nil || closed.Status() != statusWaitClosed {
		t.Fatal(err)
	}
	if _, err := closed.Leave(); err == nil {
		t.Fatal("closed wait became active")
	}
}

func TestJoinWait(t *testing.T) {
	ctx := context.Background()
	start := func(s salon) time.Time { return s.at(9, 0) }
	t.Run("saves one unreserved request", func(t *testing.T) {
		salon := newSalon(t)
		booked, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start(salon))
		if err != nil {
			t.Fatal(err)
		}
		waiter := otherActor(salon.client)
		mails := len(salon.repo.Mail)
		got, created, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start(salon))
		if err != nil || !created || got.Wait.Status() != statusActive || got.Wait.ProfessionalID() == nil || *got.Wait.ProfessionalID() != salon.sam.ID {
			t.Fatalf("join created %v err %v", created, err)
		}
		if len(salon.repo.Mail) != mails {
			t.Fatal("asking queued mail")
		}
		kept, err := salon.svc.Get(ctx, salon.client, booked.Appointment.ID())
		if err != nil || kept.Appointment.Status() != statusBooked || kept.Appointment.ProfessionalID() != salon.sam.ID || !kept.Appointment.Starts().Equal(start(salon)) {
			t.Fatalf("visit changed %v", err)
		}
		again, created, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start(salon))
		if err != nil || created || again.Wait.ID() != got.Wait.ID() {
			t.Fatalf("duplicate created %v id %s err %v", created, again.Wait.ID(), err)
		}
		rows := mustList(t, salon)
		if len(rows) != 1 {
			t.Fatalf("visits %d", len(rows))
		}
	})
	t.Run("any professional", func(t *testing.T) {
		salon := newSalon(t)
		if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start(salon)); err != nil {
			t.Fatal(err)
		}
		if _, err := salon.svc.Book(ctx, otherActor(salon.client), salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.jo.ID, start(salon)); err != nil {
			t.Fatal(err)
		}
		got, created, err := salon.svc.JoinWait(ctx, thirdActor(salon.client), salon.location.ID, []platform.ServiceID{salon.service.ID}, nil, start(salon))
		if err != nil || !created || got.Wait.ProfessionalID() != nil {
			t.Fatalf("any created %v prof %v err %v", created, got.Wait.ProfessionalID(), err)
		}
	})
	t.Run("open and own visit", func(t *testing.T) {
		salon := newSalon(t)
		if _, _, err := salon.svc.JoinWait(ctx, otherActor(salon.client), salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start(salon)); !errors.Is(err, ErrTimeOpen) || len(salon.repo.waits) != 0 {
			t.Fatalf("open %v waits %d", err, len(salon.repo.waits))
		}
		if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start(salon)); err != nil {
			t.Fatal(err)
		}
		if _, _, err := salon.svc.JoinWait(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start(salon)); !errors.Is(err, ErrAlreadyBooked) || len(salon.repo.waits) != 0 {
			t.Fatalf("own %v", err)
		}
	})
	t.Run("catalog refusals insert nothing", func(t *testing.T) {
		salon := newSalon(t)
		if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start(salon)); err != nil {
			t.Fatal(err)
		}
		missing := platform.ServiceID{15: 99}
		if _, _, err := salon.svc.JoinWait(ctx, otherActor(salon.client), salon.location.ID, []platform.ServiceID{missing}, &salon.sam.ID, start(salon)); !errors.Is(err, ErrNotFound) {
			t.Fatalf("missing %v", err)
		}
		cat := salon.svc.reader.(fakeCatalog)
		withdrawn := cat.services[salon.service.ID]
		withdrawn.State = "withdrawn"
		cat.services[salon.service.ID] = withdrawn
		salon.svc.reader = cat
		if _, _, err := salon.svc.JoinWait(ctx, otherActor(salon.client), salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start(salon)); !errors.Is(err, ErrNotBookable) {
			t.Fatalf("withdrawn %v", err)
		}
		cat = salon.svc.reader.(fakeCatalog)
		withdrawn.State = "active"
		cat.services[salon.service.ID] = withdrawn
		location := cat.locations[salon.location.ID]
		location.State = "inactive"
		cat.locations[salon.location.ID] = location
		salon.svc.reader = cat
		if _, _, err := salon.svc.JoinWait(ctx, otherActor(salon.client), salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start(salon)); !errors.Is(err, ErrNotBookable) {
			t.Fatalf("location %v", err)
		}
		cat = salon.svc.reader.(fakeCatalog)
		location.State = "active"
		cat.locations[salon.location.ID] = location
		cat.business.Accepting = false
		salon.svc.reader = cat
		if _, _, err := salon.svc.JoinWait(ctx, otherActor(salon.client), salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start(salon)); !errors.Is(err, ErrNotBookable) || len(salon.repo.waits) != 0 {
			t.Fatalf("accepting %v waits %d", err, len(salon.repo.waits))
		}
	})
	t.Run("availability refusals insert nothing", func(t *testing.T) {
		salon := newSalon(t)
		waiter := otherActor(salon.client)
		if _, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(16, 30)); !errors.Is(err, ErrProfessionalUnavailable) {
			t.Fatalf("hours %v", err)
		}
		if _, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(9, 7)); !errors.Is(err, ErrProfessionalUnavailable) {
			t.Fatalf("grid %v", err)
		}
		if _, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(9, 0).AddDate(0, 0, 91)); !errors.Is(err, ErrProfessionalUnavailable) {
			t.Fatalf("horizon %v", err)
		}
		salon.clock.At = salon.at(8, 50)
		if _, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(9, 0)); !errors.Is(err, ErrProfessionalUnavailable) {
			t.Fatalf("notice %v", err)
		}
		salon.clock.At = time.Date(2026, 11, 16, 1, 0, 0, 0, time.UTC)
		if _, err := salon.svc.CreateBlock(ctx, salon.owner, "professional", &salon.sam.ID, nil, salon.at(11, 0), salon.at(12, 0)); err != nil {
			t.Fatal(err)
		}
		if _, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(11, 0)); !errors.Is(err, ErrProfessionalUnavailable) {
			t.Fatalf("block %v", err)
		}
		cat := salon.svc.reader.(fakeCatalog)
		sam := salon.sam
		sam.ServiceIDs = nil
		cat.professionals = []ProfessionalView{salon.jo, sam}
		salon.svc.reader = cat
		if _, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &sam.ID, salon.at(12, 0)); !errors.Is(err, ErrProfessionalUnavailable) || len(salon.repo.waits) != 0 {
			t.Fatalf("ineligible %v waits %d", err, len(salon.repo.waits))
		}
	})
	t.Run("cap and order", func(t *testing.T) {
		salon, colorID := colorSalon(t)
		waiter := otherActor(salon.client)
		for i := 0; i < 10; i++ {
			at := salon.at(9, 0).Add(time.Duration(i*45) * time.Minute)
			if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, at); err != nil {
				t.Fatalf("book %d %v", i, err)
			}
			if _, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, at); err != nil {
				t.Fatalf("wait %d %v", i, err)
			}
		}
		later := salon.at(9, 0).AddDate(0, 0, 7)
		if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, later); err != nil {
			t.Fatal(err)
		}
		if _, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, later); !errors.Is(err, ErrWaitLimit) {
			t.Fatalf("limit %v", err)
		}
		active := 0
		for _, wait := range salon.repo.waits {
			if wait.status == statusActive {
				active++
			}
		}
		if active != 10 {
			t.Fatalf("active %d", active)
		}
		if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID, colorID}, &salon.jo.ID, salon.at(9, 0).AddDate(0, 0, 14)); err != nil {
			t.Fatal(err)
		}
		// The waiter is at the cap, so use a second waiter for the order check.
		next := thirdActor(salon.client)
		forward, _, err := salon.svc.JoinWait(ctx, next, salon.location.ID, []platform.ServiceID{salon.service.ID, colorID}, &salon.jo.ID, salon.at(9, 0).AddDate(0, 0, 14))
		if err != nil {
			t.Fatal(err)
		}
		reverse, _, err := salon.svc.JoinWait(ctx, next, salon.location.ID, []platform.ServiceID{colorID, salon.service.ID}, &salon.jo.ID, salon.at(9, 0).AddDate(0, 0, 14))
		if err != nil || reverse.Wait.ID() == forward.Wait.ID() || reverse.Wait.ServiceKey() == forward.Wait.ServiceKey() {
			t.Fatalf("order %v", err)
		}
		if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID, salon.service.ID}, &salon.sam.ID, salon.at(9, 0).AddDate(0, 0, 21)); err != nil {
			t.Fatal(err)
		}
		twice, _, err := salon.svc.JoinWait(ctx, next, salon.location.ID, []platform.ServiceID{salon.service.ID, salon.service.ID}, &salon.sam.ID, salon.at(9, 0).AddDate(0, 0, 21))
		if err != nil {
			t.Fatal(err)
		}
		once, _, err := salon.svc.JoinWait(ctx, next, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(9, 0).AddDate(0, 0, 21))
		if err != nil || once.Wait.ID() == twice.Wait.ID() {
			t.Fatalf("repeat %v", err)
		}
	})
	t.Run("one visit survives two confirms", func(t *testing.T) {
		salon := newSalon(t)
		if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start(salon)); err != nil {
			t.Fatal(err)
		}
		if _, err := salon.svc.Book(ctx, otherActor(salon.client), salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, start(salon)); !errors.Is(err, ErrTimeTaken) {
			t.Fatalf("second confirm %v", err)
		}
		booked := 0
		for _, row := range mustList(t, salon) {
			if row.Appointment.Status() == statusBooked {
				booked++
			}
		}
		if booked != 1 {
			t.Fatalf("booked visits %d", booked)
		}
	})
}

func TestListLeaveAndEndWaits(t *testing.T) {
	ctx := context.Background()
	salon := newSalon(t)
	if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(11, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(9, 0)); err != nil {
		t.Fatal(err)
	}
	waiter := otherActor(salon.client)
	later, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(11, 0))
	if err != nil {
		t.Fatal(err)
	}
	earlier, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(9, 0))
	if err != nil {
		t.Fatal(err)
	}
	cat := salon.svc.reader.(fakeCatalog)
	service := cat.services[salon.service.ID]
	service.Name = "Cut"
	service.Duration = 30
	service.PriceMinor = 2600
	cat.services[salon.service.ID] = service
	salon.svc.reader = cat
	rows, err := salon.svc.ListWaits(ctx, waiter)
	if err != nil || len(rows) != 2 || rows[0].Wait.ID() != earlier.Wait.ID() || rows[1].Wait.ID() != later.Wait.ID() {
		t.Fatalf("list %v %+v", err, rows)
	}
	if rows[0].LocationName != "Main" || rows[0].Services[0].Name != "Cut" || rows[0].Services[0].Duration != 30 || rows[0].Services[0].PriceMinor != 2600 || rows[0].ProfessionalName != "Sam" {
		t.Fatalf("current menu %+v", rows[0])
	}
	if _, err := salon.svc.ListWaits(ctx, salon.client); err != nil {
		t.Fatal(err)
	} else if listed, _ := salon.svc.ListWaits(ctx, salon.client); len(listed) != 0 {
		t.Fatal("another client saw the waits")
	}
	visit, _ := salon.svc.Get(ctx, salon.client, mustList(t, salon)[0].Appointment.ID())
	if err := salon.svc.LeaveWait(ctx, waiter, earlier.Wait.ID()); err != nil {
		t.Fatal(err)
	}
	if err := salon.svc.LeaveWait(ctx, salon.client, later.Wait.ID()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign leave %v", err)
	}
	if err := salon.svc.LeaveWait(ctx, waiter, earlier.Wait.ID()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second leave %v", err)
	}
	kept, _ := salon.svc.Get(ctx, salon.client, visit.Appointment.ID())
	if kept.Appointment.Status() != visit.Appointment.Status() || kept.Appointment.ProfessionalID() != visit.Appointment.ProfessionalID() || !kept.Appointment.Starts().Equal(visit.Appointment.Starts()) {
		t.Fatal("leave changed the visit")
	}
	mails := len(salon.repo.Mail)
	if err := salon.svc.EndWaits(ctx, waiter.AccountID); err != nil {
		t.Fatal(err)
	}
	if salon.repo.waits[later.Wait.ID()].Status() != statusWaitClosed || len(salon.repo.Mail) != mails {
		t.Fatalf("end status %s mails %d", salon.repo.waits[later.Wait.ID()].Status(), len(salon.repo.Mail))
	}
	if kept, _ = salon.svc.Get(ctx, salon.client, visit.Appointment.ID()); kept.Appointment.Status() != statusBooked {
		t.Fatal("end waits changed the visit")
	}
}

func TestWaitExpiryUsesNotice(t *testing.T) {
	ctx := context.Background()
	salon := newSalon(t)
	cat := salon.svc.reader.(fakeCatalog)
	cat.business.Minimum = 0
	salon.svc.reader = cat
	if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(9, 0)); err != nil {
		t.Fatal(err)
	}
	waiter := otherActor(salon.client)
	got, _, err := salon.svc.JoinWait(ctx, waiter, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(9, 0))
	if err != nil {
		t.Fatal(err)
	}
	salon.clock.At = salon.at(9, 0)
	rows, err := salon.svc.ListWaits(ctx, waiter)
	if err != nil || len(rows) != 1 || rows[0].Wait.ID() != got.Wait.ID() {
		t.Fatalf("equal clock %v %d", err, len(rows))
	}
	salon.clock.At = salon.at(9, 0).Add(-time.Minute)
	cat = salon.svc.reader.(fakeCatalog)
	cat.business.Minimum = 15
	salon.svc.reader = cat
	rows, err = salon.svc.ListWaits(ctx, waiter)
	if err != nil || len(rows) != 0 || salon.repo.waits[got.Wait.ID()].Status() != statusWaitExpired {
		t.Fatalf("notice expiry %v status %s", err, salon.repo.waits[got.Wait.ID()].Status())
	}
	if len(salon.repo.Mail) == 0 || openings(salon.repo.Mail) != nil {
		t.Fatal("expiry sent opening mail")
	}
}

func otherActor(actor Actor) Actor {
	actor.AccountID[15] = 9
	actor.Email = "cam@example.com"
	actor.Name = "Cam"
	return actor
}

func thirdActor(actor Actor) Actor {
	actor.AccountID[15] = 8
	actor.Email = "nia@example.com"
	actor.Name = "Nia"
	return actor
}
