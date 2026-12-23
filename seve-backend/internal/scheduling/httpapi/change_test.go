package httpapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestRescheduleAndCancelHTTP(t *testing.T) {
	api := newSalonAPI(t, 60, true)
	start := time.Date(2026, 11, 16, 11, 0, 0, 0, api.zone)
	first := api.book(t, "client", start)
	second := api.book(t, "owner", start.Add(2*time.Hour))
	moved := call(api.handler, http.MethodPost, "/v1/appointments/"+second+"/reschedule", "owner", map[string]any{
		"start": start.Format(time.RFC3339), "professional_id": api.personID,
	})
	expect(t, moved, http.StatusConflict, "time_taken")
	kept := call(api.handler, http.MethodGet, "/v1/appointments/"+second, "owner", nil)
	if kept.Code != http.StatusOK {
		t.Fatalf("unchanged %d", kept.Code)
	}
	mismatch := call(api.handler, http.MethodPost, "/v1/appointments/"+first+"/reschedule", "client", map[string]any{
		"start": start.Add(time.Hour).Format(time.RFC3339), "location_id": api.otherID,
	})
	expect(t, mismatch, http.StatusConflict, "location_mismatch")
	api.clock.At = start.Add(-30 * time.Minute)
	notice := call(api.handler, http.MethodPost, "/v1/appointments/"+first+"/reschedule", "client", map[string]any{
		"start": start.Add(3 * time.Hour).Format(time.RFC3339),
	})
	expect(t, notice, http.StatusConflict, "notice_passed")
	cancelled := call(api.handler, http.MethodPost, "/v1/appointments/"+first+"/cancel", "client", nil)
	if cancelled.Code != http.StatusOK {
		t.Fatalf("cancel %d %s", cancelled.Code, cancelled.Body.String())
	}
	again := call(api.handler, http.MethodPost, "/v1/appointments/"+first+"/cancel", "client", nil)
	expect(t, again, http.StatusConflict, "status_final")
}

func TestRescheduleKeepsOriginalLines(t *testing.T) {
	api := newSequenceAPI(t)
	start := time.Date(2026, 11, 16, 10, 0, 0, 0, api.zone)
	created := call(api.handler, http.MethodPost, "/v1/appointments", "client", map[string]any{
		"location_id": api.locationID, "service_ids": []string{api.haircutID, api.colorID}, "professional_id": api.joID, "start": start.Format(time.RFC3339),
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("book %d %s", created.Code, created.Body.String())
	}
	var payload struct {
		Appointment struct {
			ID string `json:"id"`
		} `json:"appointment"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	moved := call(api.handler, http.MethodPost, "/v1/appointments/"+payload.Appointment.ID+"/reschedule", "client", map[string]any{
		"start": start.Add(3 * time.Hour).Format(time.RFC3339), "service_ids": []string{"not-a-uuid"},
	})
	if moved.Code != http.StatusOK || !strings.Contains(moved.Body.String(), "Haircut") || !strings.Contains(moved.Body.String(), "Color") {
		t.Fatalf("move %d %s", moved.Code, moved.Body.String())
	}
	if len(api.repo.Mail) < 2 || api.repo.Mail[1].Subject != "Visit moved" || !strings.Contains(api.repo.Mail[1].Body, "Service: Haircut") || !strings.Contains(api.repo.Mail[1].Body, "Service: Color") {
		t.Fatalf("move mail %+v", api.repo.Mail)
	}
	refused := call(api.handler, http.MethodPost, "/v1/appointments/"+payload.Appointment.ID+"/reschedule", "owner", map[string]any{
		"start": start.Format(time.RFC3339), "professional_id": api.samID,
	})
	expect(t, refused, http.StatusConflict, "professional_unavailable")
	cancelled := call(api.handler, http.MethodPost, "/v1/appointments/"+payload.Appointment.ID+"/cancel", "client", nil)
	if cancelled.Code != http.StatusOK {
		t.Fatalf("cancel %d %s", cancelled.Code, cancelled.Body.String())
	}
	last := api.repo.Mail[len(api.repo.Mail)-1]
	if last.Subject != "Visit cancelled" || !strings.Contains(last.Body, "Service: Haircut") || !strings.Contains(last.Body, "Service: Color") {
		t.Fatalf("cancel mail %+v", last)
	}
}

func TestLostMoveHTTP(t *testing.T) {
	api := newSalonAPI(t, 0, true)
	start := time.Date(2026, 11, 16, 9, 0, 0, 0, api.zone)
	held := api.book(t, "other", start)
	original := api.book(t, "client", start.Add(2*time.Hour))
	moved := call(api.handler, http.MethodPost, "/v1/appointments/"+original+"/reschedule", "client", map[string]any{
		"start": start.Format(time.RFC3339), "professional_id": api.personID,
	})
	expectMessage(t, moved, http.StatusConflict, "time_taken", timeTakenMessage)
	kept := call(api.handler, http.MethodGet, "/v1/appointments/"+original, "client", nil)
	if !strings.Contains(kept.Body.String(), start.Add(2*time.Hour).Format(time.RFC3339)) {
		t.Fatalf("original %s", kept.Body.String())
	}
	created := call(api.handler, http.MethodPost, "/v1/waits", "client", map[string]any{
		"location_id": api.locationID, "service_id": api.serviceID, "professional_id": api.personID, "start": start.Format(time.RFC3339),
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("wait %d %s", created.Code, created.Body.String())
	}
	if call(api.handler, http.MethodGet, "/v1/appointments/"+original, "client", nil).Code != http.StatusOK {
		t.Fatal("wait created a second visit")
	}
	if call(api.handler, http.MethodPost, "/v1/appointments/"+held+"/cancel", "other", nil).Code != http.StatusOK {
		t.Fatal("cancel")
	}
	if countOpening(api) != 1 || !strings.Contains(call(api.handler, http.MethodGet, "/v1/appointments/"+original, "client", nil).Body.String(), start.Add(2*time.Hour).Format(time.RFC3339)) {
		t.Fatal("opening moved the original visit")
	}
	refused := newSalonAPI(t, 1440, true)
	visit := refused.book(t, "client", start.Add(2*time.Hour))
	notice := call(refused.handler, http.MethodPost, "/v1/appointments/"+visit+"/reschedule", "client", map[string]any{
		"start": start.Add(3 * time.Hour).Format(time.RFC3339),
	})
	expect(t, notice, http.StatusConflict, "notice_passed")
	hours := call(api.handler, http.MethodPost, "/v1/appointments/"+original+"/reschedule", "client", map[string]any{
		"start": time.Date(2026, 11, 16, 16, 30, 0, 0, api.zone).Format(time.RFC3339),
	})
	expect(t, hours, http.StatusConflict, "professional_unavailable")
	unknown := call(api.handler, http.MethodPost, "/v1/appointments/"+original+"/reschedule", "owner", map[string]any{
		"start": start.Add(4 * time.Hour).Format(time.RFC3339), "professional_id": "22222222-2222-4222-8222-222222222222",
	})
	expect(t, unknown, http.StatusConflict, "professional_unavailable")
	if strings.Contains(call(api.handler, http.MethodGet, "/v1/waits", "client", nil).Body.String(), "22222222") {
		t.Fatal("refused move saved a wait")
	}
	ownerVisit := api.book(t, "owner", start.Add(5*time.Hour))
	blocked := call(api.handler, http.MethodPost, "/v1/appointments/"+ownerVisit+"/reschedule", "owner", map[string]any{
		"start": start.Add(2 * time.Hour).Format(time.RFC3339), "professional_id": api.personID,
	})
	expectMessage(t, blocked, http.StatusConflict, "time_taken", timeTakenMessage)
	ownerWait := call(api.handler, http.MethodPost, "/v1/waits", "owner", map[string]any{
		"location_id": api.locationID, "service_id": api.serviceID, "professional_id": api.personID,
		"start": start.Add(2 * time.Hour).Format(time.RFC3339), "client_id": "33333333-3333-4333-8333-333333333333",
	})
	if ownerWait.Code != http.StatusCreated {
		t.Fatalf("owner wait %d %s", ownerWait.Code, ownerWait.Body.String())
	}
	if strings.Contains(call(api.handler, http.MethodGet, "/v1/waits", "client", nil).Body.String(), decodeWait(t, ownerWait.Body.Bytes()).ID) {
		t.Fatal("owner wait was stored for the visit client")
	}
	if !strings.Contains(call(api.handler, http.MethodGet, "/v1/waits", "owner", nil).Body.String(), decodeWait(t, ownerWait.Body.Bytes()).ID) {
		t.Fatal("owner wait was not stored for the owner")
	}
}
