package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"seve/internal/identity"
	"seve/internal/platform"
)

// Register attaches identity routes to a mux already scoped to /v1/.
func Register(mux *http.ServeMux, svc *identity.Service) {
	h := &handlers{svc: svc}
	mux.HandleFunc("POST /accounts", h.createAccount)
	mux.HandleFunc("POST /sessions", h.createSession)
	mux.HandleFunc("GET /session", h.getSession)
	mux.HandleFunc("DELETE /session", h.deleteSession)
	mux.HandleFunc("PATCH /account", h.updateAccount)
	mux.HandleFunc("POST /password-resets", h.requestReset)
	mux.HandleFunc("POST /password-resets/confirm", h.confirmReset)
	mux.HandleFunc("DELETE /account", h.close)
}

type handlers struct {
	svc *identity.Service
}

type accountBody struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Email string  `json:"email"`
	Phone *string `json:"phone"`
}

func writeAccount(w http.ResponseWriter, status int, account identity.Account, token string) {
	body := accountBody{ID: account.ID().String(), Name: account.Name(), Email: account.Email()}
	if account.Phone() != "" {
		phone := account.Phone()
		body.Phone = &phone
	}
	if token != "" {
		platform.WriteJSON(w, status, struct {
			Token   string      `json:"token"`
			Account accountBody `json:"account"`
		}{Token: token, Account: body})
		return
	}
	platform.WriteJSON(w, status, struct {
		Account accountBody `json:"account"`
	}{Account: body})
}

func writeUseErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, identity.ErrEmailTaken):
		platform.WriteError(w, http.StatusConflict, "email_taken", "An account with that email already exists.")
	case errors.Is(err, identity.ErrInvalidCredentials):
		platform.WriteError(w, http.StatusUnauthorized, "invalid_credentials", "Email or password is incorrect.")
	case errors.Is(err, identity.ErrUnauthenticated):
		platform.WriteError(w, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
	case errors.Is(err, identity.ErrResetInvalid):
		platform.WriteError(w, http.StatusBadRequest, "reset_invalid", "That reset link is no longer valid.")
	case errors.Is(err, identity.ErrInvalid):
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
	case errors.Is(err, identity.ErrNotFound):
		platform.WriteError(w, http.StatusNotFound, "not_found", "That could not be found.")
	default:
		platform.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
	}
}

func bearer(r *http.Request) string {
	value := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if strings.HasPrefix(value, prefix) {
		return strings.TrimSpace(value[len(prefix):])
	}
	return ""
}

func decode(r *http.Request, dest any) error {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dest); err != nil {
		return err
	}
	return nil
}

func (h *handlers) createAccount(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Phone    string `json:"phone"`
	}
	if err := decode(r, &body); err != nil && !errors.Is(err, io.EOF) {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
		return
	}
	account, token, err := h.svc.Register(r.Context(), body.Name, body.Email, body.Phone, body.Password)
	if err != nil {
		writeUseErr(w, err)
		return
	}
	writeAccount(w, http.StatusCreated, account, token)
}

func (h *handlers) createSession(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decode(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
		return
	}
	account, token, err := h.svc.SignIn(r.Context(), body.Email, body.Password)
	if err != nil {
		writeUseErr(w, err)
		return
	}
	writeAccount(w, http.StatusCreated, account, token)
}

func (h *handlers) getSession(w http.ResponseWriter, r *http.Request) {
	account, err := h.svc.Current(r.Context(), bearer(r))
	if err != nil {
		writeUseErr(w, err)
		return
	}
	writeAccount(w, http.StatusOK, account, "")
}

func (h *handlers) deleteSession(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.SignOut(r.Context(), bearer(r)); err != nil {
		writeUseErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) updateAccount(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name  *string         `json:"name"`
		Phone json.RawMessage `json:"phone"`
	}
	if err := decode(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
		return
	}
	var phone *string
	clear := false
	if len(body.Phone) > 0 {
		if string(body.Phone) == "null" {
			clear = true
		} else {
			var value string
			if err := json.Unmarshal(body.Phone, &value); err != nil {
				platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
				return
			}
			phone = &value
		}
	}
	account, err := h.svc.Update(r.Context(), bearer(r), body.Name, phone, clear, nil)
	if err != nil {
		writeUseErr(w, err)
		return
	}
	writeAccount(w, http.StatusOK, account, "")
}

func (h *handlers) requestReset(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email string `json:"email"`
	}
	if err := decode(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
		return
	}
	if strings.TrimSpace(body.Email) == "" {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body", "Check the highlighted fields and try again.")
		return
	}
	if err := h.svc.RequestReset(r.Context(), body.Email); err != nil {
		writeUseErr(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusAccepted, map[string]any{})
}

func (h *handlers) confirmReset(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := decode(r, &body); err != nil || body.Token == "" {
		platform.WriteError(w, http.StatusBadRequest, "reset_invalid", "That reset link is no longer valid.")
		return
	}
	if err := h.svc.ConfirmReset(r.Context(), body.Token, body.Password); err != nil {
		writeUseErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
