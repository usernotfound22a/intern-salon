package httpapi

import (
	"net/http"
	"time"

	"seve/internal/platform"
)

func (h *handlers) listBlocks(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	from, err1 := time.Parse(time.RFC3339, r.URL.Query().Get("from"))
	to, err2 := time.Parse(time.RFC3339, r.URL.Query().Get("to"))
	if err1 != nil || err2 != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
		return
	}
	blocks, err := h.svc.ListBlocks(r.Context(), actor, from, to)
	if err != nil {
		writeErr(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"time_blocks": blocksJSON(blocks)})
}

func (h *handlers) createBlock(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	var body struct {
		Kind           string `json:"kind"`
		ProfessionalID string `json:"professional_id"`
		LocationID     string `json:"location_id"`
		Start          string `json:"start"`
		End            string `json:"end"`
	}
	if !decode(w, r, &body) {
		return
	}
	start, err1 := time.Parse(time.RFC3339, body.Start)
	end, err2 := time.Parse(time.RFC3339, body.End)
	if err1 != nil || err2 != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
		return
	}
	var professionalID *platform.ProfessionalID
	if body.ProfessionalID != "" {
		id, err := platform.ParseProfessionalID(body.ProfessionalID)
		if err != nil {
			platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
			return
		}
		professionalID = &id
	}
	var locationID *platform.LocationID
	if body.LocationID != "" {
		id, err := platform.ParseLocationID(body.LocationID)
		if err != nil {
			platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
			return
		}
		locationID = &id
	}
	block, err := h.svc.CreateBlock(r.Context(), actor, body.Kind, professionalID, locationID, start, end)
	if err != nil {
		writeErr(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusCreated, map[string]any{"time_block": oneBlock(block)})
}

func (h *handlers) deleteBlock(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := platform.ParseTimeBlockID(r.PathValue("timeBlockID"))
	if err != nil {
		platform.WriteError(w, http.StatusNotFound, "not_found", "That could not be found.")
		return
	}
	if err := h.svc.DeleteBlock(r.Context(), actor, id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
