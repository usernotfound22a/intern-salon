package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"seve/internal/platform"
	"seve/internal/scheduling"
	"seve/internal/scheduling/httpapi"
)

type salonAPI struct {
	handler    http.Handler
	repo       *scheduling.MemRepository
	clock      *platform.FixedClock
	locationID string
	otherID    string
	serviceID  string
	foreignID  string
	personID   string
	zone       *time.Location
}

func newSalonAPI(t *testing.T, cancellation int, accepting bool) salonAPI {
	t.Helper()
	gen := &seqGen{}
	businessID, _ := platform.NewBusinessID(gen)
	ownerID, _ := platform.NewAccountID(gen)
	clientID, _ := platform.NewAccountID(gen)
	locationID, _ := platform.NewLocationID(gen)
	otherID, _ := platform.NewLocationID(gen)
	serviceID, _ := platform.NewServiceID(gen)
	foreignID, _ := platform.NewServiceID(gen)
	personID, _ := platform.NewProfessionalID(gen)
	hours := []scheduling.Hour{{Weekday: "monday", Opens: "09:00", Closes: "17:00"}}
	cat := catalog{
		owner:    ownerID,
		business: scheduling.BusinessView{ID: businessID, OwnerID: ownerID, Accepting: accepting, Cancellation: cancellation, Minimum: 0, Currency: "USD"},
		location: scheduling.LocationView{ID: locationID, BusinessID: businessID, Name: "Main", TimeZone: "Asia/Kathmandu", State: "active", Hours: hours},
		service:  scheduling.ServiceView{ID: serviceID, BusinessID: businessID, Name: "Haircut", Duration: 45, PriceMinor: 2500, Currency: "USD", State: "active"},
		person: scheduling.ProfessionalView{
			ID: personID, BusinessID: businessID, Name: "Sam", Email: "sam@example.com", State: "active",
			ServiceIDs:  []platform.ServiceID{serviceID},
			Assignments: []scheduling.AssignmentView{{LocationID: locationID, Hours: hours}, {LocationID: otherID, Hours: hours}},
		},
	}
	cat.services = map[platform.ServiceID]scheduling.ServiceView{
		serviceID: cat.service,
		foreignID: {ID: foreignID, BusinessID: platform.BusinessID{15: 9}, Name: "Other", Duration: 30, PriceMinor: 100, Currency: "USD", State: "active"},
	}
	clock := &platform.FixedClock{At: time.Date(2026, 11, 16, 1, 0, 0, 0, time.UTC)}
	repo := scheduling.NewMemRepository()
	svc := scheduling.NewService(repo, cat, clock, gen, nopSender{})
	srv := platform.New(nil, nil)
	httpapi.Register(srv.V1(), svc, auth{
		"client": {AccountID: clientID, Email: "blair@example.com", Name: "Blair"},
		"owner":  {AccountID: ownerID, Email: "ada@example.com", Name: "Ada"},
		"pro":    {AccountID: platform.AccountID{15: 3}, Email: "sam@example.com", Name: "Sam"},
		"other":  {AccountID: platform.AccountID{15: 4}, Email: "jo@example.com", Name: "Jo"},
	})
	zone, err := time.LoadLocation("Asia/Kathmandu")
	if err != nil {
		t.Fatal(err)
	}
	return salonAPI{handler: srv.Handler(), repo: repo, clock: clock, locationID: locationID.String(), otherID: otherID.String(), serviceID: serviceID.String(), foreignID: foreignID.String(), personID: personID.String(), zone: zone}
}

func (s salonAPI) book(t *testing.T, token string, start time.Time) string {
	t.Helper()
	rec := call(s.handler, http.MethodPost, "/v1/appointments", token, map[string]any{
		"location_id": s.locationID, "service_id": s.serviceID, "professional_id": s.personID, "start": start.Format(time.RFC3339),
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("book %d %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Appointment struct {
			ID string `json:"id"`
		} `json:"appointment"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	return payload.Appointment.ID
}

func call(handler http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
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

func expect(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var payload struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if rec.Code != status {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if code == "" {
		return
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil || payload.Code != code || payload.Message == "" {
		t.Fatalf("payload %s %v", rec.Body.String(), err)
	}
}

func TestNotBookableAndUnavailable(t *testing.T) {
	closed := newSalonAPI(t, 0, false)
	rec := call(closed.handler, http.MethodGet, "/v1/locations/"+closed.locationID+"/availability?service_id="+closed.serviceID+"&date=2026-11-16", "", nil)
	expect(t, rec, http.StatusConflict, "not_bookable")
	open := newSalonAPI(t, 0, true)
	start := time.Date(2026, 11, 16, 9, 7, 0, 0, open.zone)
	rec = call(open.handler, http.MethodPost, "/v1/appointments", "client", map[string]any{
		"location_id": open.locationID, "service_id": open.serviceID, "professional_id": open.personID, "start": start.Format(time.RFC3339),
	})
	expect(t, rec, http.StatusConflict, "professional_unavailable")
	missing := call(open.handler, http.MethodGet, "/v1/appointments/55555555-5555-4555-8555-555555555555", "client", nil)
	expect(t, missing, http.StatusNotFound, "not_found")
}
