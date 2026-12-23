package httpapi

import "net/http"

func (h *handlers) close(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Close(r.Context(), bearer(r)); err != nil {
		writeUseErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
