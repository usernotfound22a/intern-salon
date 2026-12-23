package pgscheduling_test

import (
	"os"
	"strings"
	"testing"
)

func TestMigration008StoresWaitsOutsideAppointments(t *testing.T) {
	body, err := os.ReadFile("../migrations/008_waits.sql")
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	needles := []string{
		"CREATE TABLE waits",
		"client_account_id uuid NOT NULL",
		"business_id uuid NOT NULL",
		"location_id uuid NOT NULL",
		"professional_id uuid",
		"starts_at timestamptz NOT NULL",
		"service_key text NOT NULL",
		"status text NOT NULL",
		"opening_mail_id uuid REFERENCES outbound_mail (id)",
		"created_at timestamptz NOT NULL",
		"CHECK (status IN ('active', 'left', 'booked', 'expired', 'closed'))",
		"NULLS NOT DISTINCT",
		"WHERE status = 'active'",
		"(business_id, status, starts_at)",
		"CREATE TABLE wait_services",
		"PRIMARY KEY (wait_id, position)",
		"CHECK (position BETWEEN 1 AND 10)",
		"service_id uuid NOT NULL",
	}
	for _, needle := range needles {
		if !strings.Contains(text, needle) {
			t.Errorf("missing %s", needle)
		}
	}
	if strings.Contains(text, "appointments_booked_no_overlap") || strings.Contains(text, "ALTER TABLE appointments") {
		t.Fatal("migration changes appointments or their exclusion constraint")
	}
	if strings.Contains(text, "REFERENCES services") || strings.Contains(text, "REFERENCES accounts") || strings.Contains(text, "ON DELETE") {
		t.Fatal("migration adds a catalog or account-delete foreign key")
	}
}
