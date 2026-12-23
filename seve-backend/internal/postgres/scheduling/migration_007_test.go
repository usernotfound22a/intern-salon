package pgscheduling_test

import (
	"os"
	"strings"
	"testing"
)

func TestMigration007BackfillsLinesBeforeDroppingColumns(t *testing.T) {
	body, err := os.ReadFile("../migrations/007_appointment_lines.sql")
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	needles := []string{
		"CREATE TABLE appointment_lines",
		"PRIMARY KEY (appointment_id, position)",
		"CHECK (position BETWEEN 1 AND 10)",
		"CHECK (service_name <> '')",
		"CHECK (duration_minutes BETWEEN 5 AND 480)",
		"CHECK (price_minor >= 0)",
		"REFERENCES appointments (id)",
		"service_id uuid NOT NULL",
		"INSERT INTO appointment_lines",
		"SELECT id, 1, service_id, service_name, duration_minutes, price_minor",
		"DROP COLUMN service_id",
		"DROP COLUMN service_name",
		"DROP COLUMN duration_minutes",
		"DROP COLUMN price_minor",
	}
	for _, needle := range needles {
		if !strings.Contains(text, needle) {
			t.Errorf("missing %s", needle)
		}
	}
	if strings.Contains(text, "REFERENCES services") || strings.Contains(text, "EXCLUDE") || strings.Contains(text, "appointments_booked_no_overlap") {
		t.Fatal("migration adds a service foreign key or changes the exclusion constraint")
	}
	if strings.Index(text, "INSERT INTO appointment_lines") > strings.Index(text, "DROP COLUMN") {
		t.Fatal("columns are dropped before the position 1 backfill")
	}
}
