package scheduling

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"seve/internal/platform"
)

func TestNewAppointmentCopiesLines(t *testing.T) {
	start := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	haircut := line(t, "Haircut", 45, 2500)
	color := line(t, "Color", 90, 8000)
	same := line(t, "Haircut", 45, 2500)
	same.serviceID = haircut.serviceID

	appt := mustVisit(t, []Line{haircut, color}, start)
	if appt.ServiceName() != "Haircut" || appt.Duration() != 135 || appt.PriceMinor() != 10500 {
		t.Fatalf("totals name %s duration %d price %d", appt.ServiceName(), appt.Duration(), appt.PriceMinor())
	}
	if !appt.Ends().Equal(start.Add(135*time.Minute)) || !appt.Starts().Before(appt.Ends()) {
		t.Fatalf("range %s %s", appt.Starts(), appt.Ends())
	}
	lines := appt.Lines()
	if len(lines) != 2 || lines[0].Name() != "Haircut" || lines[1].Name() != "Color" {
		t.Fatalf("order %+v", lines)
	}
	lines[0].name = "Changed"
	if appt.Lines()[0].Name() != "Haircut" {
		t.Fatal("Lines returned the stored slice")
	}

	repeated := mustVisit(t, []Line{haircut, same}, start)
	if repeated.Duration() != 90 || repeated.PriceMinor() != 5000 || len(repeated.Lines()) != 2 {
		t.Fatal("a repeated service did not count twice")
	}
	if repeated.ServiceIDs()[0] != haircut.serviceID || len(repeated.ServiceIDs()) != 1 {
		t.Fatal("distinct ids collapsed the stored lines")
	}

	ten := make([]Line, 10)
	for i := range ten {
		ten[i] = haircut
	}
	if _, err := NewAppointment(id(), business(), location(), professional(), client(), ten, "USD", start, "UTC"); err != nil {
		t.Fatal(err)
	}
}

func TestNewAppointmentRejectsABadSequence(t *testing.T) {
	start := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	good := line(t, "Haircut", 45, 2500)
	blank := good
	blank.name = ""
	short := good
	short.duration = 4
	long := good
	long.duration = 481
	negative := good
	negative.priceMinor = -1
	missing := good
	missing.serviceID = platform.ServiceID{}
	eleven := make([]Line, 11)
	for i := range eleven {
		eleven[i] = good
	}
	cases := [][]Line{nil, {}, eleven, {blank}, {short}, {long}, {negative}, {missing}}
	for _, lines := range cases {
		if _, err := NewAppointment(id(), business(), location(), professional(), client(), lines, "USD", start, "UTC"); err != ErrInvalid {
			t.Fatalf("lines %+v err %v", lines, err)
		}
	}
}

func TestMoveKeepsCopiedLines(t *testing.T) {
	start := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	appt := mustVisit(t, []Line{line(t, "Haircut", 45, 2500), line(t, "Color", 90, 8000)}, start)
	nextStart := start.Add(2 * time.Hour)
	moved, err := appt.Move(location(), professional(), nextStart, "UTC", start.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(moved.Lines()) != 2 || moved.Lines()[0].Name() != "Haircut" || moved.Lines()[1].PriceMinor() != 8000 {
		t.Fatalf("lines %+v", moved.Lines())
	}
	if !moved.Ends().Equal(nextStart.Add(135 * time.Minute)) {
		t.Fatalf("end %s", moved.Ends())
	}
}

func TestLoadAppointmentKeepsStoredLines(t *testing.T) {
	start := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	stored := LoadLine(platform.ServiceID{15: 4}, "Legacy", 3, 100)
	appt := LoadAppointment(id(), business(), location(), professional(), client(), []Line{stored}, "USD", start, start.Add(3*time.Minute), "UTC", statusBooked, nil)
	if appt.Lines()[0].Duration() != 3 || appt.ServiceName() != "Legacy" {
		t.Fatalf("rechecked stored line %+v", appt.Lines())
	}
	if _, err := NewLine(stored.ServiceID(), stored.Name(), stored.Duration(), stored.PriceMinor()); err == nil {
		t.Fatal("confirmation accepted a duration outside 5 to 480")
	}
}

func TestAppointmentFieldsStayPrivate(t *testing.T) {
	for _, typ := range []reflect.Type{reflect.TypeOf(Appointment{}), reflect.TypeOf(Line{})} {
		for i := 0; i < typ.NumField(); i++ {
			if typ.Field(i).IsExported() {
				t.Fatalf("%s.%s is exported", typ.Name(), typ.Field(i).Name)
			}
		}
		for i := 0; i < typ.NumMethod(); i++ {
			name := typ.Method(i).Name
			if strings.Contains(name, "Add") || strings.Contains(name, "Remove") || strings.Contains(name, "Reorder") {
				t.Fatalf("%s has %s", typ.Name(), name)
			}
		}
	}
}

func line(t *testing.T, name string, duration int, price int64) Line {
	t.Helper()
	serviceID, err := platform.NewServiceID(platform.RandomGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	value, err := NewLine(serviceID, name, duration, price)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func mustVisit(t *testing.T, lines []Line, start time.Time) Appointment {
	t.Helper()
	appt, err := NewAppointment(id(), business(), location(), professional(), client(), lines, "USD", start, "UTC")
	if err != nil {
		t.Fatal(err)
	}
	return appt
}

func id() platform.AppointmentID {
	value, _ := platform.NewAppointmentID(platform.RandomGenerator{})
	return value
}

func business() platform.BusinessID {
	value, _ := platform.NewBusinessID(platform.RandomGenerator{})
	return value
}

func location() platform.LocationID {
	value, _ := platform.NewLocationID(platform.RandomGenerator{})
	return value
}

func professional() platform.ProfessionalID {
	value, _ := platform.NewProfessionalID(platform.RandomGenerator{})
	return value
}

func client() platform.AccountID {
	value, _ := platform.NewAccountID(platform.RandomGenerator{})
	return value
}
