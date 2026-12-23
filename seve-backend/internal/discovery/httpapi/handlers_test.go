package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"seve/internal/discovery"
	"seve/internal/discovery/httpapi"
	"seve/internal/platform"
)

func TestDiscoveryHTTP(t *testing.T) {
	hours := []discovery.Hour{{Weekday: "monday", Opens: "09:00", Closes: "17:00"}}
	locationID := "11111111-1111-4111-8111-111111111111"
	businessID := "22222222-2222-4222-8222-222222222222"
	serviceID := "33333333-3333-4333-8333-333333333333"
	personID := "44444444-4444-4444-8444-444444444444"
	store := discovery.NewMemStore(discovery.Snapshot{
		BusinessName: "North Salon", Description: "A quiet room", Accepting: true,
		Location:      discovery.Location{ID: locationID, BusinessID: businessID, Name: "Main", Address: "1 Lake", City: "Kathmandu", TimeZone: "Asia/Kathmandu", Phone: "111", State: "active", Hours: hours},
		Services:      []discovery.MenuItem{{ID: serviceID, BusinessID: businessID, Name: "Haircut", Duration: 45, PriceMinor: 2500, Currency: "USD", State: "active"}},
		Professionals: []discovery.Professional{{ID: personID, Name: "Sam", State: "active", ServiceIDs: []string{serviceID}, Assignments: []discovery.Assignment{{LocationID: locationID, Hours: hours}}}},
	})
	srv := platform.New(nil, nil)
	httpapi.Register(srv.V1(), discovery.NewService(store))
	empty := httptest.NewRecorder()
	srv.Handler().ServeHTTP(empty, httptest.NewRequest(http.MethodGet, "/v1/search", nil))
	if empty.Code != http.StatusBadRequest || !strings.Contains(empty.Body.String(), "invalid_body") {
		t.Fatalf("empty %d %s", empty.Code, empty.Body.String())
	}
	found := httptest.NewRecorder()
	srv.Handler().ServeHTTP(found, httptest.NewRequest(http.MethodGet, "/v1/search?q=Haircut&city=Kathmandu", nil))
	if found.Code != http.StatusOK || strings.Contains(found.Body.String(), `"lines"`) {
		t.Fatalf("search %d %s", found.Code, found.Body.String())
	}
	var payload struct {
		Locations []map[string]string `json:"locations"`
	}
	if err := json.Unmarshal(found.Body.Bytes(), &payload); err != nil || len(payload.Locations) != 1 {
		t.Fatalf("payload %s %v", found.Body.String(), err)
	}
	profile := httptest.NewRecorder()
	srv.Handler().ServeHTTP(profile, httptest.NewRequest(http.MethodGet, "/v1/locations/"+locationID+"/profile", nil))
	if profile.Code != http.StatusOK || !strings.Contains(profile.Body.String(), "Sam") || !strings.Contains(profile.Body.String(), "Haircut") || strings.Contains(profile.Body.String(), "client_email") || strings.Contains(profile.Body.String(), `"lines"`) {
		t.Fatalf("profile %d %s", profile.Code, profile.Body.String())
	}
	missing := httptest.NewRecorder()
	srv.Handler().ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/v1/locations/55555555-5555-4555-8555-555555555555/profile", nil))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing %d", missing.Code)
	}
}
