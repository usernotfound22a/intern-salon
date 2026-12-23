package catalog

import (
	"strings"

	"seve/internal/platform"
)

// Assignment ties a professional to one location and that location's hours.
type Assignment struct {
	LocationID platform.LocationID
	Hours      []Hour
}

// Professional performs services at assigned locations.
type Professional struct {
	id         platform.ProfessionalID
	businessID platform.BusinessID
	name       string
	email      string
	state      string
	services   []platform.ServiceID
	assigned   []Assignment
}

// NewProfessional creates an active professional.
func NewProfessional(id platform.ProfessionalID, businessID platform.BusinessID, name, email string, services []platform.ServiceID, assigned []Assignment) (Professional, error) {
	name = strings.TrimSpace(name)
	email = strings.ToLower(strings.TrimSpace(email))
	if name == "" || len(services) == 0 || len(assigned) == 0 {
		return Professional{}, ErrInvalid
	}
	for _, assignment := range assigned {
		if err := validateHours(assignment.Hours); err != nil {
			return Professional{}, err
		}
	}
	return Professional{
		id: id, businessID: businessID, name: name, email: email, state: "active",
		services: append([]platform.ServiceID(nil), services...),
		assigned: copyAssignments(assigned),
	}, nil
}

// LoadProfessional rebuilds a stored professional.
func LoadProfessional(id platform.ProfessionalID, businessID platform.BusinessID, name, email, state string, services []platform.ServiceID, assigned []Assignment) Professional {
	return Professional{
		id: id, businessID: businessID, name: name, email: email, state: state,
		services: append([]platform.ServiceID(nil), services...),
		assigned: copyAssignments(assigned),
	}
}

func (p Professional) ID() platform.ProfessionalID     { return p.id }
func (p Professional) BusinessID() platform.BusinessID { return p.businessID }
func (p Professional) Name() string                    { return p.name }
func (p Professional) Email() string                   { return p.email }
func (p Professional) State() string                   { return p.state }
func (p Professional) ServiceIDs() []platform.ServiceID {
	return append([]platform.ServiceID(nil), p.services...)
}
func (p Professional) Assignments() []Assignment { return copyAssignments(p.assigned) }

// Update replaces services, assignments, email, and optionally state.
func (p Professional) Update(name, email string, services []platform.ServiceID, assigned []Assignment, state string) (Professional, error) {
	next, err := NewProfessional(p.id, p.businessID, name, email, services, assigned)
	if err != nil {
		return Professional{}, err
	}
	if state == "" {
		state = p.state
	}
	if state != "active" && state != "inactive" {
		return Professional{}, ErrInvalid
	}
	next.state = state
	return next, nil
}

func (p Professional) Performs(id platform.ServiceID) bool {
	for _, serviceID := range p.services {
		if serviceID == id {
			return true
		}
	}
	return false
}

func copyAssignments(in []Assignment) []Assignment {
	out := make([]Assignment, len(in))
	for i, assignment := range in {
		out[i] = Assignment{LocationID: assignment.LocationID, Hours: copyHours(assignment.Hours)}
	}
	return out
}
