package platform

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthRequestIDAndPanic(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	srv := New(log, []string{"http://localhost:3000"})
	srv.V1().HandleFunc("GET /panic", func(http.ResponseWriter, *http.Request) {
		panic("boom")
	})
	handler := srv.Handler()

	t.Run("health", func(t *testing.T) {
		logs.Reset()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d", rec.Code)
		}
		var body map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body["status"] != "ok" {
			t.Fatalf("body %#v", body)
		}
		id := rec.Header().Get("X-Request-ID")
		if id == "" {
			t.Fatal("missing generated request id")
		}
		assertLog(t, logs.String(), id, http.MethodGet, "/health", http.StatusOK)
	})

	t.Run("supplied request id", func(t *testing.T) {
		logs.Reset()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		req.Header.Set("X-Request-ID", "req-supplied")
		handler.ServeHTTP(rec, req)
		if rec.Header().Get("X-Request-ID") != "req-supplied" {
			t.Fatalf("echoed %q", rec.Header().Get("X-Request-ID"))
		}
		assertLog(t, logs.String(), "req-supplied", http.MethodGet, "/health", http.StatusOK)
	})

	t.Run("panic", func(t *testing.T) {
		logs.Reset()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/panic", nil)
		req.Header.Set("X-Request-ID", "req-panic")
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status %d", rec.Code)
		}
		var body map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body["code"] == "" || body["message"] == "" {
			t.Fatalf("body %#v", body)
		}
		line := logs.String()
		if !strings.Contains(line, "req-panic") {
			t.Fatalf("log missing request id: %s", line)
		}
	})
}

func assertLog(t *testing.T, raw, requestID, method, path string, status int) {
	t.Helper()
	var found bool
	for _, line := range strings.Split(raw, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatal(err)
		}
		if entry["request_id"] == requestID && entry["method"] == method && entry["path"] == path {
			found = true
			if int(entry["status"].(float64)) != status {
				t.Fatalf("status %v", entry["status"])
			}
			if _, ok := entry["duration"]; !ok {
				t.Fatal("missing duration")
			}
		}
	}
	if !found {
		t.Fatalf("log line not found in %s", raw)
	}
}
