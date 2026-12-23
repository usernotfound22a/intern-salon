package httpapi_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestClientsHTTP(t *testing.T) {
	api := newSalonAPI(t, 0, true)
	start := time.Date(2026, 11, 16, 11, 0, 0, 0, api.zone)
	api.book(t, "client", start)
	if rec := call(api.handler, http.MethodGet, "/v1/clients", "client", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("client list %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(api.handler, http.MethodGet, "/v1/clients?q=blair", "owner", nil); rec.Code != http.StatusOK {
		t.Fatalf("owner list %d %s", rec.Code, rec.Body.String())
	}
}

func TestClientHistoryHTTPShowsLines(t *testing.T) {
	api := newSequenceAPI(t)
	start := time.Date(2026, 11, 16, 11, 0, 0, 0, api.zone)
	if rec := call(api.handler, http.MethodPost, "/v1/appointments", "client", map[string]any{
		"location_id": api.locationID, "service_ids": []string{api.haircutID, api.colorID}, "start": start.Format(time.RFC3339),
	}); rec.Code != http.StatusCreated {
		t.Fatalf("book %d %s", rec.Code, rec.Body.String())
	}
	detail := call(api.handler, http.MethodGet, "/v1/clients/"+api.clientID, "owner", nil)
	if detail.Code != http.StatusOK {
		t.Fatalf("client %d %s", detail.Code, detail.Body.String())
	}
	var payload struct {
		Appointments []struct {
			Duration int   `json:"duration_minutes"`
			Price    int64 `json:"price_minor"`
			Lines    []struct {
				Name  string `json:"service_name"`
				Start string `json:"start"`
				End   string `json:"end"`
			} `json:"lines"`
		} `json:"appointments"`
	}
	if err := json.Unmarshal(detail.Body.Bytes(), &payload); err != nil || len(payload.Appointments) != 1 {
		t.Fatalf("payload %s %v", detail.Body.String(), err)
	}
	visit := payload.Appointments[0]
	if visit.Duration != 135 || visit.Price != 10500 || len(visit.Lines) != 2 || visit.Lines[0].Name != "Haircut" || visit.Lines[1].Name != "Color" || visit.Lines[1].Start != visit.Lines[0].End {
		t.Fatalf("visit %+v", visit)
	}
}
