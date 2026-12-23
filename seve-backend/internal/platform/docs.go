package platform

import (
	"embed"
	"fmt"
	"io/fs"
	"net/http"
)

//go:embed swaggerui
var swaggerUI embed.FS

// MountDocs serves the OpenAPI document at /openapi.yaml and Swagger UI at /docs/.
func (s *Server) MountDocs(spec []byte) error {
	if len(spec) == 0 {
		return fmt.Errorf("docs: empty openapi spec")
	}
	ui, err := fs.Sub(swaggerUI, "swaggerui")
	if err != nil {
		return fmt.Errorf("docs: %w", err)
	}
	s.root.HandleFunc("GET /openapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(spec)
	})
	s.root.HandleFunc("GET /docs", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/docs/", http.StatusFound)
	})
	s.root.Handle("GET /docs/", http.StripPrefix("/docs/", http.FileServer(http.FS(ui))))
	return nil
}
