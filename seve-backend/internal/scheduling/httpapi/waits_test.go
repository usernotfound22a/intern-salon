package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	timeTakenMessage     = "That time was just taken. Choose another, or ask to be notified if it frees up."
	timeOpenMessage      = "That time is open. Confirm it to keep it."
	alreadyBookedMessage = "That time is on a visit you already have."
	waitLimitMessage     = "You already have 10 waits."
)

func TestWaitHTTP(t *testing.T) {
	api := newSalonAPI(t, 0, true)
	start := time.Date(2026, 11, 16, 9, 0, 0, 0, api.zone)
	body := map[string]any{"location_id": api.locationID, "service_id": api.serviceID, "professional_id": api.personID, "start": start.Format(time.RFC3339)}
	first := api.book(t, "client", start)
	taken := call(api.handler, http.MethodPost, "/v1/appointments", "other", body)
	expectMessage(t, taken, http.StatusConflict, "time_taken", timeTakenMessage)
	if strings.Contains(taken.Body.String(), "wait") {
		t.Fatalf("taken body %s", taken.Body.String())
	}
	mails := len(api.repo.Mail)
	created := call(api.handler, http.MethodPost, "/v1/waits", "other", body)
	if created.Code != http.StatusCreated {
		t.Fatalf("create %d %s", created.Code, created.Body.String())
	}
	wait := decodeWait(t, created.Body.Bytes())
	if wait.Reserved || wait.AnyProfessional || wait.ProfessionalID != api.personID || wait.ProfessionalName != "Sam" || wait.LocationName != "Main" {
		t.Fatalf("wait %+v", wait)
	}
	if len(wait.Services) != 1 || wait.Services[0].Name != "Haircut" || wait.Services[0].Duration != 45 || wait.Services[0].Price != 2500 || wait.Services[0].Position != 1 {
		t.Fatalf("services %+v", wait.Services)
	}
	if wait.Start != start.Format(time.RFC3339) || wait.End != start.Add(45*time.Minute).Format(time.RFC3339) {
		t.Fatalf("range %s %s", wait.Start, wait.End)
	}
	if len(api.repo.Mail) != mails {
		t.Fatal("joining queued mail")
	}
	for _, mail := range api.repo.Mail {
		if mail.To == "ada@example.com" || mail.To == "sam@example.com" || mail.Subject == "A time you asked for is open" {
			t.Fatalf("mail %+v", mail)
		}
	}
	again := call(api.handler, http.MethodPost, "/v1/waits", "other", body)
	if again.Code != http.StatusOK || decodeWait(t, again.Body.Bytes()).ID != wait.ID {
		t.Fatalf("duplicate %d %s", again.Code, again.Body.String())
	}
	schedule := call(api.handler, http.MethodGet, "/v1/schedule?date=2026-11-16", "owner", nil)
	if schedule.Code != http.StatusOK || strings.Contains(schedule.Body.String(), wait.ID) || !strings.Contains(schedule.Body.String(), first) {
		t.Fatalf("schedule %s", schedule.Body.String())
	}
	open := call(api.handler, http.MethodPost, "/v1/waits", "other", map[string]any{
		"location_id": api.locationID, "service_id": api.serviceID, "professional_id": api.personID, "start": start.Add(2 * time.Hour).Format(time.RFC3339),
	})
	expectMessage(t, open, http.StatusConflict, "time_open", timeOpenMessage)
	own := call(api.handler, http.MethodPost, "/v1/waits", "client", body)
	expectMessage(t, own, http.StatusConflict, "already_booked", alreadyBookedMessage)
	anyBody := map[string]any{"location_id": api.locationID, "service_id": api.serviceID, "start": start.Format(time.RFC3339)}
	anyWait := call(api.handler, http.MethodPost, "/v1/waits", "pro", anyBody)
	if anyWait.Code != http.StatusCreated || strings.Contains(anyWait.Body.String(), `"professional_id"`) || strings.Contains(anyWait.Body.String(), `"professional_name"`) || !strings.Contains(anyWait.Body.String(), `"any_professional":true`) {
		t.Fatalf("any %d %s", anyWait.Code, anyWait.Body.String())
	}
	ignored := call(api.handler, http.MethodPost, "/v1/waits", "owner", map[string]any{
		"location_id": api.locationID, "service_id": api.serviceID, "service_ids": []string{"not-a-uuid"}, "professional_id": api.personID, "start": start.Add(3 * time.Hour).Format(time.RFC3339), "client_id": "ignored",
	})
	if ignored.Code != http.StatusConflict {
		t.Fatalf("service_id %d %s", ignored.Code, ignored.Body.String())
	}
	expect(t, call(api.handler, http.MethodPost, "/v1/waits", "other", map[string]any{}), http.StatusBadRequest, "invalid_body")
	expect(t, call(api.handler, http.MethodPost, "/v1/waits", "other", nil), http.StatusBadRequest, "invalid_body")
	expect(t, call(api.handler, http.MethodPost, "/v1/waits", "other", map[string]any{
		"location_id": "11111111-1111-4111-8111-111111111111", "service_id": api.serviceID, "start": start.Format(time.RFC3339),
	}), http.StatusNotFound, "not_found")
	expect(t, call(api.handler, http.MethodPost, "/v1/waits", "other", map[string]any{
		"location_id": api.locationID, "service_id": api.foreignID, "start": start.Format(time.RFC3339),
	}), http.StatusNotFound, "not_found")
	expect(t, call(api.handler, http.MethodPost, "/v1/waits", "", body), http.StatusUnauthorized, "unauthenticated")
	listed := call(api.handler, http.MethodGet, "/v1/waits", "other", nil)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), wait.ID) || strings.Contains(listed.Body.String(), decodeWait(t, anyWait.Body.Bytes()).ID) {
		t.Fatalf("list %s", listed.Body.String())
	}
	if strings.Contains(call(api.handler, http.MethodGet, "/v1/waits", "client", nil).Body.String(), wait.ID) {
		t.Fatal("another client saw the wait")
	}
	gone := call(api.handler, http.MethodDelete, "/v1/waits/"+wait.ID, "other", nil)
	if gone.Code != http.StatusNoContent || gone.Body.Len() != 0 {
		t.Fatalf("delete %d %q", gone.Code, gone.Body.String())
	}
	expect(t, call(api.handler, http.MethodDelete, "/v1/waits/"+wait.ID, "other", nil), http.StatusNotFound, "not_found")
	expect(t, call(api.handler, http.MethodDelete, "/v1/waits/"+decodeWait(t, anyWait.Body.Bytes()).ID, "client", nil), http.StatusNotFound, "not_found")
	expect(t, call(api.handler, http.MethodDelete, "/v1/waits/not-an-id", "other", nil), http.StatusNotFound, "not_found")
	expect(t, call(api.handler, http.MethodGet, "/v1/waits", "", nil), http.StatusUnauthorized, "unauthenticated")
	kept := call(api.handler, http.MethodGet, "/v1/appointments/"+first, "client", nil)
	if kept.Code != http.StatusOK || !strings.Contains(kept.Body.String(), api.personID) || !strings.Contains(kept.Body.String(), start.Format(time.RFC3339)) {
		t.Fatalf("visit %s", kept.Body.String())
	}
}

func TestWaitLimitAndExpiryHTTP(t *testing.T) {
	api := newSalonAPI(t, 0, true)
	start := time.Date(2026, 11, 16, 9, 0, 0, 0, api.zone)
	for i := 0; i < 10; i++ {
		at := start.Add(time.Duration(i*45) * time.Minute)
		api.book(t, "client", at)
		rec := call(api.handler, http.MethodPost, "/v1/waits", "other", map[string]any{
			"location_id": api.locationID, "service_id": api.serviceID, "professional_id": api.personID, "start": at.Format(time.RFC3339),
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("wait %d %d %s", i, rec.Code, rec.Body.String())
		}
	}
	later := start.AddDate(0, 0, 7)
	api.book(t, "client", later)
	limited := call(api.handler, http.MethodPost, "/v1/waits", "other", map[string]any{
		"location_id": api.locationID, "service_id": api.serviceID, "professional_id": api.personID, "start": later.Format(time.RFC3339),
	})
	expectMessage(t, limited, http.StatusConflict, "wait_limit", waitLimitMessage)
	api.clock.At = start
	listed := call(api.handler, http.MethodGet, "/v1/waits", "other", nil)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), start.Format(time.RFC3339)) {
		t.Fatalf("equal clock %s", listed.Body.String())
	}
	api.clock.At = start.Add(time.Minute)
	expired := call(api.handler, http.MethodGet, "/v1/waits", "other", nil)
	if expired.Code != http.StatusOK || strings.Contains(expired.Body.String(), start.Format(time.RFC3339)) || !strings.Contains(expired.Body.String(), start.Add(45*time.Minute).Format(time.RFC3339)) {
		t.Fatalf("expired %s", expired.Body.String())
	}
}

func TestOpeningSurvivesLeaveHTTP(t *testing.T) {
	api := newSalonAPI(t, 0, true)
	start := time.Date(2026, 11, 16, 9, 0, 0, 0, api.zone)
	booked := api.book(t, "client", start)
	created := call(api.handler, http.MethodPost, "/v1/waits", "other", map[string]any{
		"location_id": api.locationID, "service_id": api.serviceID, "professional_id": api.personID, "start": start.Format(time.RFC3339),
	})
	wait := decodeWait(t, created.Body.Bytes())
	cancelled := call(api.handler, http.MethodPost, "/v1/appointments/"+booked+"/cancel", "client", nil)
	if cancelled.Code != http.StatusOK {
		t.Fatalf("cancel %d %s", cancelled.Code, cancelled.Body.String())
	}
	if countOpening(api) != 1 {
		t.Fatalf("mails %+v", api.repo.Mail)
	}
	if call(api.handler, http.MethodDelete, "/v1/waits/"+wait.ID, "other", nil).Code != http.StatusNoContent {
		t.Fatal("leave")
	}
	if countOpening(api) != 1 {
		t.Fatal("leave removed the queued opening")
	}
	next := api.book(t, "client", start.Add(3*time.Hour))
	if call(api.handler, http.MethodPost, "/v1/appointments/"+next+"/cancel", "client", nil).Code != http.StatusOK {
		t.Fatal("later cancel")
	}
	if countOpening(api) != 1 {
		t.Fatal("left client was mailed again")
	}
}

type waitPayload struct {
	ID               string `json:"id"`
	LocationName     string `json:"location_name"`
	ProfessionalID   string `json:"professional_id"`
	ProfessionalName string `json:"professional_name"`
	AnyProfessional  bool   `json:"any_professional"`
	Start            string `json:"start"`
	End              string `json:"end"`
	Reserved         bool   `json:"reserved"`
	Services         []struct {
		Position int    `json:"position"`
		Name     string `json:"service_name"`
		Duration int    `json:"duration_minutes"`
		Price    int64  `json:"price_minor"`
	} `json:"services"`
}

func decodeWait(t *testing.T, body []byte) waitPayload {
	t.Helper()
	var payload struct {
		Wait waitPayload `json:"wait"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatal(err)
	}
	return payload.Wait
}

func expectMessage(t *testing.T, rec *httptest.ResponseRecorder, status int, code, message string) {
	t.Helper()
	expect(t, rec, status, code)
	var payload struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil || payload.Message != message {
		t.Fatalf("message %s", rec.Body.String())
	}
}

func countOpening(api salonAPI) int {
	n := 0
	for _, mail := range api.repo.Mail {
		if mail.Subject == "A time you asked for is open" {
			n++
		}
	}
	return n
}
