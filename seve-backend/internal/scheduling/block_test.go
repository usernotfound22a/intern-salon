package scheduling

import (
	"context"
	"testing"

	"seve/internal/platform"
)

func TestBlocks(t *testing.T) {
	ctx := context.Background()
	salon := newSalon(t)
	booked, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(11, 0))
	if err != nil {
		t.Fatal(err)
	}
	prof := salon.sam.ID
	loc := salon.location.ID
	if _, err := NewTimeBlock(platform.TimeBlockID(booked.Appointment.ID()), salon.location.BusinessID, "professional", prof, loc, salon.at(12, 0), salon.at(13, 0)); err == nil {
		t.Fatal("professional block accepted a location")
	}
	block, err := salon.svc.CreateBlock(ctx, salon.owner, "professional", &prof, nil, salon.at(12, 0), salon.at(14, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := salon.svc.Book(ctx, salon.client, salon.other.ID, []platform.ServiceID{salon.service.ID}, &prof, salon.at(12, 0)); err != ErrProfessionalUnavailable {
		t.Fatalf("professional block %v", err)
	}
	other := salon.other.ID
	if _, err := salon.svc.CreateBlock(ctx, salon.owner, "location", nil, &other, salon.at(15, 0), salon.at(16, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := salon.svc.Book(ctx, salon.client, salon.other.ID, []platform.ServiceID{salon.service.ID}, &prof, salon.at(15, 0)); err != ErrProfessionalUnavailable {
		t.Fatalf("location block %v", err)
	}
	if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.jo.ID, salon.at(15, 0)); err != nil {
		t.Fatalf("other location still open %v", err)
	}
	kept, err := salon.svc.Get(ctx, salon.owner, booked.Appointment.ID())
	if err != nil || kept.Appointment.Status() != statusBooked {
		t.Fatal("existing visit changed")
	}
	pro := Actor{Email: "sam@example.com", Name: "Sam"}
	if _, err := salon.svc.CreateBlock(ctx, pro, "professional", &salon.jo.ID, nil, salon.at(9, 0), salon.at(10, 0)); err != ErrNotFound {
		t.Fatalf("other professional %v", err)
	}
	own, err := salon.svc.CreateBlock(ctx, pro, "professional", &prof, nil, salon.at(9, 0), salon.at(10, 0))
	if err != nil {
		t.Fatal(err)
	}
	listed, err := salon.svc.ListBlocks(ctx, pro, salon.at(8, 0), salon.at(18, 0))
	if err != nil || len(listed) == 0 {
		t.Fatalf("list %v %d", err, len(listed))
	}
	if err := salon.svc.DeleteBlock(ctx, pro, own.ID()); err != nil {
		t.Fatal(err)
	}
	_ = block
}
