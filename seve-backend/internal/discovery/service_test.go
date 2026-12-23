package discovery

import (
	"context"
	"testing"
)

func TestSearchAndProfile(t *testing.T) {
	hours := []Hour{{Weekday: "monday", Opens: "09:00", Closes: "17:00"}}
	short := []Hour{{Weekday: "monday", Opens: "09:00", Closes: "09:30"}}
	hair := MenuItem{ID: "svc-hair", BusinessID: "biz", Name: "Haircut", Description: "Cut and finish", Duration: 45, PriceMinor: 2500, Currency: "USD", State: "active"}
	sam := Professional{ID: "pro-sam", Name: "Sam", State: "active", ServiceIDs: []string{hair.ID}, Assignments: []Assignment{{LocationID: "loc-main", Hours: hours}, {LocationID: "loc-east", Hours: hours}}}
	main := Snapshot{
		BusinessName: "North Salon", Description: "A quiet room", Accepting: true,
		Location: Location{ID: "loc-main", BusinessID: "biz", Name: "Main", Address: "1 Lake", City: "Kathmandu", TimeZone: "Asia/Kathmandu", Phone: "111", State: "active", Hours: hours},
		Services: []MenuItem{hair}, Professionals: []Professional{sam},
	}
	eastSam := sam
	eastSam.Assignments = []Assignment{{LocationID: "loc-east", Hours: hours}}
	east := main
	east.Location = Location{ID: "loc-east", BusinessID: "biz", Name: "East", Address: "2 Hill", City: "Lalitpur", TimeZone: "Asia/Kathmandu", Phone: "222", State: "active", Hours: hours}
	east.Professionals = []Professional{eastSam}
	paused := main
	paused.Location.ID = "loc-paused"
	paused.Location.State = "paused"
	paused.Location.City = "Kathmandu"
	retired := main
	retired.Location.ID = "loc-retired"
	retired.Location.State = "retired"
	closed := main
	closed.Accepting = false
	closed.Location.ID = "loc-closed"
	unready := main
	unready.Location.ID = "loc-empty"
	unready.Professionals = nil
	tight := main
	tight.Location.ID = "loc-tight"
	tight.Professionals = []Professional{{ID: "pro-jo", Name: "Jo", State: "active", ServiceIDs: []string{hair.ID}, Assignments: []Assignment{{LocationID: "loc-tight", Hours: short}}}}
	svc := NewService(NewMemStore(main, east, paused, retired, closed, unready, tight))
	ctx := context.Background()
	if _, err := svc.Search(ctx, "  ", ""); err != ErrInvalid {
		t.Fatalf("empty %v", err)
	}
	byService, err := svc.Search(ctx, "hair", "")
	if err != nil || len(byService) != 2 {
		t.Fatalf("service %v %d", err, len(byService))
	}
	byCity, err := svc.Search(ctx, "", "kathmandu")
	if err != nil || len(byCity) != 1 || byCity[0].LocationID != "loc-main" {
		t.Fatalf("city %+v %v", byCity, err)
	}
	both, err := svc.Search(ctx, "north", "lalitpur")
	if err != nil || len(both) != 1 || both[0].LocationName != "East" {
		t.Fatalf("both %+v %v", both, err)
	}
	profile, err := svc.Profile(ctx, "loc-main")
	if err != nil {
		t.Fatal(err)
	}
	if profile.Description == "" || profile.Location.Address == "" || len(profile.Location.Hours) != 1 || len(profile.Services) != 1 || len(profile.Professionals) != 1 {
		t.Fatalf("profile %+v", profile)
	}
	if profile.Professionals[0].Name != "Sam" || profile.Professionals[0].ID != "pro-sam" {
		t.Fatalf("professional %+v", profile.Professionals[0])
	}
	for _, id := range []string{"loc-paused", "loc-retired", "loc-closed", "loc-empty", "loc-tight", "missing"} {
		if _, err := svc.Profile(ctx, id); err != ErrNotFound {
			t.Fatalf("%s %v", id, err)
		}
	}
}
