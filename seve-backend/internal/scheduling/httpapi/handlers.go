package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"seve/internal/platform"
	"seve/internal/scheduling"
)

// Authenticator loads the signed-in account.
type Authenticator interface {
	Current(ctx context.Context, token string) (scheduling.Actor, error)
}

// Register attaches scheduling routes to a mux scoped to /v1/.
func Register(mux *http.ServeMux, svc *scheduling.Service, auth Authenticator) {
	h := &handlers{svc: svc, auth: auth}
	mux.HandleFunc("GET /locations/{locationID}/availability", h.availability)
	mux.HandleFunc("POST /appointments", h.createAppointment)
	mux.HandleFunc("GET /appointments", h.listAppointments)
	mux.HandleFunc("POST /waits", h.createWait)
	mux.HandleFunc("GET /waits", h.listWaits)
	mux.HandleFunc("DELETE /waits/{waitID}", h.deleteWait)
	mux.HandleFunc("GET /appointments/{appointmentID}", h.getAppointment)
	mux.HandleFunc("POST /appointments/{appointmentID}/reschedule", h.reschedule)
	mux.HandleFunc("POST /appointments/{appointmentID}/cancel", h.cancel)
	mux.HandleFunc("GET /schedule", h.schedule)
	mux.HandleFunc("POST /appointments/{appointmentID}/complete", h.complete)
	mux.HandleFunc("POST /appointments/{appointmentID}/no-show", h.noShow)
	mux.HandleFunc("GET /time-blocks", h.listBlocks)
	mux.HandleFunc("POST /time-blocks", h.createBlock)
	mux.HandleFunc("DELETE /time-blocks/{timeBlockID}", h.deleteBlock)
	mux.HandleFunc("GET /clients", h.listClients)
	mux.HandleFunc("GET /clients/{accountID}", h.getClient)
}

type handlers struct {
	svc  *scheduling.Service
	auth Authenticator
}

func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, scheduling.ErrNotBookable):
		platform.WriteError(w, http.StatusConflict, "not_bookable", "This location is not accepting bookings.")
	case errors.Is(err, scheduling.ErrTimeTaken):
		platform.WriteError(w, http.StatusConflict, "time_taken", "That time was just taken. Choose another, or ask to be notified if it frees up.")
	case errors.Is(err, scheduling.ErrTimeOpen):
		platform.WriteError(w, http.StatusConflict, "time_open", "That time is open. Confirm it to keep it.")
	case errors.Is(err, scheduling.ErrAlreadyBooked):
		platform.WriteError(w, http.StatusConflict, "already_booked", "That time is on a visit you already have.")
	case errors.Is(err, scheduling.ErrWaitLimit):
		platform.WriteError(w, http.StatusConflict, "wait_limit", "You already have 10 waits.")
	case errors.Is(err, scheduling.ErrProfessionalUnavailable):
		platform.WriteError(w, http.StatusConflict, "professional_unavailable", "That professional is not available then.")
	case errors.Is(err, scheduling.ErrNoticePassed):
		platform.WriteError(w, http.StatusConflict, "notice_passed", "The business has to make this change.")
	case errors.Is(err, scheduling.ErrStatusFinal):
		platform.WriteError(w, http.StatusConflict, "status_final", "This visit can no longer be changed.")
	case errors.Is(err, scheduling.ErrLocationMismatch):
		platform.WriteError(w, http.StatusConflict, "location_mismatch", "A client cannot move a visit to another location.")
	case errors.Is(err, scheduling.ErrNotStarted):
		platform.WriteError(w, http.StatusConflict, "not_started", "This visit has not started yet.")
	case errors.Is(err, scheduling.ErrUnauthenticated):
		platform.WriteError(w, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
	case errors.Is(err, scheduling.ErrNotFound):
		platform.WriteError(w, http.StatusNotFound, "not_found", "That could not be found.")
	case errors.Is(err, scheduling.ErrInvalid):
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
	default:
		platform.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
	}
}

func bearer(r *http.Request) string {
	const prefix = "Bearer "
	value := r.Header.Get("Authorization")
	if strings.HasPrefix(value, prefix) {
		return strings.TrimSpace(value[len(prefix):])
	}
	return ""
}

func (h *handlers) actor(w http.ResponseWriter, r *http.Request) (scheduling.Actor, bool) {
	actor, err := h.auth.Current(r.Context(), bearer(r))
	if err != nil {
		platform.WriteError(w, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
		return scheduling.Actor{}, false
	}
	return actor, true
}

func decode(w http.ResponseWriter, r *http.Request, dest any) bool {
	if err := json.NewDecoder(r.Body).Decode(dest); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
		return false
	}
	return true
}

func page(r *http.Request) (int, int, error) {
	limit, offset := 50, 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 200 {
			return 0, 0, scheduling.ErrInvalid
		}
		limit = value
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 {
			return 0, 0, scheduling.ErrInvalid
		}
		offset = value
	}
	return limit, offset, nil
}

type appointmentJSON struct {
	ID               string     `json:"id"`
	BusinessID       string     `json:"business_id"`
	LocationID       string     `json:"location_id"`
	LocationName     string     `json:"location_name"`
	ClientID         string     `json:"client_id"`
	ClientName       *string    `json:"client_name"`
	ClientEmail      *string    `json:"client_email"`
	ClientPhone      *string    `json:"client_phone"`
	ClientClosed     bool       `json:"client_closed"`
	ServiceName      string     `json:"service_name"`
	Lines            []lineJSON `json:"lines"`
	Duration         int        `json:"duration_minutes"`
	Price            int64      `json:"price_minor"`
	Currency         string     `json:"currency"`
	ProfessionalID   string     `json:"professional_id"`
	ProfessionalName string     `json:"professional_name"`
	Start            string     `json:"start"`
	End              string     `json:"end"`
	TimeZone         string     `json:"time_zone"`
	Status           string     `json:"status"`
}

type lineJSON struct {
	Position    int    `json:"position"`
	ServiceID   string `json:"service_id"`
	ServiceName string `json:"service_name"`
	Duration    int    `json:"duration_minutes"`
	Price       int64  `json:"price_minor"`
	Start       string `json:"start"`
	End         string `json:"end"`
}

func fromRecord(rec scheduling.Record) appointmentJSON {
	loc, err := time.LoadLocation(rec.Appointment.TimeZone())
	if err != nil {
		loc = time.UTC
	}
	body := appointmentJSON{
		ID: rec.Appointment.ID().String(), BusinessID: rec.Appointment.BusinessID().String(),
		LocationID: rec.Appointment.LocationID().String(), LocationName: rec.LocationName,
		ClientID: rec.Appointment.ClientID().String(), ClientClosed: rec.ClientClosed,
		ServiceName: rec.Appointment.ServiceName(), Lines: lineTimes(rec, loc),
		Duration: rec.Appointment.Duration(),
		Price:    rec.Appointment.PriceMinor(), Currency: rec.Appointment.Currency(),
		ProfessionalID: rec.Appointment.ProfessionalID().String(), ProfessionalName: rec.ProfessionalName,
		Start: rec.Appointment.Starts().In(loc).Format(time.RFC3339), End: rec.Appointment.Ends().In(loc).Format(time.RFC3339),
		TimeZone: rec.Appointment.TimeZone(), Status: publicStatus(rec.Appointment.Status()),
	}
	if !rec.ClientClosed && rec.ClientName != "" {
		name := rec.ClientName
		body.ClientName = &name
	}
	if !rec.ClientClosed && rec.ClientEmail != "" {
		email := rec.ClientEmail
		body.ClientEmail = &email
	}
	if !rec.ClientClosed && rec.ClientPhone != "" {
		phone := rec.ClientPhone
		body.ClientPhone = &phone
	}
	return body
}

func publicStatus(status string) string {
	switch status {
	case "booked":
		return "confirmed"
	case "cancelled_on_time", "late_cancellation", "cancelled_by_business":
		return "cancelled"
	case "no_show":
		return "no-show"
	default:
		return status
	}
}

func lineTimes(rec scheduling.Record, loc *time.Location) []lineJSON {
	lines := rec.Appointment.Lines()
	out := make([]lineJSON, len(lines))
	cursor := rec.Appointment.Starts()
	for i, line := range lines {
		end := cursor.Add(time.Duration(line.Duration()) * time.Minute)
		if i == len(lines)-1 {
			end = rec.Appointment.Ends()
		}
		out[i] = lineJSON{
			Position: i + 1, ServiceID: line.ServiceID().String(), ServiceName: line.Name(),
			Duration: line.Duration(), Price: line.PriceMinor(),
			Start: cursor.In(loc).Format(time.RFC3339), End: end.In(loc).Format(time.RFC3339),
		}
		cursor = end
	}
	return out
}

func (h *handlers) availability(w http.ResponseWriter, r *http.Request) {
	locationID, err := platform.ParseLocationID(r.PathValue("locationID"))
	if err != nil {
		platform.WriteError(w, http.StatusNotFound, "not_found", "That could not be found.")
		return
	}
	serviceIDs, err := queryServiceIDs(r)
	if err != nil || r.URL.Query().Get("date") == "" {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
		return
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
	zone, slots, err := h.svc.Availability(r.Context(), locationID, serviceIDs, r.URL.Query().Get("date"), professionalID)
	if err != nil {
		writeErr(w, err)
		return
	}
	body := make([]map[string]string, len(slots))
	for i, slot := range slots {
		body[i] = map[string]string{
			"start": slot.Start.Format(time.RFC3339), "end": slot.End.Format(time.RFC3339),
			"professional_id": slot.ProfessionalID.String(), "professional_name": slot.ProfessionalName,
		}
	}
	ids := make([]string, len(serviceIDs))
	for i, id := range serviceIDs {
		ids[i] = id.String()
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{
		"location_id": locationID.String(), "service_id": serviceIDs[0].String(), "service_ids": ids,
		"date": r.URL.Query().Get("date"), "time_zone": zone, "slots": body,
	})
}

func rawString(raw map[string]json.RawMessage, key string) (string, bool, error) {
	body, ok := raw[key]
	if !ok {
		return "", false, nil
	}
	var text string
	if err := json.Unmarshal(body, &text); err != nil {
		return "", true, err
	}
	return text, true, nil
}

func bodyServiceIDs(raw map[string]json.RawMessage) ([]platform.ServiceID, error) {
	if body, ok := raw["service_id"]; ok {
		var text string
		if err := json.Unmarshal(body, &text); err != nil || text == "" {
			return nil, scheduling.ErrInvalid
		}
		id, err := platform.ParseServiceID(text)
		if err != nil {
			return nil, scheduling.ErrInvalid
		}
		return []platform.ServiceID{id}, nil
	}
	body, ok := raw["service_ids"]
	if !ok {
		return nil, scheduling.ErrInvalid
	}
	var values []string
	if err := json.Unmarshal(body, &values); err != nil || len(values) < 1 || len(values) > 10 {
		return nil, scheduling.ErrInvalid
	}
	ids := make([]platform.ServiceID, 0, len(values))
	for _, value := range values {
		id, err := platform.ParseServiceID(value)
		if err != nil {
			return nil, scheduling.ErrInvalid
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func queryServiceIDs(r *http.Request) ([]platform.ServiceID, error) {
	if values, present := r.URL.Query()["service_id"]; present {
		raw := ""
		if len(values) > 0 {
			raw = values[0]
		}
		id, err := platform.ParseServiceID(raw)
		if err != nil {
			return nil, scheduling.ErrInvalid
		}
		return []platform.ServiceID{id}, nil
	}
	values := r.URL.Query()["service_ids"]
	if len(values) < 1 || len(values) > 10 {
		return nil, scheduling.ErrInvalid
	}
	ids := make([]platform.ServiceID, 0, len(values))
	for _, value := range values {
		id, err := platform.ParseServiceID(value)
		if err != nil {
			return nil, scheduling.ErrInvalid
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (h *handlers) createAppointment(w http.ResponseWriter, r *http.Request) {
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
	if err != nil {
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
	clientText, _, err := rawString(raw, "client_id")
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
		return
	}
	var clientID *platform.AccountID
	if clientText != "" {
		id, err := platform.ParseAccountID(clientText)
		if err != nil {
			platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
			return
		}
		clientID = &id
	}
	startText, _, err := rawString(raw, "start")
	if err != nil {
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
	var rec scheduling.Record
	if clientID != nil {
		rec, err = h.svc.BookForClient(r.Context(), actor, *clientID, locationID, serviceIDs, professionalID, start)
	} else {
		rec, err = h.svc.Book(r.Context(), actor, locationID, serviceIDs, professionalID, start)
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusCreated, map[string]any{"appointment": fromRecord(rec)})
}

func (h *handlers) listAppointments(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	limit, offset, err := page(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	rows, err := h.svc.List(r.Context(), actor, r.URL.Query().Get("scope"), limit, offset)
	if err != nil {
		writeErr(w, err)
		return
	}
	body := make([]appointmentJSON, len(rows))
	for i, rec := range rows {
		body[i] = fromRecord(rec)
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"appointments": body})
}

func (h *handlers) getAppointment(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := platform.ParseAppointmentID(r.PathValue("appointmentID"))
	if err != nil {
		platform.WriteError(w, http.StatusNotFound, "not_found", "That could not be found.")
		return
	}
	rec, err := h.svc.Get(r.Context(), actor, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"appointment": fromRecord(rec)})
}
