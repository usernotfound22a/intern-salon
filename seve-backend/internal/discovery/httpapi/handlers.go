package httpapi

import (
	"errors"
	"net/http"

	"seve/internal/discovery"
	"seve/internal/platform"
)

// Register attaches public discovery routes to a mux scoped to /v1/.
func Register(mux *http.ServeMux, svc *discovery.Service) {
	h := &handlers{svc: svc}
	mux.HandleFunc("GET /search", h.search)
	mux.HandleFunc("GET /locations/{locationID}/profile", h.profile)
}

type handlers struct {
	svc *discovery.Service
}

func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, discovery.ErrInvalid):
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
	case errors.Is(err, discovery.ErrNotFound):
		platform.WriteError(w, http.StatusNotFound, "not_found", "That could not be found.")
	default:
		platform.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
	}
}

func (h *handlers) search(w http.ResponseWriter, r *http.Request) {
	hits, err := h.svc.Search(r.Context(), r.URL.Query().Get("q"), r.URL.Query().Get("city"))
	if err != nil {
		writeErr(w, err)
		return
	}
	body := make([]map[string]string, len(hits))
	for i, hit := range hits {
		body[i] = map[string]string{
			"location_id": hit.LocationID, "business_id": hit.BusinessID,
			"business_name": hit.BusinessName, "location_name": hit.LocationName,
			"city": hit.City, "address": hit.Address,
		}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"locations": body})
}

func (h *handlers) profile(w http.ResponseWriter, r *http.Request) {
	id, err := platform.ParseLocationID(r.PathValue("locationID"))
	if err != nil {
		platform.WriteError(w, http.StatusNotFound, "not_found", "That could not be found.")
		return
	}
	profile, err := h.svc.Profile(r.Context(), id.String())
	if err != nil {
		writeErr(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, profileJSON(profile))
}

func profileJSON(profile discovery.Profile) map[string]any {
	hours := make([]map[string]string, len(profile.Location.Hours))
	for i, hour := range profile.Location.Hours {
		hours[i] = map[string]string{"weekday": hour.Weekday, "opens": hour.Opens, "closes": hour.Closes}
	}
	services := make([]map[string]any, len(profile.Services))
	for i, item := range profile.Services {
		services[i] = map[string]any{
			"id": item.ID, "business_id": item.BusinessID, "name": item.Name, "description": item.Description,
			"duration_minutes": item.Duration, "price_minor": item.PriceMinor, "currency": item.Currency, "state": item.State,
		}
	}
	people := make([]map[string]string, len(profile.Professionals))
	for i, person := range profile.Professionals {
		people[i] = map[string]string{"id": person.ID, "name": person.Name}
	}
	return map[string]any{
		"business_name": profile.BusinessName,
		"description":   profile.Description,
		"location": map[string]any{
			"id": profile.Location.ID, "business_id": profile.Location.BusinessID, "name": profile.Location.Name,
			"address": profile.Location.Address, "city": profile.Location.City, "time_zone": profile.Location.TimeZone,
			"phone": profile.Location.Phone, "state": profile.Location.State, "hours": hours,
		},
		"services":      services,
		"professionals": people,
	}
}
