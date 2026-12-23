package httpapi

import (
	"net/http"

	"seve/internal/platform"
)

func (h *handlers) schedule(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	date := r.URL.Query().Get("date")
	if date == "" {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
		return
	}
	var locationID *platform.LocationID
	if raw := r.URL.Query().Get("location_id"); raw != "" {
		id, err := platform.ParseLocationID(raw)
		if err != nil {
			platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
			return
		}
		locationID = &id
	}
	var professionalID *platform.ProfessionalID
	if raw := r.URL.Query().Get("professional_id"); raw != "" {
		id, err := platform.ParseProfessionalID(raw)
		if err != nil {
			platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
			return
		}
		professionalID = &id
	}
	rows, err := h.svc.Schedule(r.Context(), actor, date, locationID, professionalID)
	if err != nil {
		writeErr(w, err)
		return
	}
	body := make([]appointmentJSON, len(rows))
	for i, rec := range rows {
		body[i] = fromRecord(rec)
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"date": date, "visits": body})
}

func (h *handlers) complete(w http.ResponseWriter, r *http.Request) {
	h.finish(w, r, true)
}

func (h *handlers) noShow(w http.ResponseWriter, r *http.Request) {
	h.finish(w, r, false)
}

func (h *handlers) finish(w http.ResponseWriter, r *http.Request, complete bool) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := platform.ParseAppointmentID(r.PathValue("appointmentID"))
	if err != nil {
		platform.WriteError(w, http.StatusNotFound, "not_found", "That could not be found.")
		return
	}
	var recErr error
	var recBody appointmentJSON
	if complete {
		rec, err := h.svc.Complete(r.Context(), actor, id)
		recErr = err
		if err == nil {
			recBody = fromRecord(rec)
		}
	} else {
		rec, err := h.svc.NoShow(r.Context(), actor, id)
		recErr = err
		if err == nil {
			recBody = fromRecord(rec)
		}
	}
	if recErr != nil {
		writeErr(w, recErr)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"appointment": recBody})
}
