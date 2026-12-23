package httpapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestScheduleHTTP(t *testing.T) {
	api := newSalonAPI(t, 0, true)
	start := time.Date(2026, 11, 16, 11, 0, 0, 0, api.zone)
	id := api.book(t, "client", start)
	day := call(api.handler, http.MethodGet, "/v1/schedule?date=2026-11-16", "owner", nil)
	if day.Code != http.StatusOK {
		t.Fatalf("schedule %d %s", day.Code, day.Body.String())
	}
	early := call(api.handler, http.MethodPost, "/v1/appointments/"+id+"/complete", "owner", nil)
	expect(t, early, http.StatusConflict, "not_started")
	hidden := call(api.handler, http.MethodPost, "/v1/appointments/"+id+"/no-show", "other", nil)
	expect(t, hidden, http.StatusNotFound, "not_found")
	api.clock.At = start
	done := call(api.handler, http.MethodPost, "/v1/appointments/"+id+"/complete", "pro", nil)
	if done.Code != http.StatusOK || !strings.Contains(done.Body.String(), `"status":"completed"`) {
		t.Fatalf("complete %d %s", done.Code, done.Body.String())
	}
	missedID := api.book(t, "client", start.Add(2*time.Hour))
	api.clock.At = start.Add(2 * time.Hour)
	missed := call(api.handler, http.MethodPost, "/v1/appointments/"+missedID+"/no-show", "owner", nil)
	if missed.Code != http.StatusOK || !strings.Contains(missed.Body.String(), `"status":"no-show"`) {
		t.Fatalf("no-show %d %s", missed.Code, missed.Body.String())
	}
}

func TestScheduleHTTPShowsOneSequence(t *testing.T) {
	api := newSequenceAPI(t)
	start := time.Date(2026, 11, 16, 11, 0, 0, 0, api.zone)
	created := call(api.handler, http.MethodPost, "/v1/appointments", "client", map[string]any{
		"location_id": api.locationID, "service_ids": []string{api.haircutID, api.colorID}, "start": start.Format(time.RFC3339),
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("book %d %s", created.Code, created.Body.String())
	}

	day := call(api.handler, http.MethodGet, "/v1/schedule?date=2026-11-16", "owner", nil)
	if day.Code != http.StatusOK {
		t.Fatalf("schedule %d %s", day.Code, day.Body.String())
	}
	var payload struct {
		Visits []struct {
			Lines []struct {
				Name string `json:"service_name"`
			} `json:"lines"`
		} `json:"visits"`
	}
	if err := json.Unmarshal(day.Body.Bytes(), &payload); err != nil || len(payload.Visits) != 1 || len(payload.Visits[0].Lines) != 2 || payload.Visits[0].Lines[1].Name != "Color" {
		t.Fatalf("day %+v %v", payload, err)
	}
}

func TestOwnerScheduleFiltersByProfessional(t *testing.T) {
	api := newSequenceAPI(t)
	start := time.Date(2026, 11, 16, 11, 0, 0, 0, api.zone)
	for _, professionalID := range []string{api.joID, api.samID} {
		created := call(api.handler, http.MethodPost, "/v1/appointments", "client", map[string]any{
			"location_id": api.locationID, "service_id": api.haircutID,
			"professional_id": professionalID, "start": start.Format(time.RFC3339),
		})
		if created.Code != http.StatusCreated {
			t.Fatalf("create for %s: %d %s", professionalID, created.Code, created.Body.String())
		}
	}
	filtered := call(api.handler, http.MethodGet,
		"/v1/schedule?date=2026-11-16&professional_id="+api.joID, "owner", nil)
	if filtered.Code != http.StatusOK {
		t.Fatalf("schedule %d %s", filtered.Code, filtered.Body.String())
	}
	var payload struct {
		Visits []struct {
			ProfessionalID string `json:"professional_id"`
		} `json:"visits"`
	}
	if err := json.Unmarshal(filtered.Body.Bytes(), &payload); err != nil || len(payload.Visits) != 1 || payload.Visits[0].ProfessionalID != api.joID {
		t.Fatalf("filtered schedule %+v, err %v", payload, err)
	}
}

func TestScheduleRejectsInvalidProfessionalFilter(t *testing.T) {
	api := newSalonAPI(t, 0, true)
	rec := call(api.handler, http.MethodGet, "/v1/schedule?date=2026-11-16&professional_id=invalid", "owner", nil)
	expect(t, rec, http.StatusBadRequest, "invalid_body")
}
