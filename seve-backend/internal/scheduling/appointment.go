package scheduling

import (
	"fmt"
	"time"

	"seve/internal/platform"
)

// Line is one service copied onto a visit at confirmation.
type Line struct {
	serviceID  platform.ServiceID
	name       string
	duration   int
	priceMinor int64
}

// NewLine copies one service onto a visit. Duration is 5 to 480 minutes.
func NewLine(serviceID platform.ServiceID, name string, duration int, price int64) (Line, error) {
	if serviceID.IsZero() || name == "" || duration < 5 || duration > 480 || price < 0 {
		return Line{}, ErrInvalid
	}
	return Line{serviceID: serviceID, name: name, duration: duration, priceMinor: price}, nil
}

// LoadLine rebuilds a stored line without repeating confirmation checks.
func LoadLine(serviceID platform.ServiceID, name string, duration int, price int64) Line {
	return Line{serviceID: serviceID, name: name, duration: duration, priceMinor: price}
}

func (l Line) ServiceID() platform.ServiceID { return l.serviceID }
func (l Line) Name() string                  { return l.name }
func (l Line) Duration() int                 { return l.duration }
func (l Line) PriceMinor() int64             { return l.priceMinor }

// Appointment is one reserved visit.
type Appointment struct {
	id             platform.AppointmentID
	businessID     platform.BusinessID
	locationID     platform.LocationID
	professionalID platform.ProfessionalID
	clientID       platform.AccountID
	lines          []Line
	currency       string
	starts         time.Time
	ends           time.Time
	timeZone       string
	status         string
	startAgreedAt  *time.Time
}

// NewAppointment creates a booked visit. The end is the start plus the copied durations.
func NewAppointment(id platform.AppointmentID, business platform.BusinessID, location platform.LocationID, professional platform.ProfessionalID, client platform.AccountID, lines []Line, currency string, starts time.Time, zone string) (Appointment, error) {
	if currency == "" || zone == "" || id.IsZero() || business.IsZero() || location.IsZero() || professional.IsZero() || client.IsZero() || starts.IsZero() {
		return Appointment{}, ErrInvalid
	}
	if len(lines) < 1 || len(lines) > 10 {
		return Appointment{}, ErrInvalid
	}
	copied := make([]Line, len(lines))
	for i, line := range lines {
		if _, err := NewLine(line.serviceID, line.name, line.duration, line.priceMinor); err != nil {
			return Appointment{}, ErrInvalid
		}
		copied[i] = line
	}
	ends := starts.Add(time.Duration(durationOf(copied)) * time.Minute)
	return Appointment{
		id: id, businessID: business, locationID: location, professionalID: professional, clientID: client,
		lines: copied, currency: currency, starts: starts, ends: ends, timeZone: zone, status: statusBooked,
	}, nil
}

// LoadAppointment rebuilds a stored visit without repeating confirmation checks.
func LoadAppointment(id platform.AppointmentID, business platform.BusinessID, location platform.LocationID, professional platform.ProfessionalID, client platform.AccountID, lines []Line, currency string, starts, ends time.Time, zone, status string, agreed *time.Time) Appointment {
	copied := append([]Line(nil), lines...)
	return Appointment{
		id: id, businessID: business, locationID: location, professionalID: professional, clientID: client,
		lines: copied, currency: currency, starts: starts, ends: ends, timeZone: zone, status: status, startAgreedAt: agreedCopy(agreed),
	}
}

func (a Appointment) ID() platform.AppointmentID              { return a.id }
func (a Appointment) BusinessID() platform.BusinessID         { return a.businessID }
func (a Appointment) LocationID() platform.LocationID         { return a.locationID }
func (a Appointment) ProfessionalID() platform.ProfessionalID { return a.professionalID }
func (a Appointment) ClientID() platform.AccountID            { return a.clientID }
func (a Appointment) ServiceID() platform.ServiceID {
	if len(a.lines) == 0 {
		return platform.ServiceID{}
	}
	return a.lines[0].serviceID
}
func (a Appointment) ServiceName() string {
	if len(a.lines) == 0 {
		return ""
	}
	return a.lines[0].name
}
func (a Appointment) Duration() int     { return durationOf(a.lines) }
func (a Appointment) PriceMinor() int64 { return priceOf(a.lines) }
func (a Appointment) Currency() string  { return a.currency }
func (a Appointment) Starts() time.Time { return a.starts }
func (a Appointment) Ends() time.Time   { return a.ends }
func (a Appointment) TimeZone() string  { return a.timeZone }
func (a Appointment) Status() string    { return a.status }

// Lines returns a copy of the stored sequence.
func (a Appointment) Lines() []Line {
	return append([]Line(nil), a.lines...)
}

// ServiceIDs returns each distinct service id in line order.
func (a Appointment) ServiceIDs() []platform.ServiceID {
	seen := map[platform.ServiceID]bool{}
	out := make([]platform.ServiceID, 0, len(a.lines))
	for _, line := range a.lines {
		if seen[line.serviceID] {
			continue
		}
		seen[line.serviceID] = true
		out = append(out, line.serviceID)
	}
	return out
}

func durationOf(lines []Line) int {
	total := 0
	for _, line := range lines {
		total += line.duration
	}
	return total
}

func priceOf(lines []Line) int64 {
	var total int64
	for _, line := range lines {
		total += line.priceMinor
	}
	return total
}

func agreedCopy(agreed *time.Time) *time.Time {
	if agreed == nil {
		return nil
	}
	instant := agreed.UTC()
	return &instant
}

// StartAgreedAt reports when the current start was agreed. Nil means the visit predates reminders.
func (a Appointment) StartAgreedAt() *time.Time {
	return agreedCopy(a.startAgreedAt)
}

func (a Appointment) agree(at time.Time) Appointment {
	a.startAgreedAt = agreedCopy(&at)
	return a
}

// Move returns a booked visit at a new time, professional, or location.
// The agreement clock is stored only when the absolute start instant changes.
func (a Appointment) Move(location platform.LocationID, professional platform.ProfessionalID, starts time.Time, zone string, now time.Time) (Appointment, error) {
	if a.status != statusBooked {
		return Appointment{}, ErrStatusFinal
	}
	if !starts.UTC().Equal(a.starts.UTC()) {
		a.startAgreedAt = agreedCopy(&now)
	}
	a.locationID = location
	a.professionalID = professional
	a.starts = starts
	a.ends = starts.Add(time.Duration(a.Duration()) * time.Minute)
	a.timeZone = zone
	return a, nil
}

// CancelByClient records an on-time or late cancellation before the start.
func (a Appointment) CancelByClient(now time.Time, notice time.Duration) (Appointment, error) {
	if a.status != statusBooked {
		return Appointment{}, fmt.Errorf("status is final: %w", ErrStatusFinal)
	}
	if !now.Before(a.starts) {
		return Appointment{}, fmt.Errorf("visit already started: %w", ErrStatusFinal)
	}
	cutoff := a.starts.Add(-notice)
	if now.After(cutoff) {
		a.status = statusLate
	} else {
		a.status = statusOnTime
	}
	return a, nil
}

// CancelByBusiness records a business cancellation before the start.
func (a Appointment) CancelByBusiness(now time.Time) (Appointment, error) {
	if a.status != statusBooked {
		return Appointment{}, fmt.Errorf("status is final: %w", ErrStatusFinal)
	}
	if !now.Before(a.starts) {
		return Appointment{}, fmt.Errorf("visit already started: %w", ErrStatusFinal)
	}
	a.status = statusByBusiness
	return a, nil
}

// Complete marks a started visit completed.
func (a Appointment) Complete(now time.Time) (Appointment, error) {
	if a.status != statusBooked {
		return Appointment{}, fmt.Errorf("status is final: %w", ErrStatusFinal)
	}
	if now.Before(a.starts) {
		return Appointment{}, fmt.Errorf("visit has not started: %w", ErrNotStarted)
	}
	a.status = statusCompleted
	return a, nil
}

// NoShow marks a started visit as a no-show.
func (a Appointment) NoShow(now time.Time) (Appointment, error) {
	if a.status != statusBooked {
		return Appointment{}, fmt.Errorf("status is final: %w", ErrStatusFinal)
	}
	if now.Before(a.starts) {
		return Appointment{}, fmt.Errorf("visit has not started: %w", ErrNotStarted)
	}
	a.status = statusNoShow
	return a, nil
}
