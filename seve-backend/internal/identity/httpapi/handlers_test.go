package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"seve/internal/identity"
	"seve/internal/identity/httpapi"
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

type noopEnder struct{}

func (noopEnder) EndWaits(context.Context, platform.AccountID) error { return nil }

func newAPI(t *testing.T) http.Handler {
	t.Helper()
	repo := identity.NewMemRepository()
	svc := identity.NewService(repo, platform.SystemClock{}, &seqGen{}, repo, time.Hour, time.Hour, noopEnder{})
	srv := platform.New(nil, nil)
	httpapi.Register(srv.V1(), svc)
	return srv.Handler()
}

func TestIdentityHTTP(t *testing.T) {
	handler := newAPI(t)
	body := map[string]any{"name": "Ada", "email": "ada@example.com", "password": "correct horse"}
	rec := do(handler, http.MethodPost, "/v1/accounts", "", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	again := do(handler, http.MethodPost, "/v1/accounts", "", body)
	assertCode(t, again, http.StatusConflict, "email_taken")

	bad := do(handler, http.MethodPost, "/v1/sessions", "", map[string]any{"email": "ada@example.com", "password": "wrong password"})
	assertCode(t, bad, http.StatusUnauthorized, "invalid_credentials")

	signed := do(handler, http.MethodPost, "/v1/sessions", "", map[string]any{"email": "ada@example.com", "password": "correct horse"})
	if signed.Code != http.StatusCreated {
		t.Fatalf("sign in %d %s", signed.Code, signed.Body.String())
	}
	var session struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(signed.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	current := do(handler, http.MethodGet, "/v1/session", session.Token, nil)
	if current.Code != http.StatusOK {
		t.Fatalf("current %d", current.Code)
	}
	missing := do(handler, http.MethodGet, "/v1/session", "", nil)
	assertCode(t, missing, http.StatusUnauthorized, "unauthenticated")

	patched := do(handler, http.MethodPatch, "/v1/account", session.Token, map[string]any{"name": "Ada Owner"})
	if patched.Code != http.StatusOK {
		t.Fatalf("patch %d %s", patched.Code, patched.Body.String())
	}
	reset := do(handler, http.MethodPost, "/v1/password-resets", "", map[string]any{"email": "missing@example.com"})
	if reset.Code != http.StatusAccepted {
		t.Fatalf("reset %d", reset.Code)
	}
	known := do(handler, http.MethodPost, "/v1/password-resets", "", map[string]any{"email": "ada@example.com"})
	if known.Code != http.StatusAccepted {
		t.Fatalf("known reset %d", known.Code)
	}
	confirm := do(handler, http.MethodPost, "/v1/password-resets/confirm", "", map[string]any{"token": "nope", "password": "correct horse"})
	assertCode(t, confirm, http.StatusBadRequest, "reset_invalid")

	out := do(handler, http.MethodDelete, "/v1/session", session.Token, nil)
	if out.Code != http.StatusNoContent {
		t.Fatalf("sign out %d", out.Code)
	}
	after := do(handler, http.MethodGet, "/v1/session", session.Token, nil)
	assertCode(t, after, http.StatusUnauthorized, "unauthenticated")

	_ = created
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

func decode(rec *httptest.ResponseRecorder, dest any) error {
	return json.Unmarshal(rec.Body.Bytes(), dest)
}

func assertCode(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Code != code || payload.Message == "" {
		t.Fatalf("payload %#v", payload)
	}
}
