package catalog

import (
	"strings"

	"seve/internal/platform"
)

// Location is one place a business operates.
type Location struct {
	id         platform.LocationID
	businessID platform.BusinessID
	name       string
	address    string
	city       string
	timeZone   string
	phone      string
	state      string
	hours      []Hour
}

// NewLocation creates an active location.
func NewLocation(id platform.LocationID, businessID platform.BusinessID, name, address, city, zone, phone string, hours []Hour) (Location, error) {
	name = strings.TrimSpace(name)
	address = strings.TrimSpace(address)
	city = strings.TrimSpace(city)
	phone = strings.TrimSpace(phone)
	if name == "" || address == "" || city == "" || phone == "" {
		return Location{}, ErrInvalid
	}
	if err := validZone(zone); err != nil {
		return Location{}, err
	}
	if err := validateHours(hours); err != nil {
		return Location{}, err
	}
	return Location{
		id: id, businessID: businessID, name: name, address: address, city: city,
		timeZone: zone, phone: phone, state: "active", hours: copyHours(hours),
	}, nil
}

// LoadLocation rebuilds a stored location.
func LoadLocation(id platform.LocationID, businessID platform.BusinessID, name, address, city, zone, phone, state string, hours []Hour) Location {
	return Location{
		id: id, businessID: businessID, name: name, address: address, city: city,
		timeZone: zone, phone: phone, state: state, hours: copyHours(hours),
	}
}

func (l Location) ID() platform.LocationID         { return l.id }
func (l Location) BusinessID() platform.BusinessID { return l.businessID }
func (l Location) Name() string                    { return l.name }
func (l Location) Address() string                 { return l.address }
func (l Location) City() string                    { return l.city }
func (l Location) TimeZone() string                { return l.timeZone }
func (l Location) Phone() string                   { return l.phone }
func (l Location) State() string                   { return l.state }
func (l Location) Hours() []Hour                   { return copyHours(l.hours) }

// Update replaces editable location fields.
func (l Location) Update(name, address, city, zone, phone string, hours []Hour, state string) (Location, error) {
	next, err := NewLocation(l.id, l.businessID, name, address, city, zone, phone, hours)
	if err != nil {
		return Location{}, err
	}
	if state == "" {
		state = l.state
	}
	if state != "active" && state != "paused" && state != "retired" {
		return Location{}, ErrInvalid
	}
	next.state = state
	return next, nil
}
