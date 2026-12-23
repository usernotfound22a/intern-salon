package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"seve/internal/catalog"
	"seve/internal/platform"
)

// Authenticator loads the signed-in account.
type Authenticator interface {
	Current(ctx context.Context, token string) (catalog.Actor, error)
}

// Register attaches catalog routes to a mux scoped to /v1/.
func Register(mux *http.ServeMux, svc *catalog.Service, auth Authenticator) {
	h := &handlers{svc: svc, auth: auth}
	mux.HandleFunc("POST /business", h.createBusiness)
	mux.HandleFunc("GET /business", h.getBusiness)
	mux.HandleFunc("PATCH /business", h.updateBusiness)
	mux.HandleFunc("GET /locations", h.listLocations)
	mux.HandleFunc("POST /locations", h.createLocation)
	mux.HandleFunc("GET /locations/{locationID}", h.getLocation)
	mux.HandleFunc("PATCH /locations/{locationID}", h.updateLocation)
	mux.HandleFunc("GET /services", h.listServices)
	mux.HandleFunc("POST /services", h.createService)
	mux.HandleFunc("GET /services/{serviceID}", h.getService)
	mux.HandleFunc("PATCH /services/{serviceID}", h.updateService)
	mux.HandleFunc("GET /professionals", h.listProfessionals)
	mux.HandleFunc("POST /professionals", h.createProfessional)
	mux.HandleFunc("GET /professionals/{professionalID}", h.getProfessional)
	mux.HandleFunc("PATCH /professionals/{professionalID}", h.updateProfessional)
}

type handlers struct {
	svc  *catalog.Service
	auth Authenticator
}

type hourJSON struct {
	Weekday string `json:"weekday"`
	Opens   string `json:"opens"`
	Closes  string `json:"closes"`
}

type locationJSON struct {
	ID         string     `json:"id"`
	BusinessID string     `json:"business_id"`
	Name       string     `json:"name"`
	Address    string     `json:"address"`
	City       string     `json:"city"`
	TimeZone   string     `json:"time_zone"`
	Phone      string     `json:"phone"`
	State      string     `json:"state"`
	Hours      []hourJSON `json:"hours"`
}

type businessJSON struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Description      string `json:"description,omitempty"`
	ContactEmail     string `json:"contact_email"`
	Currency         string `json:"currency"`
	Accepting        bool   `json:"accepting"`
	CancellationMins int    `json:"cancellation_notice_minutes"`
	MinimumMins      int    `json:"minimum_notice_minutes"`
}

func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, catalog.ErrBusinessExists):
		platform.WriteError(w, http.StatusConflict, "business_exists", "This account already has a business.")
	case errors.Is(err, catalog.ErrCurrencyFixed):
		platform.WriteError(w, http.StatusBadRequest, "currency_fixed", "Currency cannot be changed.")
	case errors.Is(err, catalog.ErrUnauthenticated):
		platform.WriteError(w, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
	case errors.Is(err, catalog.ErrNotFound):
		platform.WriteError(w, http.StatusNotFound, "not_found", "That could not be found.")
	case errors.Is(err, catalog.ErrInvalid):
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

func (h *handlers) actor(w http.ResponseWriter, r *http.Request) (catalog.Actor, bool) {
	actor, err := h.auth.Current(r.Context(), bearer(r))
	if err != nil {
		if errors.Is(err, catalog.ErrUnauthenticated) || bearer(r) == "" {
			platform.WriteError(w, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
			return catalog.Actor{}, false
		}
		writeErr(w, err)
		return catalog.Actor{}, false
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

func toHours(in []hourJSON) []catalog.Hour {
	out := make([]catalog.Hour, len(in))
	for i, hour := range in {
		out[i] = catalog.Hour{Weekday: hour.Weekday, Opens: hour.Opens, Closes: hour.Closes}
	}
	return out
}

func fromHours(in []catalog.Hour) []hourJSON {
	out := make([]hourJSON, len(in))
	for i, hour := range in {
		out[i] = hourJSON{Weekday: hour.Weekday, Opens: hour.Opens, Closes: hour.Closes}
	}
	return out
}

func fromLocation(location catalog.Location) locationJSON {
	return locationJSON{
		ID: location.ID().String(), BusinessID: location.BusinessID().String(), Name: location.Name(),
		Address: location.Address(), City: location.City(), TimeZone: location.TimeZone(), Phone: location.Phone(),
		State: location.State(), Hours: fromHours(location.Hours()),
	}
}

func fromBusiness(business catalog.Business) businessJSON {
	return businessJSON{
		ID: business.ID().String(), Name: business.Name(), Description: business.Description(),
		ContactEmail: business.ContactEmail(), Currency: business.Currency(), Accepting: business.Accepting(),
		CancellationMins: business.CancellationNotice(), MinimumMins: business.MinimumNotice(),
	}
}

func writeBusiness(w http.ResponseWriter, status int, business catalog.Business, locations []catalog.Location) {
	body := make([]locationJSON, len(locations))
	for i, location := range locations {
		body[i] = fromLocation(location)
	}
	platform.WriteJSON(w, status, struct {
		Business  businessJSON   `json:"business"`
		Locations []locationJSON `json:"locations"`
	}{fromBusiness(business), body})
}

type locationIn struct {
	Name     string     `json:"name"`
	Address  string     `json:"address"`
	City     string     `json:"city"`
	TimeZone string     `json:"time_zone"`
	Phone    string     `json:"phone"`
	Hours    []hourJSON `json:"hours"`
	State    string     `json:"state"`
}

func (in locationIn) domain() catalog.LocationInput {
	return catalog.LocationInput{
		Name: in.Name, Address: in.Address, City: in.City, TimeZone: in.TimeZone,
		Phone: in.Phone, Hours: toHours(in.Hours), State: in.State,
	}
}

func (h *handlers) createBusiness(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	var body struct {
		Name         string     `json:"name"`
		Description  string     `json:"description"`
		ContactEmail string     `json:"contact_email"`
		Currency     string     `json:"currency"`
		Location     locationIn `json:"location"`
	}
	if !decode(w, r, &body) {
		return
	}
	business, locations, err := h.svc.CreateBusiness(r.Context(), actor.AccountID, body.Name, body.Description, body.ContactEmail, body.Currency, body.Location.domain())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeBusiness(w, http.StatusCreated, business, locations)
}

func (h *handlers) getBusiness(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	business, locations, err := h.svc.GetBusiness(r.Context(), actor.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeBusiness(w, http.StatusOK, business, locations)
}

func (h *handlers) updateBusiness(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	var raw map[string]json.RawMessage
	if !decode(w, r, &raw) {
		return
	}
	patch := catalog.BusinessPatch{CurrencySent: raw["currency"] != nil}
	if raw["name"] != nil {
		var value string
		_ = json.Unmarshal(raw["name"], &value)
		patch.Name = &value
	}
	if raw["description"] != nil {
		var value string
		_ = json.Unmarshal(raw["description"], &value)
		patch.Description = &value
	}
	if raw["contact_email"] != nil {
		var value string
		_ = json.Unmarshal(raw["contact_email"], &value)
		patch.ContactEmail = &value
	}
	if raw["accepting"] != nil {
		var value bool
		_ = json.Unmarshal(raw["accepting"], &value)
		patch.Accepting = &value
	}
	if raw["cancellation_notice_minutes"] != nil {
		var value int
		if err := json.Unmarshal(raw["cancellation_notice_minutes"], &value); err != nil {
			platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
			return
		}
		patch.Cancellation = &value
	}
	if raw["minimum_notice_minutes"] != nil {
		var value int
		if err := json.Unmarshal(raw["minimum_notice_minutes"], &value); err != nil {
			platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
			return
		}
		patch.Minimum = &value
	}
	business, locations, err := h.svc.UpdateBusiness(r.Context(), actor.AccountID, patch)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeBusiness(w, http.StatusOK, business, locations)
}

func (h *handlers) listLocations(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	locations, err := h.svc.ListLocations(r.Context(), actor.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	body := make([]locationJSON, len(locations))
	for i, location := range locations {
		body[i] = fromLocation(location)
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"locations": body})
}

func (h *handlers) createLocation(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	var body locationIn
	if !decode(w, r, &body) {
		return
	}
	location, err := h.svc.CreateLocation(r.Context(), actor.AccountID, body.domain())
	if err != nil {
		writeErr(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusCreated, map[string]any{"location": fromLocation(location)})
}

func (h *handlers) getLocation(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := platform.ParseLocationID(r.PathValue("locationID"))
	if err != nil {
		platform.WriteError(w, http.StatusNotFound, "not_found", "That could not be found.")
		return
	}
	location, err := h.svc.GetLocation(r.Context(), actor.AccountID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"location": fromLocation(location)})
}

func (h *handlers) updateLocation(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := platform.ParseLocationID(r.PathValue("locationID"))
	if err != nil {
		platform.WriteError(w, http.StatusNotFound, "not_found", "That could not be found.")
		return
	}
	var body locationIn
	if !decode(w, r, &body) {
		return
	}
	location, err := h.svc.UpdateLocation(r.Context(), actor.AccountID, id, body.domain())
	if err != nil {
		writeErr(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"location": fromLocation(location)})
}

type serviceJSON struct {
	ID          string `json:"id"`
	BusinessID  string `json:"business_id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Duration    int    `json:"duration_minutes"`
	Price       int64  `json:"price_minor"`
	Currency    string `json:"currency"`
	State       string `json:"state"`
}

func fromService(item catalog.MenuItem) serviceJSON {
	return serviceJSON{
		ID: item.ID().String(), BusinessID: item.BusinessID().String(), Name: item.Name(),
		Description: item.Description(), Duration: item.Duration(), Price: item.PriceMinor(),
		Currency: item.Currency(), State: item.State(),
	}
}

func (h *handlers) listServices(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	items, err := h.svc.ListServices(r.Context(), actor.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	body := make([]serviceJSON, len(items))
	for i, item := range items {
		body[i] = fromService(item)
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"services": body})
}

func (h *handlers) createService(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	var body struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Duration    int    `json:"duration_minutes"`
		Price       int64  `json:"price_minor"`
	}
	if !decode(w, r, &body) {
		return
	}
	item, err := h.svc.CreateService(r.Context(), actor.AccountID, body.Name, body.Description, body.Duration, body.Price)
	if err != nil {
		writeErr(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusCreated, map[string]any{"service": fromService(item)})
}

func (h *handlers) getService(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := platform.ParseServiceID(r.PathValue("serviceID"))
	if err != nil {
		platform.WriteError(w, http.StatusNotFound, "not_found", "That could not be found.")
		return
	}
	item, err := h.svc.GetService(r.Context(), actor.AccountID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"service": fromService(item)})
}

func (h *handlers) updateService(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := platform.ParseServiceID(r.PathValue("serviceID"))
	if err != nil {
		platform.WriteError(w, http.StatusNotFound, "not_found", "That could not be found.")
		return
	}
	var body struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Duration    int    `json:"duration_minutes"`
		Price       int64  `json:"price_minor"`
		State       string `json:"state"`
	}
	if !decode(w, r, &body) {
		return
	}
	item, err := h.svc.UpdateService(r.Context(), actor.AccountID, id, body.Name, body.Description, body.Duration, body.Price, body.State)
	if err != nil {
		writeErr(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"service": fromService(item)})
}

type assignmentJSON struct {
	LocationID string     `json:"location_id"`
	Hours      []hourJSON `json:"hours"`
}

type professionalJSON struct {
	ID         string           `json:"id"`
	BusinessID string           `json:"business_id"`
	Name       string           `json:"name"`
	Email      *string          `json:"email"`
	State      string           `json:"state"`
	ServiceIDs []string         `json:"service_ids"`
	Assigned   []assignmentJSON `json:"assignments"`
}

func fromProfessional(person catalog.Professional) professionalJSON {
	ids := person.ServiceIDs()
	serviceIDs := make([]string, len(ids))
	for i, id := range ids {
		serviceIDs[i] = id.String()
	}
	assigned := person.Assignments()
	body := make([]assignmentJSON, len(assigned))
	for i, assignment := range assigned {
		body[i] = assignmentJSON{LocationID: assignment.LocationID.String(), Hours: fromHours(assignment.Hours)}
	}
	out := professionalJSON{
		ID: person.ID().String(), BusinessID: person.BusinessID().String(), Name: person.Name(),
		State: person.State(), ServiceIDs: serviceIDs, Assigned: body,
	}
	if person.Email() != "" {
		email := person.Email()
		out.Email = &email
	}
	return out
}

func (h *handlers) listProfessionals(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	people, err := h.svc.ListProfessionals(r.Context(), actor.AccountID)
	if err != nil {
		writeErr(w, err)
		return
	}
	body := make([]professionalJSON, len(people))
	for i, person := range people {
		body[i] = fromProfessional(person)
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"professionals": body})
}

type professionalIn struct {
	Name       string           `json:"name"`
	Email      string           `json:"email"`
	ServiceIDs []string         `json:"service_ids"`
	Assigned   []assignmentJSON `json:"assignments"`
	State      string           `json:"state"`
}

func (in professionalIn) domain() (catalog.ProfessionalInput, error) {
	services := make([]platform.ServiceID, len(in.ServiceIDs))
	for i, raw := range in.ServiceIDs {
		id, err := platform.ParseServiceID(raw)
		if err != nil {
			return catalog.ProfessionalInput{}, err
		}
		services[i] = id
	}
	assigned := make([]catalog.Assignment, len(in.Assigned))
	for i, raw := range in.Assigned {
		id, err := platform.ParseLocationID(raw.LocationID)
		if err != nil {
			return catalog.ProfessionalInput{}, err
		}
		assigned[i] = catalog.Assignment{LocationID: id, Hours: toHours(raw.Hours)}
	}
	return catalog.ProfessionalInput{Name: in.Name, Email: in.Email, ServiceIDs: services, Assigned: assigned, State: in.State}, nil
}

func (h *handlers) createProfessional(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	var body professionalIn
	if !decode(w, r, &body) {
		return
	}
	in, err := body.domain()
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
		return
	}
	person, err := h.svc.CreateProfessional(r.Context(), actor.AccountID, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusCreated, map[string]any{"professional": fromProfessional(person)})
}

func (h *handlers) getProfessional(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := platform.ParseProfessionalID(r.PathValue("professionalID"))
	if err != nil {
		platform.WriteError(w, http.StatusNotFound, "not_found", "That could not be found.")
		return
	}
	person, err := h.svc.GetProfessional(r.Context(), actor.AccountID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"professional": fromProfessional(person)})
}

func (h *handlers) updateProfessional(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := platform.ParseProfessionalID(r.PathValue("professionalID"))
	if err != nil {
		platform.WriteError(w, http.StatusNotFound, "not_found", "That could not be found.")
		return
	}
	var body professionalIn
	if !decode(w, r, &body) {
		return
	}
	in, err := body.domain()
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
		return
	}
	person, err := h.svc.UpdateProfessional(r.Context(), actor.AccountID, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"professional": fromProfessional(person)})
}
