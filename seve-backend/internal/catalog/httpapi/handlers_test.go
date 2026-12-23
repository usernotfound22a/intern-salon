package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"seve/internal/catalog"
	"seve/internal/catalog/httpapi"
	"seve/internal/platform"
)

type seqGen struct{ n byte }

func (g *seqGen) New() ([16]byte, error) {
	g.n++
	var b [16]byte
	b[15] = g.n
	b[6] = 0x40
	b[8] = 0x80
	return b, nil
}

type tokenAuth struct {
	byToken map[string]catalog.Actor
}

func (a tokenAuth) Current(_ context.Context, token string) (catalog.Actor, error) {
	actor, ok := a.byToken[token]
	if !ok || token == "" {
		return catalog.Actor{}, catalog.ErrUnauthenticated
	}
	return actor, nil
}

func TestCatalogHTTP(t *testing.T) {
	repo := catalog.NewMemRepository()
	svc := catalog.NewService(repo, &seqGen{})
	owner := platform.AccountID{15: 1}
	other := platform.AccountID{15: 2}
	auth := tokenAuth{byToken: map[string]catalog.Actor{
		"owner": {AccountID: owner},
		"other": {AccountID: other},
	}}
	srv := platform.New(nil, nil)
	httpapi.Register(srv.V1(), svc, auth)
	handler := srv.Handler()

	missing := do(handler, http.MethodGet, "/v1/business", "", nil)
	assertCode(t, missing, http.StatusUnauthorized, "unauthenticated")

	created := do(handler, http.MethodPost, "/v1/business", "owner", map[string]any{
		"name": "North", "contact_email": "hello@north.example", "currency": "USD",
		"location": map[string]any{
			"name": "Main", "address": "1 High Street", "city": "Kathmandu",
			"time_zone": "Asia/Kathmandu", "phone": "+977",
			"hours": []map[string]string{{"weekday": "monday", "opens": "09:00", "closes": "17:00"}},
		},
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("create %d %s", created.Code, created.Body.String())
	}
	var payload struct {
		Locations []struct {
			ID string `json:"id"`
		} `json:"locations"`
	}
	mustDecode(t, created, &payload)
	locationID := payload.Locations[0].ID

	again := do(handler, http.MethodPost, "/v1/business", "owner", map[string]any{
		"name": "Other", "contact_email": "a@b.c", "currency": "USD",
		"location": map[string]any{"name": "X", "address": "a", "city": "b", "time_zone": "UTC", "phone": "1", "hours": []any{}},
	})
	assertCode(t, again, http.StatusConflict, "business_exists")

	currency := do(handler, http.MethodPatch, "/v1/business", "owner", map[string]any{"currency": "EUR"})
	assertCode(t, currency, http.StatusBadRequest, "currency_fixed")

	if rec := do(handler, http.MethodGet, "/v1/business", "owner", nil); rec.Code != http.StatusOK {
		t.Fatalf("get business %d", rec.Code)
	}
	if rec := do(handler, http.MethodGet, "/v1/locations", "owner", nil); rec.Code != http.StatusOK {
		t.Fatalf("list locations %d", rec.Code)
	}
	if rec := do(handler, http.MethodGet, "/v1/locations/"+locationID, "other", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("other owner location %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(handler, http.MethodGet, "/v1/locations/"+locationID, "owner", nil); rec.Code != http.StatusOK {
		t.Fatalf("get location %d %s", rec.Code, rec.Body.String())
	}
	patched := do(handler, http.MethodPatch, "/v1/locations/"+locationID, "owner", map[string]any{
		"name": "Main", "address": "1 High Street", "city": "Kathmandu",
		"time_zone": "Asia/Kathmandu", "phone": "+977", "state": "active",
		"hours": []map[string]string{{"weekday": "monday", "opens": "09:00", "closes": "17:00"}},
	})
	if patched.Code != http.StatusOK {
		t.Fatalf("patch location %d %s", patched.Code, patched.Body.String())
	}
	service := do(handler, http.MethodPost, "/v1/services", "owner", map[string]any{"name": "Haircut", "duration_minutes": 45, "price_minor": 2500})
	if service.Code != http.StatusCreated {
		t.Fatalf("service %d %s", service.Code, service.Body.String())
	}
	var serviceBody struct {
		Service struct {
			ID string `json:"id"`
		} `json:"service"`
	}
	mustDecode(t, service, &serviceBody)
	if rec := do(handler, http.MethodGet, "/v1/services", "owner", nil); rec.Code != http.StatusOK {
		t.Fatal(rec.Code)
	}
	if rec := do(handler, http.MethodGet, "/v1/services/"+serviceBody.Service.ID, "owner", nil); rec.Code != http.StatusOK {
		t.Fatal(rec.Code)
	}
	if rec := do(handler, http.MethodPatch, "/v1/services/"+serviceBody.Service.ID, "owner", map[string]any{
		"name": "Haircut", "duration_minutes": 45, "price_minor": 2500, "state": "active",
	}); rec.Code != http.StatusOK {
		t.Fatalf("patch service %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(handler, http.MethodGet, "/v1/services/"+serviceBody.Service.ID, "other", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("other service %d", rec.Code)
	}
	professional := do(handler, http.MethodPost, "/v1/professionals", "owner", map[string]any{
		"name": "Sam", "service_ids": []string{serviceBody.Service.ID},
		"assignments": []map[string]any{{
			"location_id": locationID,
			"hours":       []map[string]string{{"weekday": "monday", "opens": "09:00", "closes": "17:00"}},
		}},
	})
	if professional.Code != http.StatusCreated {
		t.Fatalf("professional %d %s", professional.Code, professional.Body.String())
	}
	var proBody struct {
		Professional struct {
			ID string `json:"id"`
		} `json:"professional"`
	}
	mustDecode(t, professional, &proBody)
	if rec := do(handler, http.MethodGet, "/v1/professionals", "owner", nil); rec.Code != http.StatusOK {
		t.Fatal(rec.Code)
	}
	if rec := do(handler, http.MethodGet, "/v1/professionals/"+proBody.Professional.ID, "owner", nil); rec.Code != http.StatusOK {
		t.Fatal(rec.Code)
	}
	if rec := do(handler, http.MethodPatch, "/v1/professionals/"+proBody.Professional.ID, "owner", map[string]any{
		"name": "Sam", "state": "active", "service_ids": []string{serviceBody.Service.ID},
		"assignments": []map[string]any{{
			"location_id": locationID,
			"hours":       []map[string]string{{"weekday": "monday", "opens": "09:00", "closes": "17:00"}},
		}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("patch professional %d %s", rec.Code, rec.Body.String())
	}
	extra := do(handler, http.MethodPost, "/v1/locations", "owner", map[string]any{
		"name": "East", "address": "2", "city": "Lalitpur", "time_zone": "Asia/Kathmandu", "phone": "2",
		"hours": []map[string]string{{"weekday": "tuesday", "opens": "10:00", "closes": "16:00"}},
	})
	if extra.Code != http.StatusCreated {
		t.Fatalf("second location %d %s", extra.Code, extra.Body.String())
	}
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

func mustDecode(t *testing.T, rec *httptest.ResponseRecorder, dest any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), dest); err != nil {
		t.Fatal(err)
	}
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
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Code != code || payload.Message == "" {
		t.Fatalf("payload %#v", payload)
	}
}
