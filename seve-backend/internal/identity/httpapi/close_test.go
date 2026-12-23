package httpapi_test

import (
	"net/http"
	"testing"
)

func TestCloseAccountHTTP(t *testing.T) {
	handler := newAPI(t)
	created := do(handler, http.MethodPost, "/v1/accounts", "", map[string]any{
		"name": "Blair", "email": "blair@example.com", "password": "correct horse",
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("create %d %s", created.Code, created.Body.String())
	}
	var session struct {
		Token string `json:"token"`
	}
	if err := decode(created, &session); err != nil {
		t.Fatal(err)
	}
	closed := do(handler, http.MethodDelete, "/v1/account", session.Token, nil)
	if closed.Code != http.StatusNoContent {
		t.Fatalf("close %d %s", closed.Code, closed.Body.String())
	}
	again := do(handler, http.MethodGet, "/v1/session", session.Token, nil)
	assertCode(t, again, http.StatusUnauthorized, "unauthenticated")
}
