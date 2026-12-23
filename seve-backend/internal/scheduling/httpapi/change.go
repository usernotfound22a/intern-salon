package httpapi

import (
	"net/http"
	"time"

	"seve/internal/platform"
)

func (h *handlers) reschedule(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := platform.ParseAppointmentID(r.PathValue("appointmentID"))
	if err != nil {
		platform.WriteError(w, http.StatusNotFound, "not_found", "That could not be found.")
		return
	}
	var body struct {
		Start          string `json:"start"`
		ProfessionalID string `json:"professional_id"`
		LocationID     string `json:"location_id"`
	}
	if !decode(w, r, &body) {
		return
	}
	start, err := time.Parse(time.RFC3339, body.Start)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
		return
	}
	var locationID *platform.LocationID
	if body.LocationID != "" {
		parsed, err := platform.ParseLocationID(body.LocationID)
		if err != nil {
			platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
			return
		}
		locationID = &parsed
	}
	var professionalID *platform.ProfessionalID
	if body.ProfessionalID != "" {
		parsed, err := platform.ParseProfessionalID(body.ProfessionalID)
		if err != nil {
			platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
			return
		}
		professionalID = &parsed
	}
	rec, err := h.svc.Reschedule(r.Context(), actor, id, start, locationID, professionalID)
	if err != nil {
		writeErr(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"appointment": fromRecord(rec)})
}

func (h *handlers) cancel(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := platform.ParseAppointmentID(r.PathValue("appointmentID"))
	if err != nil {
		platform.WriteError(w, http.StatusNotFound, "not_found", "That could not be found.")
		return
	}
	rec, err := h.svc.Cancel(r.Context(), actor, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"appointment": fromRecord(rec)})
}
