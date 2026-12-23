package catalog

import (
	"context"
	"sync"

	"seve/internal/platform"
)

// MemRepository is a handwritten in-memory catalog store.
type MemRepository struct {
	mu            sync.Mutex
	businesses    map[platform.BusinessID]Business
	owner         map[platform.AccountID]platform.BusinessID
	locations     map[platform.LocationID]Location
	services      map[platform.ServiceID]MenuItem
	professionals map[platform.ProfessionalID]Professional
}

// NewMemRepository returns an empty catalog.
func NewMemRepository() *MemRepository {
	return &MemRepository{
		businesses:    map[platform.BusinessID]Business{},
		owner:         map[platform.AccountID]platform.BusinessID{},
		locations:     map[platform.LocationID]Location{},
		services:      map[platform.ServiceID]MenuItem{},
		professionals: map[platform.ProfessionalID]Professional{},
	}
}

var _ Repository = (*MemRepository)(nil)

func (m *MemRepository) CreateBusiness(_ context.Context, business Business, location Location) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.owner[business.OwnerID()]; ok {
		return ErrBusinessExists
	}
	m.businesses[business.ID()] = business
	m.owner[business.OwnerID()] = business.ID()
	m.locations[location.ID()] = location
	return nil
}

func (m *MemRepository) UpdateBusiness(_ context.Context, business Business) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.businesses[business.ID()]; !ok {
		return ErrNotFound
	}
	m.businesses[business.ID()] = business
	return nil
}

func (m *MemRepository) BusinessByOwner(_ context.Context, owner platform.AccountID) (Business, []Location, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.owner[owner]
	if !ok {
		return Business{}, nil, ErrNotFound
	}
	return m.businesses[id], m.locationsFor(id), nil
}

func (m *MemRepository) locationsFor(id platform.BusinessID) []Location {
	var out []Location
	for _, location := range m.locations {
		if location.BusinessID() == id {
			out = append(out, location)
		}
	}
	return out
}

func (m *MemRepository) CreateLocation(_ context.Context, location Location) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.locations[location.ID()] = location
	return nil
}

func (m *MemRepository) UpdateLocation(_ context.Context, location Location) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.locations[location.ID()] = location
	return nil
}

func (m *MemRepository) ListLocations(_ context.Context, businessID platform.BusinessID) ([]Location, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.locationsFor(businessID), nil
}

func (m *MemRepository) GetLocation(_ context.Context, id platform.LocationID) (Location, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	location, ok := m.locations[id]
	if !ok {
		return Location{}, ErrNotFound
	}
	return location, nil
}

func (m *MemRepository) CreateService(_ context.Context, item MenuItem) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.services[item.ID()] = item
	return nil
}

func (m *MemRepository) UpdateService(_ context.Context, item MenuItem) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.services[item.ID()] = item
	return nil
}

func (m *MemRepository) ListServices(_ context.Context, businessID platform.BusinessID) ([]MenuItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []MenuItem
	for _, item := range m.services {
		if item.BusinessID() == businessID {
			out = append(out, item)
		}
	}
	return out, nil
}

func (m *MemRepository) GetService(_ context.Context, id platform.ServiceID) (MenuItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := m.services[id]
	if !ok {
		return MenuItem{}, ErrNotFound
	}
	return item, nil
}

func (m *MemRepository) CreateProfessional(_ context.Context, professional Professional) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.professionals[professional.ID()] = professional
	return nil
}

func (m *MemRepository) UpdateProfessional(_ context.Context, professional Professional) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.professionals[professional.ID()] = professional
	return nil
}

func (m *MemRepository) ListProfessionals(_ context.Context, businessID platform.BusinessID) ([]Professional, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Professional
	for _, professional := range m.professionals {
		if professional.BusinessID() == businessID {
			out = append(out, professional)
		}
	}
	return out, nil
}

func (m *MemRepository) GetProfessional(_ context.Context, id platform.ProfessionalID) (Professional, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	professional, ok := m.professionals[id]
	if !ok {
		return Professional{}, ErrNotFound
	}
	return professional, nil
}
