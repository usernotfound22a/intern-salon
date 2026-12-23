package contracts

import (
	"bytes"
	"testing"
)

func TestOpenAPIListsRoutes(t *testing.T) {
	paths := []string{
		"/health",
		"/v1/accounts",
		"/v1/sessions",
		"/v1/session",
		"/v1/account",
		"/v1/password-resets",
		"/v1/password-resets/confirm",
		"/v1/business",
		"/v1/locations",
		"/v1/locations/{locationID}",
		"/v1/locations/{locationID}/profile",
		"/v1/locations/{locationID}/availability",
		"/v1/services",
		"/v1/services/{serviceID}",
		"/v1/professionals",
		"/v1/professionals/{professionalID}",
		"/v1/search",
		"/v1/appointments",
		"/v1/waits",
		"/v1/waits/{waitID}",
		"/v1/appointments/{appointmentID}",
		"/v1/appointments/{appointmentID}/reschedule",
		"/v1/appointments/{appointmentID}/cancel",
		"/v1/appointments/{appointmentID}/complete",
		"/v1/appointments/{appointmentID}/no-show",
		"/v1/schedule",
		"/v1/clients",
		"/v1/clients/{accountID}",
		"/v1/time-blocks",
		"/v1/time-blocks/{timeBlockID}",
	}
	for _, path := range paths {
		needle := []byte("\n  " + path + ":")
		if !bytes.Contains(OpenAPI, needle) {
			t.Errorf("missing path %s", path)
		}
	}
	if !bytes.Contains(OpenAPI, []byte("bearerAuth:")) {
		t.Fatal("missing bearer auth")
	}
	if !bytes.Contains(OpenAPI, []byte("name: service_id")) || !bytes.Contains(OpenAPI, []byte("name: service_ids")) {
		t.Fatal("service_id or service_ids is missing")
	}
	if !bytes.Contains(OpenAPI, []byte("AppointmentLine")) || !bytes.Contains(OpenAPI, []byte("\n        lines:")) {
		t.Fatal("appointment lines are not required")
	}
	if bytes.Contains(OpenAPI, []byte("\n  /v1/appointment-lines:")) {
		t.Fatal("line items added a path")
	}
}
