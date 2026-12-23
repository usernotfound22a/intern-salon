package httpapi_test

import (
	"net/http"
	"net/url"
	"testing"
	"time"
)

func TestBlocksHTTP(t *testing.T) {
	api := newSalonAPI(t, 0, true)
	start := time.Date(2026, 11, 16, 11, 0, 0, 0, api.zone)
	id := api.book(t, "client", start)
	refused := call(api.handler, http.MethodPost, "/v1/time-blocks", "pro", map[string]any{
		"kind": "professional", "professional_id": "55555555-5555-4555-8555-555555555555",
		"start": start.Add(3 * time.Hour).Format(time.RFC3339), "end": start.Add(4 * time.Hour).Format(time.RFC3339),
	})
	expect(t, refused, http.StatusNotFound, "not_found")
	kept := call(api.handler, http.MethodGet, "/v1/appointments/"+id, "owner", nil)
	if kept.Code != http.StatusOK {
		t.Fatalf("visit changed %d", kept.Code)
	}
	created := call(api.handler, http.MethodPost, "/v1/time-blocks", "pro", map[string]any{
		"kind": "professional", "professional_id": api.personID,
		"start": start.Add(3 * time.Hour).Format(time.RFC3339), "end": start.Add(4 * time.Hour).Format(time.RFC3339),
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("block %d %s", created.Code, created.Body.String())
	}
	query := url.Values{}
	query.Set("from", start.Format(time.RFC3339))
	query.Set("to", start.Add(6*time.Hour).Format(time.RFC3339))
	listed := call(api.handler, http.MethodGet, "/v1/time-blocks?"+query.Encode(), "pro", nil)
	if listed.Code != http.StatusOK {
		t.Fatalf("list %d %s", listed.Code, listed.Body.String())
	}
}
