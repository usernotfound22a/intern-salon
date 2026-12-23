package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"seve/internal/platform"
	"seve/internal/scheduling"
)

func (h *handlers) createWait(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
		return
	}
	locationText, _, err := rawString(raw, "location_id")
	if err != nil || locationText == "" {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
		return
	}
	locationID, err := platform.ParseLocationID(locationText)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
		return
	}
	serviceIDs, err := bodyServiceIDs(raw)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
		return
	}
	startText, _, err := rawString(raw, "start")
	if err != nil || startText == "" {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
		return
	}
	start, err := time.Parse(time.RFC3339, startText)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
		return
	}
	var professionalID *platform.ProfessionalID
	professionalText, _, err := rawString(raw, "professional_id")
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
		return
	}
	if professionalText != "" {
		id, err := platform.ParseProfessionalID(professionalText)
		if err != nil {
			platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
			return
		}
		professionalID = &id
	}
	rec, created, err := h.svc.JoinWait(r.Context(), actor, locationID, serviceIDs, professionalID, start)
	if err != nil {
		writeErr(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	platform.WriteJSON(w, status, map[string]any{"wait": waitJSON(rec)})
}

func (h *handlers) listWaits(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	rows, err := h.svc.ListWaits(r.Context(), actor)
	if err != nil {
		writeErr(w, err)
		return
	}
	body := make([]waitBody, 0, len(rows))
	for _, row := range rows {
		body = append(body, waitJSON(row))
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"waits": body})
}

func (h *handlers) deleteWait(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := platform.ParseWaitID(r.PathValue("waitID"))
	if err != nil {
		platform.WriteError(w, http.StatusNotFound, "not_found", "That could not be found.")
		return
	}
	if err := h.svc.LeaveWait(r.Context(), actor, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type waitBody struct {
	ID               string            `json:"id"`
	LocationID       string            `json:"location_id"`
	LocationName     string            `json:"location_name"`
	ServiceIDs       []string          `json:"service_ids"`
	Services         []waitServiceBody `json:"services"`
	ProfessionalID   string            `json:"professional_id,omitempty"`
	ProfessionalName string            `json:"professional_name,omitempty"`
	AnyProfessional  bool              `json:"any_professional"`
	Start            string            `json:"start"`
	End              string            `json:"end"`
	Reserved         bool              `json:"reserved"`
}

type waitServiceBody struct {
	Position  int    `json:"position"`
	ServiceID string `json:"service_id"`
	Name      string `json:"service_name"`
	Duration  int    `json:"duration_minutes"`
	Price     int64  `json:"price_minor"`
}

func waitJSON(rec scheduling.WaitRecord) waitBody {
	loc, err := time.LoadLocation(rec.TimeZone)
	if err != nil {
		loc = time.UTC
	}
	minutes := 0
	services := make([]waitServiceBody, 0, len(rec.Services))
	ids := make([]string, 0, len(rec.Services))
	for i, service := range rec.Services {
		minutes += service.Duration
		ids = append(ids, service.ID.String())
		services = append(services, waitServiceBody{
			Position: i + 1, ServiceID: service.ID.String(), Name: service.Name,
			Duration: service.Duration, Price: service.PriceMinor,
		})
	}
	start := rec.Wait.Starts().In(loc)
	body := waitBody{
		ID: rec.Wait.ID().String(), LocationID: rec.Wait.LocationID().String(), LocationName: rec.LocationName,
		ServiceIDs: ids, Services: services, AnyProfessional: rec.Wait.ProfessionalID() == nil,
		Start: start.Format(time.RFC3339), End: start.Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339),
		Reserved: false,
	}
	if professional := rec.Wait.ProfessionalID(); professional != nil {
		body.ProfessionalID = professional.String()
		body.ProfessionalName = rec.ProfessionalName
	}
	return body
}
