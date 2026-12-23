package scheduling

import (
	"context"
	"testing"
	"time"

	"seve/internal/platform"
)

func TestClients(t *testing.T) {
	ctx := context.Background()
	salon := newSalon(t)
	if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(11, 0)); err != nil {
		t.Fatal(err)
	}
	closedActor := salon.client
	closedActor.AccountID = platform.AccountID{15: 8}
	closedActor.Name = "Closed"
	closedActor.Email = "closed@example.com"
	booked, err := salon.svc.Book(ctx, closedActor, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.jo.ID, salon.at(15, 0))
	if err != nil {
		t.Fatal(err)
	}
	booked.ClientClosed = true
	booked.ClientName, booked.ClientEmail, booked.ClientPhone = "", "", ""
	salon.repo.visits[booked.Appointment.ID()] = booked

	clients, err := salon.svc.ListClients(ctx, salon.owner, "", 50, 0)
	if err != nil || len(clients) != 2 {
		t.Fatalf("clients %v %d", err, len(clients))
	}
	found, visits, err := salon.svc.GetClient(ctx, salon.owner, closedActor.AccountID)
	if err != nil || !found.Closed || found.Name != "" || found.Email != "" || len(visits) != 1 {
		t.Fatalf("closed client %+v %v %d", found, err, len(visits))
	}
	matched, err := salon.svc.ListClients(ctx, salon.owner, "blair", 50, 0)
	if err != nil || len(matched) != 1 || matched[0].Email != salon.client.Email {
		t.Fatalf("search %v %+v", err, matched)
	}
	if _, err := salon.svc.ListClients(ctx, salon.client, "", 50, 0); err != ErrNotFound {
		t.Fatalf("client listing %v", err)
	}
}

func TestClientHistoryShowsSequence(t *testing.T) {
	ctx := context.Background()
	salon, colorID := colorSalon(t)
	if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID, colorID}, &salon.jo.ID, salon.at(11, 0)); err != nil {
		t.Fatal(err)
	}
	clients, err := salon.svc.ListClients(ctx, salon.owner, "blair", 50, 0)
	if err != nil || len(clients) != 1 || clients[0].AccountID != salon.client.AccountID {
		t.Fatalf("clients %+v %v", clients, err)
	}
	mine, err := salon.svc.List(ctx, salon.client, "upcoming", 50, 0)
	if err != nil || len(mine) != 1 {
		t.Fatalf("client list %v %d", err, len(mine))
	}
	visit := mine[0].Appointment
	if visit.Duration() != 135 || visit.PriceMinor() != 10500 || visit.ProfessionalID() != salon.jo.ID {
		t.Fatalf("totals %+v", visit)
	}
	if !visit.Starts().Equal(salon.at(11, 0)) || !visit.Ends().Equal(salon.at(11, 0).Add(135*time.Minute)) {
		t.Fatalf("visit %s %s", visit.Starts(), visit.Ends())
	}
	lines := visit.Lines()
	if len(lines) != 2 || lines[0].Name() != "Haircut" || lines[1].Name() != "Color" {
		t.Fatalf("lines %+v", lines)
	}
	colorStart := visit.Starts().Add(time.Duration(lines[0].Duration()) * time.Minute)
	if !visit.Ends().Equal(colorStart.Add(time.Duration(lines[1].Duration()) * time.Minute)) {
		t.Fatal("color does not start when the haircut ends")
	}
	_, visits, err := salon.svc.GetClient(ctx, salon.owner, salon.client.AccountID)
	if err != nil || len(visits) != 1 || len(visits[0].Appointment.Lines()) != 2 || visits[0].Appointment.Duration() != 135 {
		t.Fatalf("client visits %v %d", err, len(visits))
	}
}
