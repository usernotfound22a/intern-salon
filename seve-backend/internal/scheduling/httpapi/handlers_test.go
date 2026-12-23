package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"seve/internal/platform"
	"seve/internal/scheduling"
	"seve/internal/scheduling/httpapi"
)

type seqGen struct {
	mu sync.Mutex
	n  uint16
}

func (g *seqGen) New() ([16]byte, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.n++
	var b [16]byte
	b[14] = byte(g.n >> 8)
	b[15] = byte(g.n)
	b[6] = 0x40
	b[8] = 0x80
	return b, nil
}

type catalog struct {
	business scheduling.BusinessView
	location scheduling.LocationView
	service  scheduling.ServiceView
	person   scheduling.ProfessionalView
	owner    platform.AccountID
	services map[platform.ServiceID]scheduling.ServiceView
	people   []scheduling.ProfessionalView
}

func (c catalog) Business(context.Context, platform.BusinessID) (scheduling.BusinessView, error) {
	return c.business, nil
}
func (c catalog) BusinessByOwner(_ context.Context, owner platform.AccountID) (scheduling.BusinessView, error) {
	if owner != c.owner {
		return scheduling.BusinessView{}, scheduling.ErrNotFound
	}
	return c.business, nil
}
func (c catalog) Location(_ context.Context, id platform.LocationID) (scheduling.LocationView, error) {
	if id != c.location.ID {
		return scheduling.LocationView{}, scheduling.ErrNotFound
	}
	return c.location, nil
}
func (c catalog) Service(_ context.Context, id platform.ServiceID) (scheduling.ServiceView, error) {
	if len(c.services) > 0 {
		service, ok := c.services[id]
		if !ok {
			return scheduling.ServiceView{}, scheduling.ErrNotFound
		}
		return service, nil
	}
	if id != c.service.ID {
		return scheduling.ServiceView{}, scheduling.ErrNotFound
	}
	return c.service, nil
}
func (c catalog) Professionals(context.Context, platform.BusinessID) ([]scheduling.ProfessionalView, error) {
	if len(c.people) > 0 {
		return c.people, nil
	}
	return []scheduling.ProfessionalView{c.person}, nil
}
func (c catalog) ProfessionalsByEmail(_ context.Context, email string) ([]scheduling.ProfessionalView, error) {
	people := c.people
	if len(people) == 0 {
		people = []scheduling.ProfessionalView{c.person}
	}
	var out []scheduling.ProfessionalView
	for _, person := range people {
		if person.Email != "" && person.Email == email {
			out = append(out, person)
		}
	}
	return out, nil
}

type auth map[string]scheduling.Actor

func (a auth) Current(_ context.Context, token string) (scheduling.Actor, error) {
	actor, ok := a[token]
	if !ok {
		return scheduling.Actor{}, scheduling.ErrUnauthenticated
	}
	return actor, nil
}

func TestSchedulingHTTP(t *testing.T) {
	gen := &seqGen{}
	businessID, _ := platform.NewBusinessID(gen)
	ownerID, _ := platform.NewAccountID(gen)
	clientID, _ := platform.NewAccountID(gen)
	locationID, _ := platform.NewLocationID(gen)
	serviceID, _ := platform.NewServiceID(gen)
	personID, _ := platform.NewProfessionalID(gen)
	hours := []scheduling.Hour{{Weekday: "monday", Opens: "09:00", Closes: "17:00"}}
	cat := catalog{
		owner:    ownerID,
		business: scheduling.BusinessView{ID: businessID, OwnerID: ownerID, Accepting: true, Cancellation: 0, Minimum: 0, Currency: "USD"},
		location: scheduling.LocationView{ID: locationID, BusinessID: businessID, Name: "Main", TimeZone: "Asia/Kathmandu", State: "active", Hours: hours},
		service:  scheduling.ServiceView{ID: serviceID, BusinessID: businessID, Name: "Haircut", Duration: 45, PriceMinor: 2500, Currency: "USD", State: "active"},
		person:   scheduling.ProfessionalView{ID: personID, BusinessID: businessID, Name: "Sam", Email: "sam@example.com", State: "active", ServiceIDs: []platform.ServiceID{serviceID}, Assignments: []scheduling.AssignmentView{{LocationID: locationID, Hours: hours}}},
	}
	repo := scheduling.NewMemRepository()
	clock := &platform.FixedClock{At: time.Date(2026, 11, 16, 1, 0, 0, 0, time.UTC)}
	svc := scheduling.NewService(repo, cat, clock, gen, nopSender{})
	srv := platform.New(nil, nil)
	httpapi.Register(srv.V1(), svc, auth{
		"client": {AccountID: clientID, Email: "blair@example.com", Name: "Blair"},
		"owner":  {AccountID: ownerID, Email: "ada@example.com", Name: "Ada"},
		"pro":    {AccountID: platform.AccountID{15: 3}, Email: "sam@example.com", Name: "Sam"},
	})
	handler := srv.Handler()
	if rec := do(handler, http.MethodPost, "/v1/appointments", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("auth %d", rec.Code)
	}
	zone, _ := time.LoadLocation("Asia/Kathmandu")
	start := time.Date(2026, 11, 16, 9, 0, 0, 0, zone)
	avail := do(handler, http.MethodGet, "/v1/locations/"+locationID.String()+"/availability?service_id="+serviceID.String()+"&date=2026-11-16", "", nil)
	if avail.Code != http.StatusOK {
		t.Fatalf("availability %d %s", avail.Code, avail.Body.String())
	}
	created := do(handler, http.MethodPost, "/v1/appointments", "client", map[string]any{
		"location_id": locationID.String(), "service_id": serviceID.String(), "professional_id": personID.String(), "start": start.Format(time.RFC3339),
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("book %d %s", created.Code, created.Body.String())
	}
	if !strings.Contains(created.Body.String(), `"status":"confirmed"`) {
		t.Fatalf("public booking status %s", created.Body.String())
	}
	var payload struct {
		Appointment struct {
			ID string `json:"id"`
		} `json:"appointment"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(created.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	object, _ := raw["appointment"].(map[string]any)
	if _, ok := object["start_agreed_at"]; ok {
		t.Fatal("appointment JSON includes start_agreed_at")
	}
	conflict := do(handler, http.MethodPost, "/v1/appointments", "owner", map[string]any{
		"location_id": locationID.String(), "service_id": serviceID.String(), "professional_id": personID.String(), "start": start.Format(time.RFC3339),
	})
	assertCode(t, conflict, http.StatusConflict, "time_taken")
	if rec := do(handler, http.MethodGet, "/v1/appointments?scope=upcoming", "client", nil); rec.Code != http.StatusOK {
		t.Fatalf("list %d", rec.Code)
	}
	if rec := do(handler, http.MethodGet, "/v1/appointments/"+payload.Appointment.ID, "owner", nil); rec.Code != http.StatusOK {
		t.Fatalf("get %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(handler, http.MethodGet, "/v1/appointments/"+payload.Appointment.ID, "pro", nil); rec.Code != http.StatusNotFound && rec.Code != http.StatusOK {
		t.Fatalf("pro get %d", rec.Code)
	}
	other := platform.LocationID{15: 9}
	moved := do(handler, http.MethodPost, "/v1/appointments/"+payload.Appointment.ID+"/reschedule", "client", map[string]any{
		"start": start.Add(time.Hour).Format(time.RFC3339), "location_id": other.String(),
	})
	assertCode(t, moved, http.StatusConflict, "location_mismatch")
	if rec := do(handler, http.MethodPost, "/v1/appointments/"+payload.Appointment.ID+"/complete", "owner", nil); rec.Code != http.StatusConflict {
		t.Fatalf("complete early %d %s", rec.Code, rec.Body.String())
	}
	cancelled := do(handler, http.MethodPost, "/v1/appointments/"+payload.Appointment.ID+"/cancel", "client", nil)
	if cancelled.Code != http.StatusOK || !strings.Contains(cancelled.Body.String(), `"status":"cancelled"`) {
		t.Fatalf("cancel %d %s", cancelled.Code, cancelled.Body.String())
	}
	again := do(handler, http.MethodPost, "/v1/appointments/"+payload.Appointment.ID+"/cancel", "client", nil)
	assertCode(t, again, http.StatusConflict, "status_final")
	if rec := do(handler, http.MethodGet, "/v1/schedule?date=2026-11-16", "owner", nil); rec.Code != http.StatusOK {
		t.Fatalf("schedule %d %s", rec.Code, rec.Body.String())
	}

	block := do(handler, http.MethodPost, "/v1/time-blocks", "owner", map[string]any{
		"kind": "professional", "professional_id": personID.String(),
		"start": start.Add(3 * time.Hour).Format(time.RFC3339), "end": start.Add(4 * time.Hour).Format(time.RFC3339),
	})
	if block.Code != http.StatusCreated {
		t.Fatalf("block %d %s", block.Code, block.Body.String())
	}
	if rec := do(handler, http.MethodGet, "/v1/clients", "owner", nil); rec.Code != http.StatusOK {
		t.Fatalf("clients %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(handler, http.MethodGet, "/v1/clients/"+clientID.String(), "owner", nil); rec.Code != http.StatusOK {
		t.Fatalf("client %d %s", rec.Code, rec.Body.String())
	}
}

func TestConcurrentBookingSameSlotOnlyOneSucceeds(t *testing.T) {
	api := newSalonAPI(t, 0, true)
	start := time.Date(2026, 11, 16, 11, 0, 0, 0, api.zone)
	request := func() *httptest.ResponseRecorder {
		return call(api.handler, http.MethodPost, "/v1/appointments", "client", map[string]any{
			"location_id": api.locationID, "service_id": api.serviceID,
			"professional_id": api.personID, "start": start.Format(time.RFC3339),
		})
	}
	begin := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, 2)
	var workers sync.WaitGroup
	for i := 0; i < 2; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-begin
			results <- request()
		}()
	}
	close(begin)
	workers.Wait()
	close(results)

	created, conflicts := 0, 0
	for result := range results {
		switch result.Code {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
			expect(t, result, http.StatusConflict, "time_taken")
			conflicts++
		default:
			t.Fatalf("unexpected response %d %s", result.Code, result.Body.String())
		}
	}
	if created != 1 || conflicts != 1 {
		t.Fatalf("created %d conflicts %d", created, conflicts)
	}
	rows, err := api.repo.ListByBusiness(context.Background(), platform.BusinessID{})
	if err != nil || len(rows) != 1 {
		t.Fatalf("stored bookings %d err %v", len(rows), err)
	}
}

func TestOwnerCanBookForAnExistingClient(t *testing.T) {
	api := newSalonAPI(t, 0, true)
	start := time.Date(2026, 11, 16, 11, 0, 0, 0, api.zone)
	api.book(t, "client", start)
	clients := call(api.handler, http.MethodGet, "/v1/clients", "owner", nil)
	var clientPayload struct {
		Clients []struct {
			AccountID string `json:"account_id"`
		} `json:"clients"`
	}
	if err := json.Unmarshal(clients.Body.Bytes(), &clientPayload); err != nil || len(clientPayload.Clients) != 1 {
		t.Fatalf("clients %s, err %v", clients.Body.String(), err)
	}
	created := call(api.handler, http.MethodPost, "/v1/appointments", "owner", map[string]any{
		"location_id": api.locationID, "service_id": api.serviceID,
		"professional_id": api.personID, "client_id": clientPayload.Clients[0].AccountID,
		"start": start.Add(2 * time.Hour).Format(time.RFC3339),
	})
	if created.Code != http.StatusCreated || !strings.Contains(created.Body.String(), `"client_id":"`+clientPayload.Clients[0].AccountID+`"`) {
		t.Fatalf("owner booking %d %s", created.Code, created.Body.String())
	}
	refused := call(api.handler, http.MethodPost, "/v1/appointments", "client", map[string]any{
		"location_id": api.locationID, "service_id": api.serviceID,
		"professional_id": api.personID, "client_id": clientPayload.Clients[0].AccountID,
		"start": start.Add(4 * time.Hour).Format(time.RFC3339),
	})
	expect(t, refused, http.StatusNotFound, "not_found")
}

func do(handler http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func assertCode(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var payload struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if rec.Code != status {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil || payload.Code != code || payload.Message == "" {
		t.Fatalf("payload %s %v", rec.Body.String(), err)
	}
}

type sequenceAPI struct {
	handler    http.Handler
	repo       *scheduling.MemRepository
	locationID string
	haircutID  string
	colorID    string
	joID       string
	samID      string
	clientID   string
	zone       *time.Location
}

func newSequenceAPI(t *testing.T) sequenceAPI {
	t.Helper()
	gen := &seqGen{}
	businessID, _ := platform.NewBusinessID(gen)
	ownerID, _ := platform.NewAccountID(gen)
	clientID, _ := platform.NewAccountID(gen)
	locationID, _ := platform.NewLocationID(gen)
	haircutID, _ := platform.NewServiceID(gen)
	colorID, _ := platform.NewServiceID(gen)
	joID, _ := platform.NewProfessionalID(gen)
	samID, _ := platform.NewProfessionalID(gen)
	hours := []scheduling.Hour{{Weekday: "monday", Opens: "09:00", Closes: "17:00"}}
	haircut := scheduling.ServiceView{ID: haircutID, BusinessID: businessID, Name: "Haircut", Duration: 45, PriceMinor: 2500, Currency: "USD", State: "active"}
	color := scheduling.ServiceView{ID: colorID, BusinessID: businessID, Name: "Color", Duration: 90, PriceMinor: 8000, Currency: "USD", State: "active"}
	jo := scheduling.ProfessionalView{ID: joID, BusinessID: businessID, Name: "Jo", Email: "jo@example.com", State: "active", ServiceIDs: []platform.ServiceID{haircutID, colorID}, Assignments: []scheduling.AssignmentView{{LocationID: locationID, Hours: hours}}}
	sam := scheduling.ProfessionalView{ID: samID, BusinessID: businessID, Name: "Sam", Email: "sam@example.com", State: "active", ServiceIDs: []platform.ServiceID{haircutID}, Assignments: []scheduling.AssignmentView{{LocationID: locationID, Hours: hours}}}
	cat := catalog{
		owner:    ownerID,
		business: scheduling.BusinessView{ID: businessID, OwnerID: ownerID, Accepting: true, Cancellation: 0, Minimum: 0, Currency: "USD"},
		location: scheduling.LocationView{ID: locationID, BusinessID: businessID, Name: "Main", TimeZone: "Asia/Kathmandu", State: "active", Hours: hours},
		services: map[platform.ServiceID]scheduling.ServiceView{haircutID: haircut, colorID: color},
		people:   []scheduling.ProfessionalView{jo, sam},
	}
	repo := scheduling.NewMemRepository()
	clock := &platform.FixedClock{At: time.Date(2026, 11, 16, 1, 0, 0, 0, time.UTC)}
	svc := scheduling.NewService(repo, cat, clock, gen, nopSender{})
	srv := platform.New(nil, nil)
	httpapi.Register(srv.V1(), svc, auth{
		"client": {AccountID: clientID, Email: "blair@example.com", Name: "Blair"},
		"owner":  {AccountID: ownerID, Email: "ada@example.com", Name: "Ada"},
	})
	zone, err := time.LoadLocation("Asia/Kathmandu")
	if err != nil {
		t.Fatal(err)
	}
	return sequenceAPI{
		handler: srv.Handler(), repo: repo, locationID: locationID.String(), haircutID: haircutID.String(),
		colorID: colorID.String(), joID: joID.String(), samID: samID.String(), clientID: clientID.String(), zone: zone,
	}
}

func TestServiceSequenceHTTP(t *testing.T) {
	api := newSequenceAPI(t)
	start := time.Date(2026, 11, 16, 10, 0, 0, 0, api.zone)
	avail := call(api.handler, http.MethodGet, "/v1/locations/"+api.locationID+"/availability?service_ids="+api.haircutID+"&service_ids="+api.colorID+"&date=2026-11-16", "", nil)
	if avail.Code != http.StatusOK {
		t.Fatalf("availability %d %s", avail.Code, avail.Body.String())
	}
	var slots struct {
		ServiceID  string   `json:"service_id"`
		ServiceIDs []string `json:"service_ids"`
		Slots      []struct {
			Start string `json:"start"`
			End   string `json:"end"`
		} `json:"slots"`
	}
	if err := json.Unmarshal(avail.Body.Bytes(), &slots); err != nil {
		t.Fatal(err)
	}
	wantEnd := time.Date(2026, 11, 16, 11, 15, 0, 0, api.zone).Format(time.RFC3339)
	if slots.ServiceID != api.haircutID || len(slots.ServiceIDs) != 2 || slots.ServiceIDs[0] != api.haircutID || slots.ServiceIDs[1] != api.colorID || len(slots.Slots) == 0 || slots.Slots[0].End != wantEnd {
		t.Fatalf("slots %+v", slots)
	}
	reversed := call(api.handler, http.MethodGet, "/v1/locations/"+api.locationID+"/availability?service_ids="+api.colorID+"&service_ids="+api.haircutID+"&date=2026-11-16", "", nil)
	var flipped struct {
		ServiceID string `json:"service_id"`
	}
	if err := json.Unmarshal(reversed.Body.Bytes(), &flipped); err != nil || flipped.ServiceID != api.colorID {
		t.Fatalf("reverse %s %v", reversed.Body.String(), err)
	}
	ignored := call(api.handler, http.MethodGet, "/v1/locations/"+api.locationID+"/availability?service_id="+api.haircutID+"&service_ids=not-a-uuid&date=2026-11-16", "", nil)
	var one struct {
		ServiceIDs []string `json:"service_ids"`
		Slots      []struct {
			End string `json:"end"`
		} `json:"slots"`
	}
	if ignored.Code != http.StatusOK {
		t.Fatalf("ignored %d %s", ignored.Code, ignored.Body.String())
	}
	if err := json.Unmarshal(ignored.Body.Bytes(), &one); err != nil || len(one.ServiceIDs) != 1 || one.Slots[0].End != time.Date(2026, 11, 16, 9, 45, 0, 0, api.zone).Format(time.RFC3339) {
		t.Fatalf("single %s", ignored.Body.String())
	}

	created := call(api.handler, http.MethodPost, "/v1/appointments", "client", map[string]any{
		"location_id": api.locationID, "service_ids": []string{api.haircutID, api.colorID}, "start": start.Format(time.RFC3339),
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("book %d %s", created.Code, created.Body.String())
	}
	var payload struct {
		Appointment struct {
			ServiceName string `json:"service_name"`
			Duration    int    `json:"duration_minutes"`
			Price       int64  `json:"price_minor"`
			Lines       []struct {
				Position int    `json:"position"`
				Name     string `json:"service_name"`
				Start    string `json:"start"`
				End      string `json:"end"`
			} `json:"lines"`
		} `json:"appointment"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	appt := payload.Appointment
	if appt.ServiceName != "Haircut" || appt.Duration != 135 || appt.Price != 10500 || len(appt.Lines) != 2 || appt.Lines[0].Name != "Haircut" || appt.Lines[1].Name != "Color" {
		t.Fatalf("payload %+v", appt)
	}
	if appt.Lines[0].Start != start.Format(time.RFC3339) || appt.Lines[0].End != start.Add(45*time.Minute).Format(time.RFC3339) || appt.Lines[1].Start != appt.Lines[0].End || appt.Lines[1].End != start.Add(135*time.Minute).Format(time.RFC3339) {
		t.Fatalf("line times %+v", appt.Lines)
	}

	kept := call(api.handler, http.MethodPost, "/v1/appointments", "client", map[string]any{
		"location_id": api.locationID, "service_id": api.haircutID, "service_ids": []any{"not-a-uuid", 1}, "professional_id": api.samID, "start": start.Add(3 * time.Hour).Format(time.RFC3339),
	})
	if kept.Code != http.StatusCreated || strings.Count(kept.Body.String(), `"service_name"`) < 1 {
		t.Fatalf("service_id wins %d %s", kept.Code, kept.Body.String())
	}
	var single struct {
		Appointment struct {
			Duration int `json:"duration_minutes"`
			Price    int `json:"price_minor"`
			Lines    []struct {
				Name string `json:"service_name"`
			} `json:"lines"`
		} `json:"appointment"`
	}
	if err := json.Unmarshal(kept.Body.Bytes(), &single); err != nil || single.Appointment.Duration != 45 || single.Appointment.Price != 2500 || len(single.Appointment.Lines) != 1 || single.Appointment.Lines[0].Name != "Haircut" {
		t.Fatalf("one line %+v %s", single, kept.Body.String())
	}
	refused := call(api.handler, http.MethodPost, "/v1/appointments", "client", map[string]any{
		"location_id": api.locationID, "service_ids": []string{api.haircutID, api.colorID}, "professional_id": api.samID, "start": start.Add(4 * time.Hour).Format(time.RFC3339),
	})
	expect(t, refused, http.StatusConflict, "professional_unavailable")
}

func TestBadServiceListWritesNothing(t *testing.T) {
	api := newSequenceAPI(t)
	start := time.Date(2026, 11, 16, 10, 0, 0, 0, api.zone).Format(time.RFC3339)
	eleven := make([]string, 11)
	for i := range eleven {
		eleven[i] = api.haircutID
	}
	bodies := []map[string]any{
		{"location_id": api.locationID, "service_ids": []string{}, "start": start},
		{"location_id": api.locationID, "service_ids": eleven, "start": start},
		{"location_id": api.locationID, "service_ids": []string{"not-a-uuid"}, "start": start},
	}
	for _, body := range bodies {
		rec := call(api.handler, http.MethodPost, "/v1/appointments", "client", body)
		expect(t, rec, http.StatusBadRequest, "invalid_body")
	}
	listed := call(api.handler, http.MethodGet, "/v1/appointments?scope=upcoming", "client", nil)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), `"appointments":[]`) && !strings.Contains(listed.Body.String(), `"appointments": []`) {
		t.Fatalf("wrote a visit %s", listed.Body.String())
	}
}

func TestAvailabilityRejectsAPresentInvalidServiceID(t *testing.T) {
	api := newSequenceAPI(t)
	valid := "/v1/locations/" + api.locationID + "/availability?service_ids=" + api.haircutID + "&date=2026-11-16"
	open := call(api.handler, http.MethodGet, valid, "", nil)
	if open.Code != http.StatusOK || !strings.Contains(open.Body.String(), `"slots":[`) {
		t.Fatalf("valid list %d %s", open.Code, open.Body.String())
	}
	for _, raw := range []string{"", "not-a-uuid"} {
		rec := call(api.handler, http.MethodGet, valid+"&service_id="+raw, "", nil)
		expect(t, rec, http.StatusBadRequest, "invalid_body")
		if strings.Contains(rec.Body.String(), api.haircutID) {
			t.Fatalf("service_ids was read for %q: %s", raw, rec.Body.String())
		}
	}
}

func TestAvailabilityWithoutAQualifiedProfessional(t *testing.T) {
	gen := &seqGen{}
	businessID, _ := platform.NewBusinessID(gen)
	locationID, _ := platform.NewLocationID(gen)
	serviceID, _ := platform.NewServiceID(gen)
	personID, _ := platform.NewProfessionalID(gen)
	hours := []scheduling.Hour{{Weekday: "monday", Opens: "09:00", Closes: "17:00"}}
	cat := catalog{
		business: scheduling.BusinessView{ID: businessID, Accepting: true, Currency: "USD"},
		location: scheduling.LocationView{ID: locationID, BusinessID: businessID, Name: "Main", TimeZone: "Asia/Kathmandu", State: "active", Hours: hours},
		service:  scheduling.ServiceView{ID: serviceID, BusinessID: businessID, Name: "Haircut", Duration: 45, PriceMinor: 2500, Currency: "USD", State: "active"},
		person:   scheduling.ProfessionalView{ID: personID, BusinessID: businessID, Name: "Sam", State: "active", Assignments: []scheduling.AssignmentView{{LocationID: locationID, Hours: hours}}},
	}
	svc := scheduling.NewService(scheduling.NewMemRepository(), cat, &platform.FixedClock{At: time.Date(2026, 11, 16, 1, 0, 0, 0, time.UTC)}, gen, nopSender{})
	srv := platform.New(nil, nil)
	httpapi.Register(srv.V1(), svc, auth{})
	open := call(srv.Handler(), http.MethodGet, "/v1/locations/"+locationID.String()+"/availability?service_id="+serviceID.String()+"&date=2026-11-16", "", nil)
	if open.Code != http.StatusOK || !strings.Contains(open.Body.String(), `"slots":[]`) {
		t.Fatalf("empty %d %s", open.Code, open.Body.String())
	}
	named := call(srv.Handler(), http.MethodGet, "/v1/locations/"+locationID.String()+"/availability?service_id="+serviceID.String()+"&professional_id="+personID.String()+"&date=2026-11-16", "", nil)
	expect(t, named, http.StatusConflict, "professional_unavailable")
}
