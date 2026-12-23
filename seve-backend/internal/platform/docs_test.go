package platform

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDocs(t *testing.T) {
	srv := New(nil, nil)
	handler := srv.Handler()

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/docs", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("docs before mount: status %d", rec.Code)
	}

	const spec = "openapi: 3.0.3\ninfo:\n  title: Seve\n  version: \"1\"\npaths: {}\n"
	if err := srv.MountDocs([]byte(spec)); err != nil {
		t.Fatal(err)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/openapi.yaml", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("spec status %d", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Content-Type"), "yaml") {
		t.Fatalf("content type %q", rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(rec.Body.String(), "title: Seve") {
		t.Fatalf("spec body %s", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/docs", nil))
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/docs/" {
		t.Fatalf("redirect %d %q", rec.Code, rec.Header().Get("Location"))
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/docs/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("ui status %d", rec.Code)
	}
	page := rec.Body.String()
	if !strings.Contains(page, `id="swagger-ui"`) || !strings.Contains(page, "swagger-ui-bundle.js") {
		t.Fatalf("ui page %s", page)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/docs/swagger-ui-bundle.js", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "SwaggerUIBundle") {
		t.Fatalf("bundle status %d len %d", rec.Code, rec.Body.Len())
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/docs/swagger-ui.css", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), ".swagger-ui") {
		t.Fatalf("css status %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/docs/missing.js", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing asset status %d", rec.Code)
	}
}
