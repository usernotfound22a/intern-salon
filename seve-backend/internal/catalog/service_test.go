package catalog

import (
	"context"
	"testing"

	"seve/internal/platform"
)

type seqGen struct{ n byte }

func (g *seqGen) New() ([16]byte, error) {
	g.n++
	var b [16]byte
	b[15] = g.n
	b[6] = 0x40
	b[8] = 0x80
	return b, nil
}

func hours() []Hour {
	return []Hour{{Weekday: "monday", Opens: "09:00", Closes: "17:00"}}
}

func TestCatalogRules(t *testing.T) {
	ctx := context.Background()
	repo := NewMemRepository()
	svc := NewService(repo, &seqGen{})
	owner := platform.AccountID{15: 1}
	other := platform.AccountID{15: 2}
	locIn := LocationInput{Name: "Main", Address: "1 High Street", City: "Kathmandu", TimeZone: "Asia/Kathmandu", Phone: "+977", Hours: hours()}

	if _, _, err := svc.CreateBusiness(ctx, owner, "North", "", "hello@north.example", "usd", locIn); err == nil {
		t.Fatal("lowercase currency accepted")
	}
	business, locations, err := svc.CreateBusiness(ctx, owner, "North", "Cuts", "hello@north.example", "USD", locIn)
	if err != nil {
		t.Fatal(err)
	}
	if business.CancellationNotice() != 1440 || business.MinimumNotice() != 15 || !business.Accepting() {
		t.Fatalf("defaults %d %d %v", business.CancellationNotice(), business.MinimumNotice(), business.Accepting())
	}
	if _, _, err := svc.CreateBusiness(ctx, owner, "Second", "", "a@b.c", "USD", locIn); err != ErrBusinessExists {
		t.Fatalf("second business %v", err)
	}
	if _, _, err := svc.UpdateBusiness(ctx, owner, BusinessPatch{CurrencySent: true}); err != ErrCurrencyFixed {
		t.Fatalf("currency %v", err)
	}
	tooLong := 43201
	if _, _, err := svc.UpdateBusiness(ctx, owner, BusinessPatch{Cancellation: &tooLong}); err == nil {
		t.Fatal("cancellation cap")
	}
	zero := 0
	week := 10080
	updated, locs, err := svc.UpdateBusiness(ctx, owner, BusinessPatch{Cancellation: &zero, Minimum: &week})
	if err != nil || updated.CancellationNotice() != 0 || updated.MinimumNotice() != 10080 {
		t.Fatal(err)
	}
	if locs[0].State() != "active" {
		t.Fatal("business update changed location state")
	}
	accepting := false
	_, pausedBusinessLocations, err := svc.UpdateBusiness(ctx, owner, BusinessPatch{Accepting: &accepting})
	if err != nil || pausedBusinessLocations[0].State() != "active" {
		t.Fatal("pausing the business changed location state")
	}
	paused, err := svc.UpdateLocation(ctx, owner, locations[0].ID(), LocationInput{
		Name: "Main", Address: "1 High Street", City: "Kathmandu", TimeZone: "Asia/Kathmandu", Phone: "+977", Hours: hours(), State: "paused",
	})
	if err != nil || paused.State() != "paused" {
		t.Fatal(err)
	}
	accepting = true
	_, resumed, err := svc.UpdateBusiness(ctx, owner, BusinessPatch{Accepting: &accepting})
	if err != nil || resumed[0].State() != "paused" {
		t.Fatalf("resume cleared a paused location: %v", err)
	}
	if AcceptsNewBookings(resumed) {
		t.Fatal("paused-only business accepts bookings")
	}

	badHours := []Hour{{Weekday: "monday", Opens: "09:10", Closes: "17:00"}}
	if _, err := svc.CreateLocation(ctx, owner, LocationInput{Name: "East", Address: "2", City: "Lalitpur", TimeZone: "Asia/Kathmandu", Phone: "1", Hours: badHours}); err == nil {
		t.Fatal("off-grid hours accepted")
	}
	if _, err := svc.CreateLocation(ctx, owner, LocationInput{Name: "East", Address: "2", City: "Lalitpur", TimeZone: "Not/AZone", Phone: "1", Hours: hours()}); err == nil {
		t.Fatal("bad zone accepted")
	}
	if _, err := svc.CreateService(ctx, owner, "Trim", "", 4, 100); err == nil {
		t.Fatal("short duration")
	}
	if _, err := svc.CreateService(ctx, owner, "Trim", "", 45, -1); err == nil {
		t.Fatal("negative price")
	}
	item, err := svc.CreateService(ctx, owner, "Haircut", "", 45, 2500)
	if err != nil {
		t.Fatal(err)
	}
	withdrawn, err := svc.UpdateService(ctx, owner, item.ID(), "Haircut", "", 45, 2500, "withdrawn")
	if err != nil {
		t.Fatal(err)
	}
	activeLoc, err := svc.UpdateLocation(ctx, owner, locations[0].ID(), LocationInput{
		Name: "Main", Address: "1 High Street", City: "Kathmandu", TimeZone: "Asia/Kathmandu", Phone: "+977", Hours: hours(), State: "active",
	})
	if err != nil {
		t.Fatal(err)
	}
	person, err := svc.CreateProfessional(ctx, owner, ProfessionalInput{
		Name: "Sam", Email: "Sam@Example.com", ServiceIDs: []platform.ServiceID{item.ID()},
		Assigned: []Assignment{{LocationID: activeLoc.ID(), Hours: hours()}},
	})
	if err != nil || person.Email() != "sam@example.com" {
		t.Fatal(err)
	}
	if Offered(withdrawn, activeLoc, []Professional{person}) {
		t.Fatal("withdrawn service offered")
	}
	inactive, err := svc.UpdateProfessional(ctx, owner, person.ID(), ProfessionalInput{
		Name: "Sam", ServiceIDs: []platform.ServiceID{item.ID()},
		Assigned: []Assignment{{LocationID: activeLoc.ID(), Hours: hours()}}, State: "inactive",
	})
	if err != nil {
		t.Fatal(err)
	}
	restored, _ := withdrawn.Update("Haircut", "", 45, 2500, "active")
	if Offered(restored, activeLoc, []Professional{inactive}) {
		t.Fatal("inactive professional offered")
	}
	activePerson := LoadProfessional(person.ID(), person.BusinessID(), "Sam", "", "active", person.ServiceIDs(), nil)
	if Offered(restored, activeLoc, []Professional{activePerson}) {
		t.Fatal("unassigned professional offered")
	}
	if _, _, err := svc.GetBusiness(ctx, other); err != ErrNotFound {
		t.Fatalf("other owner %v", err)
	}
	if _, err := svc.GetLocation(ctx, other, activeLoc.ID()); err != ErrNotFound {
		t.Fatal("other owner location")
	}
	_ = business
}
