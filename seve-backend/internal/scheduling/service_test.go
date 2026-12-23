package scheduling

import (
	"context"
	"strings"
	"testing"
	"time"

	"seve/internal/platform"
)

type seqGen struct{ n uint16 }

func (g *seqGen) New() ([16]byte, error) {
	g.n++
	var b [16]byte
	b[14] = byte(g.n >> 8)
	b[15] = byte(g.n)
	b[6] = 0x40
	b[8] = 0x80
	return b, nil
}

type fakeCatalog struct {
	business      BusinessView
	locations     map[platform.LocationID]LocationView
	services      map[platform.ServiceID]ServiceView
	professionals []ProfessionalView
}

func (f fakeCatalog) Business(_ context.Context, id platform.BusinessID) (BusinessView, error) {
	if f.business.ID != id {
		return BusinessView{}, ErrNotFound
	}
	return f.business, nil
}

func (f fakeCatalog) BusinessByOwner(_ context.Context, owner platform.AccountID) (BusinessView, error) {
	if f.business.OwnerID != owner {
		return BusinessView{}, ErrNotFound
	}
	return f.business, nil
}

func (f fakeCatalog) Location(_ context.Context, id platform.LocationID) (LocationView, error) {
	location, ok := f.locations[id]
	if !ok {
		return LocationView{}, ErrNotFound
	}
	return location, nil
}

func (f fakeCatalog) Service(_ context.Context, id platform.ServiceID) (ServiceView, error) {
	service, ok := f.services[id]
	if !ok {
		return ServiceView{}, ErrNotFound
	}
	return service, nil
}

func (f fakeCatalog) Professionals(_ context.Context, business platform.BusinessID) ([]ProfessionalView, error) {
	var out []ProfessionalView
	for _, person := range f.professionals {
		if person.BusinessID == business {
			out = append(out, person)
		}
	}
	return out, nil
}

func (f fakeCatalog) ProfessionalsByEmail(_ context.Context, email string) ([]ProfessionalView, error) {
	var out []ProfessionalView
	for _, person := range f.professionals {
		if person.Email != "" && person.Email == strings.ToLower(email) {
			out = append(out, person)
		}
	}
	return out, nil
}

func mondayHours() []Hour {
	return []Hour{{Weekday: "monday", Opens: "09:00", Closes: "17:00"}}
}

type salon struct {
	svc      *Service
	repo     *MemRepository
	clock    *platform.FixedClock
	owner    Actor
	client   Actor
	location LocationView
	other    LocationView
	service  ServiceView
	sam      ProfessionalView
	jo       ProfessionalView
	locZone  *time.Location
}

func newSalon(t *testing.T) salon {
	t.Helper()
	gen := &seqGen{}
	businessID, _ := platform.NewBusinessID(gen)
	ownerID, _ := platform.NewAccountID(gen)
	clientID, _ := platform.NewAccountID(gen)
	locationID, _ := platform.NewLocationID(gen)
	otherID, _ := platform.NewLocationID(gen)
	serviceID, _ := platform.NewServiceID(gen)
	joID, _ := platform.NewProfessionalID(gen)
	samID, _ := platform.NewProfessionalID(gen)
	zone, err := time.LoadLocation("Asia/Kathmandu")
	if err != nil {
		t.Fatal(err)
	}
	business := BusinessView{ID: businessID, OwnerID: ownerID, Name: "North", Accepting: true, Cancellation: 1440, Minimum: 15, Currency: "USD"}
	location := LocationView{ID: locationID, BusinessID: businessID, Name: "Main", City: "Kathmandu", TimeZone: "Asia/Kathmandu", State: "active", Hours: mondayHours()}
	other := LocationView{ID: otherID, BusinessID: businessID, Name: "East", City: "Lalitpur", TimeZone: "Asia/Kathmandu", State: "active", Hours: mondayHours()}
	service := ServiceView{ID: serviceID, BusinessID: businessID, Name: "Haircut", Duration: 45, PriceMinor: 2500, Currency: "USD", State: "active"}
	sam := ProfessionalView{ID: samID, BusinessID: businessID, Name: "Sam", Email: "sam@example.com", State: "active", ServiceIDs: []platform.ServiceID{serviceID}, Assignments: []AssignmentView{{LocationID: locationID, Hours: mondayHours()}, {LocationID: otherID, Hours: mondayHours()}}}
	jo := ProfessionalView{ID: joID, BusinessID: businessID, Name: "Jo", State: "active", ServiceIDs: []platform.ServiceID{serviceID}, Assignments: []AssignmentView{{LocationID: locationID, Hours: mondayHours()}, {LocationID: otherID, Hours: mondayHours()}}}
	catalog := fakeCatalog{business: business, locations: map[platform.LocationID]LocationView{locationID: location, otherID: other}, services: map[platform.ServiceID]ServiceView{serviceID: service}, professionals: []ProfessionalView{jo, sam}}
	repo := NewMemRepository()
	clock := &platform.FixedClock{At: time.Date(2026, 11, 16, 1, 0, 0, 0, time.UTC)}
	return salon{
		svc: NewService(repo, catalog, clock, gen, nopSender{}), repo: repo, clock: clock,
		owner:    Actor{AccountID: ownerID, Email: "ada@example.com", Name: "Ada"},
		client:   Actor{AccountID: clientID, Email: "blair@example.com", Name: "Blair", Phone: "100"},
		location: location, other: other, service: service, sam: sam, jo: jo, locZone: zone,
	}
}

func (s salon) at(hour, min int) time.Time {
	return time.Date(2026, 11, 16, hour, min, 0, 0, s.locZone)
}

func TestBookAndAvailability(t *testing.T) {
	ctx := context.Background()
	salon := newSalon(t)
	zone, slots, err := salon.svc.Availability(ctx, salon.location.ID, []platform.ServiceID{salon.service.ID}, "2026-11-16", nil)
	if err != nil || zone != "Asia/Kathmandu" || len(slots) == 0 {
		t.Fatalf("availability %v %d", err, len(slots))
	}
	last := slots[len(slots)-1]
	if !last.End.Equal(salon.at(17, 0)) && last.End.After(salon.at(17, 0)) {
		t.Fatalf("slot ends after close %s", last.End)
	}
	booked, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID}, nil, salon.at(9, 0))
	if err != nil {
		t.Fatal(err)
	}
	if booked.Appointment.ProfessionalID() != salon.jo.ID {
		t.Fatalf("lowest id %s want %s", booked.Appointment.ProfessionalID(), salon.jo.ID)
	}
	if booked.Appointment.PriceMinor() != 2500 || booked.Appointment.Duration() != 45 || booked.Appointment.Currency() != "USD" {
		t.Fatalf("snapshot %+v", booked.Appointment)
	}
	again, err := salon.svc.Get(ctx, salon.client, booked.Appointment.ID())
	if err != nil || again.Appointment.PriceMinor() != booked.Appointment.PriceMinor() || again.Appointment.LocationID() != booked.Appointment.LocationID() || again.Appointment.ProfessionalID() != booked.Appointment.ProfessionalID() {
		t.Fatalf("read after book %v", err)
	}
	if len(salon.repo.Mail) != 1 || salon.repo.Mail[0].To != salon.client.Email || !strings.Contains(salon.repo.Mail[0].Body, "Main") || !strings.Contains(salon.repo.Mail[0].Body, "Haircut") || !strings.Contains(salon.repo.Mail[0].Body, "Jo") {
		t.Fatalf("mail %+v", salon.repo.Mail)
	}
	otherClient := salon.client
	otherClient.AccountID[15] = 9
	otherClient.Email = "cam@example.com"
	if _, err := salon.svc.Book(ctx, otherClient, salon.other.ID, []platform.ServiceID{salon.service.ID}, &salon.jo.ID, salon.at(9, 0)); err != ErrTimeTaken {
		t.Fatalf("cross location %v", err)
	}
	if _, err := salon.svc.Book(ctx, otherClient, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(9, 7)); err != ErrProfessionalUnavailable {
		t.Fatalf("off grid %v", err)
	}
	if _, err := salon.svc.Book(ctx, otherClient, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(16, 30)); err != ErrProfessionalUnavailable {
		t.Fatalf("past close %v", err)
	}
	exact, err := salon.svc.Book(ctx, otherClient, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(16, 15))
	if err != nil || !exact.Appointment.Ends().Equal(salon.at(17, 0)) {
		t.Fatalf("exact close %v", err)
	}
	kept := len(mustList(t, salon))
	salon.clock.At = salon.at(10, 0)
	if _, err := salon.svc.Book(ctx, otherClient, salon.location.ID, []platform.ServiceID{salon.service.ID}, &salon.sam.ID, salon.at(9, 30)); err != ErrProfessionalUnavailable {
		t.Fatalf("past start %v", err)
	}
	if got := len(mustList(t, salon)); got != kept {
		t.Fatalf("refused book changed schedule %d %d", got, kept)
	}
}

func mustList(t *testing.T, salon salon) []Record {
	t.Helper()
	rows, err := salon.repo.ListByBusiness(context.Background(), salon.location.BusinessID)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

type nopSender struct{}

func (nopSender) Send(context.Context, Mail) error { return nil }

func colorSalon(t *testing.T) (salon, platform.ServiceID) {
	t.Helper()
	s := newSalon(t)
	cat := s.svc.reader.(fakeCatalog)
	colorID := platform.ServiceID{15: 77}
	cat.services[colorID] = ServiceView{
		ID: colorID, BusinessID: s.location.BusinessID, Name: "Color", Duration: 90, PriceMinor: 8000, Currency: "USD", State: "active",
	}
	jo := s.jo
	jo.Email = "jo@example.com"
	jo.ServiceIDs = []platform.ServiceID{s.service.ID, colorID}
	sam := s.sam
	sam.ServiceIDs = []platform.ServiceID{s.service.ID, colorID}
	cat.professionals = []ProfessionalView{jo, sam}
	s.svc.reader = cat
	s.jo = jo
	s.sam = sam
	return s, colorID
}

func TestBookSequence(t *testing.T) {
	ctx := context.Background()
	salon, colorID := colorSalon(t)
	ids := []platform.ServiceID{salon.service.ID, colorID}
	booked, err := salon.svc.Book(ctx, salon.client, salon.location.ID, ids, nil, salon.at(10, 0))
	if err != nil {
		t.Fatal(err)
	}
	if booked.Appointment.ProfessionalID() != salon.jo.ID {
		t.Fatal("sequence was not assigned to the lowest free professional")
	}
	lines := booked.Appointment.Lines()
	if len(lines) != 2 || lines[0].Name() != "Haircut" || lines[1].Name() != "Color" || lines[0].Duration() != 45 || lines[1].Duration() != 90 {
		t.Fatalf("lines %+v", lines)
	}
	if booked.Appointment.Duration() != 135 || booked.Appointment.PriceMinor() != 10500 || booked.Appointment.ServiceName() != "Haircut" {
		t.Fatalf("totals %d %d %s", booked.Appointment.Duration(), booked.Appointment.PriceMinor(), booked.Appointment.ServiceName())
	}
	colorStart := booked.Appointment.Starts().Add(45 * time.Minute)
	if !booked.Appointment.Ends().Equal(colorStart.Add(90 * time.Minute)) {
		t.Fatal("color does not start when the haircut ends")
	}
	if len(salon.repo.Mail) != 1 || salon.repo.Mail[0].Subject != "Visit booked" || !serviceOrder(salon.repo.Mail[0].Body, "Haircut", "Color") {
		t.Fatalf("mail %+v", salon.repo.Mail)
	}

	reversed, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{colorID, salon.service.ID}, &salon.sam.ID, salon.at(13, 0))
	if err != nil || reversed.Appointment.Lines()[0].Name() != "Color" || reversed.Appointment.Lines()[1].Name() != "Haircut" {
		t.Fatalf("reverse %v %+v", err, reversed.Appointment.Lines())
	}
	duplicated, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{salon.service.ID, salon.service.ID}, &salon.jo.ID, salon.at(15, 15))
	if err != nil || duplicated.Appointment.Duration() != 90 || duplicated.Appointment.PriceMinor() != 5000 || len(duplicated.Appointment.Lines()) != 2 {
		t.Fatalf("duplicate %v %+v", err, duplicated.Appointment.Lines())
	}

	cat := salon.svc.reader.(fakeCatalog)
	changed := cat.services[salon.service.ID]
	changed.Name, changed.Duration, changed.PriceMinor = "Cut", 15, 1
	cat.services[salon.service.ID] = changed
	salon.svc.reader = cat
	again, err := salon.svc.Get(ctx, salon.client, booked.Appointment.ID())
	if err != nil || again.Appointment.Lines()[0].Name() != "Haircut" || again.Appointment.Duration() != 135 || again.Appointment.PriceMinor() != 10500 {
		t.Fatalf("menu edit changed the visit %v", err)
	}
}

func TestSequenceUsesTheWholeBlock(t *testing.T) {
	ctx := context.Background()
	salon, colorID := colorSalon(t)
	ids := []platform.ServiceID{salon.service.ID, colorID}
	if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, ids, &salon.jo.ID, salon.at(15, 0)); err != ErrProfessionalUnavailable {
		t.Fatalf("first service fit %v", err)
	}
	booked, err := salon.svc.Book(ctx, salon.client, salon.location.ID, ids, &salon.jo.ID, salon.at(14, 45))
	if err != nil || !booked.Appointment.Ends().Equal(salon.at(17, 0)) {
		t.Fatalf("exact close %v %s", err, booked.Appointment.Ends())
	}
}

func TestSequenceStaffingAndBookableState(t *testing.T) {
	ctx := context.Background()
	salon, colorID := colorSalon(t)
	cat := salon.svc.reader.(fakeCatalog)
	for i := range cat.professionals {
		if cat.professionals[i].ID == salon.sam.ID {
			cat.professionals[i].ServiceIDs = []platform.ServiceID{salon.service.ID}
		}
	}
	salon.svc.reader = cat
	ids := []platform.ServiceID{salon.service.ID, colorID}
	if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, ids, &salon.sam.ID, salon.at(10, 0)); err != ErrProfessionalUnavailable {
		t.Fatalf("partial professional %v", err)
	}
	booked, err := salon.svc.Book(ctx, salon.client, salon.location.ID, ids, nil, salon.at(10, 0))
	if err != nil || booked.Appointment.ProfessionalID() != salon.jo.ID {
		t.Fatalf("lowest qualified %v", err)
	}

	withdrawn := platform.ServiceID{15: 88}
	missing := platform.ServiceID{15: 99}
	cat.services[withdrawn] = ServiceView{ID: withdrawn, BusinessID: salon.location.BusinessID, Name: "Old", Duration: 30, PriceMinor: 100, Currency: "USD", State: "withdrawn"}
	salon.svc.reader = cat
	if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{missing, withdrawn}, nil, salon.at(14, 0)); err != ErrNotFound {
		t.Fatalf("missing before withdrawn %v", err)
	}
	if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, []platform.ServiceID{withdrawn}, nil, salon.at(14, 0)); err != ErrNotBookable {
		t.Fatalf("withdrawn %v", err)
	}
	closed := cat.locations[salon.location.ID]
	closed.State = "closed"
	cat.locations[salon.location.ID] = closed
	salon.svc.reader = cat
	if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, ids, &salon.jo.ID, salon.at(14, 0)); err != ErrNotBookable {
		t.Fatalf("location %v", err)
	}
	closed.State = "active"
	cat.locations[salon.location.ID] = closed
	cat.business.Accepting = false
	salon.svc.reader = cat
	if _, err := salon.svc.Book(ctx, salon.client, salon.location.ID, ids, &salon.jo.ID, salon.at(14, 0)); err != ErrNotBookable {
		t.Fatalf("business %v", err)
	}
}

func TestAvailabilityWhenNobodyCanPerformTheSequence(t *testing.T) {
	ctx := context.Background()
	salon := newSalon(t)
	cat := salon.svc.reader.(fakeCatalog)
	for i := range cat.professionals {
		cat.professionals[i].ServiceIDs = nil
	}
	salon.svc.reader = cat
	_, slots, err := salon.svc.Availability(ctx, salon.location.ID, []platform.ServiceID{salon.service.ID}, "2026-11-16", nil)
	if err != nil || len(slots) != 0 {
		t.Fatalf("omitted professional %v %d", err, len(slots))
	}
	if _, _, err := salon.svc.Availability(ctx, salon.location.ID, []platform.ServiceID{salon.service.ID}, "2026-11-16", &salon.sam.ID); err != ErrProfessionalUnavailable {
		t.Fatalf("named professional %v", err)
	}
}

func serviceOrder(body, first, second string) bool {
	hair := strings.Index(body, "Service: "+first)
	color := strings.Index(body, "Service: "+second)
	professional := strings.Index(body, "Professional:")
	return hair >= 0 && hair < color && color < professional
}
