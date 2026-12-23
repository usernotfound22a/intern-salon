package httpapi

import (
	"net/http"
	"time"

	"seve/internal/platform"
	"seve/internal/scheduling"
)

func blocksJSON(blocks []scheduling.TimeBlock) []map[string]any {
	out := make([]map[string]any, len(blocks))
	for i, block := range blocks {
		out[i] = oneBlock(block)
	}
	return out
}

func oneBlock(block scheduling.TimeBlock) map[string]any {
	body := map[string]any{
		"id": block.ID().String(), "business_id": block.BusinessID().String(), "kind": block.Kind(),
		"start": block.Starts().Format(time.RFC3339), "end": block.Ends().Format(time.RFC3339),
	}
	if !block.ProfessionalID().IsZero() {
		body["professional_id"] = block.ProfessionalID().String()
	}
	if !block.LocationID().IsZero() {
		body["location_id"] = block.LocationID().String()
	}
	return body
}

func (h *handlers) listClients(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	limit, offset, err := page(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	clients, err := h.svc.ListClients(r.Context(), actor, r.URL.Query().Get("q"), limit, offset)
	if err != nil {
		writeErr(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"clients": clientsJSON(clients)})
}

func (h *handlers) getClient(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := platform.ParseAccountID(r.PathValue("accountID"))
	if err != nil {
		platform.WriteError(w, http.StatusNotFound, "not_found", "That could not be found.")
		return
	}
	client, rows, err := h.svc.GetClient(r.Context(), actor, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	visits := make([]appointmentJSON, len(rows))
	for i, rec := range rows {
		visits[i] = fromRecord(rec)
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"client": clientJSON(client), "appointments": visits})
}

func clientsJSON(clients []scheduling.Client) []map[string]any {
	out := make([]map[string]any, len(clients))
	for i, client := range clients {
		out[i] = clientJSON(client)
	}
	return out
}

func clientJSON(client scheduling.Client) map[string]any {
	body := map[string]any{"account_id": client.AccountID.String(), "closed": client.Closed}
	if !client.Closed {
		if client.Name != "" {
			body["name"] = client.Name
		}
		if client.Email != "" {
			body["email"] = client.Email
		}
		if client.Phone != "" {
			body["phone"] = client.Phone
		}
	}
	return body
}
