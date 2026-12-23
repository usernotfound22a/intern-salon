package catalog

import (
	"context"
	"errors"
	"strings"

	"seve/internal/platform"
)

// Actor is the signed-in account.
type Actor struct {
	AccountID platform.AccountID
	Email     string
}

// Repository stores catalog rows.
type Repository interface {
	CreateBusiness(ctx context.Context, business Business, location Location) error
	UpdateBusiness(ctx context.Context, business Business) error
	BusinessByOwner(ctx context.Context, owner platform.AccountID) (Business, []Location, error)
	CreateLocation(ctx context.Context, location Location) error
	UpdateLocation(ctx context.Context, location Location) error
	ListLocations(ctx context.Context, businessID platform.BusinessID) ([]Location, error)
	GetLocation(ctx context.Context, id platform.LocationID) (Location, error)
	CreateService(ctx context.Context, item MenuItem) error
	UpdateService(ctx context.Context, item MenuItem) error
	ListServices(ctx context.Context, businessID platform.BusinessID) ([]MenuItem, error)
	GetService(ctx context.Context, id platform.ServiceID) (MenuItem, error)
	CreateProfessional(ctx context.Context, professional Professional) error
	UpdateProfessional(ctx context.Context, professional Professional) error
	ListProfessionals(ctx context.Context, businessID platform.BusinessID) ([]Professional, error)
	GetProfessional(ctx context.Context, id platform.ProfessionalID) (Professional, error)
}

// Service owns catalog use cases.
type Service struct {
	repo Repository
	ids  platform.Generator
}

// NewService wires catalog use cases.
func NewService(repo Repository, ids platform.Generator) *Service {
	return &Service{repo: repo, ids: ids}
}

// CreateBusiness saves one business and its first location.
func (s *Service) CreateBusiness(ctx context.Context, owner platform.AccountID, name, description, contactEmail, currency string, location LocationInput) (Business, []Location, error) {
	if _, _, err := s.repo.BusinessByOwner(ctx, owner); err == nil {
		return Business{}, nil, ErrBusinessExists
	} else if err != nil && !errors.Is(err, ErrNotFound) {
		return Business{}, nil, err
	}
	businessID, err := platform.NewBusinessID(s.ids)
	if err != nil {
		return Business{}, nil, err
	}
	locationID, err := platform.NewLocationID(s.ids)
	if err != nil {
		return Business{}, nil, err
	}
	business, err := NewBusiness(businessID, owner, name, description, contactEmail, currency)
	if err != nil {
		return Business{}, nil, err
	}
	loc, err := NewLocation(locationID, businessID, location.Name, location.Address, location.City, location.TimeZone, location.Phone, location.Hours)
	if err != nil {
		return Business{}, nil, err
	}
	if err := s.repo.CreateBusiness(ctx, business, loc); err != nil {
		return Business{}, nil, err
	}
	return business, []Location{loc}, nil
}

// GetBusiness returns the caller's business.
func (s *Service) GetBusiness(ctx context.Context, owner platform.AccountID) (Business, []Location, error) {
	return s.repo.BusinessByOwner(ctx, owner)
}

// UpdateBusiness changes profile fields. Sending currency is refused. Location states stay as they are.
func (s *Service) UpdateBusiness(ctx context.Context, owner platform.AccountID, patch BusinessPatch) (Business, []Location, error) {
	if patch.CurrencySent {
		return Business{}, nil, ErrCurrencyFixed
	}
	business, locations, err := s.repo.BusinessByOwner(ctx, owner)
	if err != nil {
		return Business{}, nil, err
	}
	business, err = business.Update(patch.Name, patch.Description, patch.ContactEmail, patch.Accepting, patch.Cancellation, patch.Minimum)
	if err != nil {
		return Business{}, nil, err
	}
	if err := s.repo.UpdateBusiness(ctx, business); err != nil {
		return Business{}, nil, err
	}
	return business, locations, nil
}

// LocationInput is the domain input for a location.
type LocationInput struct {
	Name, Address, City, TimeZone, Phone string
	Hours                                []Hour
	State                                string
}

// BusinessPatch carries only the fields the caller sent.
type BusinessPatch struct {
	Name, Description, ContactEmail *string
	Accepting                       *bool
	Cancellation, Minimum           *int
	CurrencySent                    bool
}

// CreateLocation adds a location. Existing visits are left untouched.
func (s *Service) CreateLocation(ctx context.Context, owner platform.AccountID, in LocationInput) (Location, error) {
	business, locations, err := s.repo.BusinessByOwner(ctx, owner)
	if err != nil {
		return Location{}, err
	}
	if err := uniqueLocationName(locations, in.Name, platform.LocationID{}); err != nil {
		return Location{}, err
	}
	id, err := platform.NewLocationID(s.ids)
	if err != nil {
		return Location{}, err
	}
	location, err := NewLocation(id, business.ID(), in.Name, in.Address, in.City, in.TimeZone, in.Phone, in.Hours)
	if err != nil {
		return Location{}, err
	}
	if err := s.repo.CreateLocation(ctx, location); err != nil {
		return Location{}, err
	}
	return location, nil
}

// ListLocations returns every location, including paused and retired.
func (s *Service) ListLocations(ctx context.Context, owner platform.AccountID) ([]Location, error) {
	business, _, err := s.repo.BusinessByOwner(ctx, owner)
	if err != nil {
		return nil, err
	}
	return s.repo.ListLocations(ctx, business.ID())
}

// GetLocation returns one location owned by the caller.
func (s *Service) GetLocation(ctx context.Context, owner platform.AccountID, id platform.LocationID) (Location, error) {
	business, _, err := s.repo.BusinessByOwner(ctx, owner)
	if err != nil {
		return Location{}, err
	}
	location, err := s.repo.GetLocation(ctx, id)
	if err != nil || location.BusinessID() != business.ID() {
		return Location{}, ErrNotFound
	}
	return location, nil
}

// UpdateLocation replaces location fields. Retiring it leaves existing visits untouched.
func (s *Service) UpdateLocation(ctx context.Context, owner platform.AccountID, id platform.LocationID, in LocationInput) (Location, error) {
	current, err := s.GetLocation(ctx, owner, id)
	if err != nil {
		return Location{}, err
	}
	_, locations, err := s.repo.BusinessByOwner(ctx, owner)
	if err != nil {
		return Location{}, err
	}
	if err := uniqueLocationName(locations, in.Name, id); err != nil {
		return Location{}, err
	}
	next, err := current.Update(in.Name, in.Address, in.City, in.TimeZone, in.Phone, in.Hours, in.State)
	if err != nil {
		return Location{}, err
	}
	if err := s.repo.UpdateLocation(ctx, next); err != nil {
		return Location{}, err
	}
	return next, nil
}

// CreateService adds a menu item.
func (s *Service) CreateService(ctx context.Context, owner platform.AccountID, name, description string, duration int, price int64) (MenuItem, error) {
	business, _, err := s.repo.BusinessByOwner(ctx, owner)
	if err != nil {
		return MenuItem{}, err
	}
	id, err := platform.NewServiceID(s.ids)
	if err != nil {
		return MenuItem{}, err
	}
	item, err := NewMenuItem(id, business.ID(), name, description, business.Currency(), duration, price)
	if err != nil {
		return MenuItem{}, err
	}
	if err := s.repo.CreateService(ctx, item); err != nil {
		return MenuItem{}, err
	}
	return item, nil
}

// ListServices returns the menu.
func (s *Service) ListServices(ctx context.Context, owner platform.AccountID) ([]MenuItem, error) {
	business, _, err := s.repo.BusinessByOwner(ctx, owner)
	if err != nil {
		return nil, err
	}
	return s.repo.ListServices(ctx, business.ID())
}

// GetService returns one menu item.
func (s *Service) GetService(ctx context.Context, owner platform.AccountID, id platform.ServiceID) (MenuItem, error) {
	business, _, err := s.repo.BusinessByOwner(ctx, owner)
	if err != nil {
		return MenuItem{}, err
	}
	item, err := s.repo.GetService(ctx, id)
	if err != nil || item.BusinessID() != business.ID() {
		return MenuItem{}, ErrNotFound
	}
	return item, nil
}

// UpdateService edits a menu item. Existing visits are not changed here.
func (s *Service) UpdateService(ctx context.Context, owner platform.AccountID, id platform.ServiceID, name, description string, duration int, price int64, state string) (MenuItem, error) {
	current, err := s.GetService(ctx, owner, id)
	if err != nil {
		return MenuItem{}, err
	}
	next, err := current.Update(name, description, duration, price, state)
	if err != nil {
		return MenuItem{}, err
	}
	if err := s.repo.UpdateService(ctx, next); err != nil {
		return MenuItem{}, err
	}
	return next, nil
}

// ProfessionalInput is the domain input for a professional.
type ProfessionalInput struct {
	Name       string
	Email      string
	ServiceIDs []platform.ServiceID
	Assigned   []Assignment
	State      string
}

// CreateProfessional adds a professional after checking services and locations belong to the business.
func (s *Service) CreateProfessional(ctx context.Context, owner platform.AccountID, in ProfessionalInput) (Professional, error) {
	business, _, err := s.repo.BusinessByOwner(ctx, owner)
	if err != nil {
		return Professional{}, err
	}
	if err := s.sameBusiness(ctx, business.ID(), in); err != nil {
		return Professional{}, err
	}
	id, err := platform.NewProfessionalID(s.ids)
	if err != nil {
		return Professional{}, err
	}
	professional, err := NewProfessional(id, business.ID(), in.Name, in.Email, in.ServiceIDs, in.Assigned)
	if err != nil {
		return Professional{}, err
	}
	if err := s.uniqueEmail(ctx, business.ID(), professional.Email(), id); err != nil {
		return Professional{}, err
	}
	if err := s.repo.CreateProfessional(ctx, professional); err != nil {
		return Professional{}, err
	}
	return professional, nil
}

// ListProfessionals returns the team.
func (s *Service) ListProfessionals(ctx context.Context, owner platform.AccountID) ([]Professional, error) {
	business, _, err := s.repo.BusinessByOwner(ctx, owner)
	if err != nil {
		return nil, err
	}
	return s.repo.ListProfessionals(ctx, business.ID())
}

// GetProfessional returns one professional.
func (s *Service) GetProfessional(ctx context.Context, owner platform.AccountID, id platform.ProfessionalID) (Professional, error) {
	business, _, err := s.repo.BusinessByOwner(ctx, owner)
	if err != nil {
		return Professional{}, err
	}
	professional, err := s.repo.GetProfessional(ctx, id)
	if err != nil || professional.BusinessID() != business.ID() {
		return Professional{}, ErrNotFound
	}
	return professional, nil
}

// UpdateProfessional replaces team fields. Deactivation leaves existing visits untouched.
func (s *Service) UpdateProfessional(ctx context.Context, owner platform.AccountID, id platform.ProfessionalID, in ProfessionalInput) (Professional, error) {
	current, err := s.GetProfessional(ctx, owner, id)
	if err != nil {
		return Professional{}, err
	}
	if err := s.sameBusiness(ctx, current.BusinessID(), in); err != nil {
		return Professional{}, err
	}
	next, err := current.Update(in.Name, in.Email, in.ServiceIDs, in.Assigned, in.State)
	if err != nil {
		return Professional{}, err
	}
	if err := s.uniqueEmail(ctx, current.BusinessID(), next.Email(), id); err != nil {
		return Professional{}, err
	}
	if err := s.repo.UpdateProfessional(ctx, next); err != nil {
		return Professional{}, err
	}
	return next, nil
}

func (s *Service) sameBusiness(ctx context.Context, businessID platform.BusinessID, in ProfessionalInput) error {
	for _, id := range in.ServiceIDs {
		item, err := s.repo.GetService(ctx, id)
		if err != nil || item.BusinessID() != businessID {
			return ErrNotFound
		}
	}
	for _, assignment := range in.Assigned {
		location, err := s.repo.GetLocation(ctx, assignment.LocationID)
		if err != nil || location.BusinessID() != businessID {
			return ErrNotFound
		}
	}
	return nil
}

func (s *Service) uniqueEmail(ctx context.Context, businessID platform.BusinessID, email string, self platform.ProfessionalID) error {
	if email == "" {
		return nil
	}
	people, err := s.repo.ListProfessionals(ctx, businessID)
	if err != nil {
		return err
	}
	for _, person := range people {
		if person.ID() != self && person.Email() == email {
			return ErrInvalid
		}
	}
	return nil
}

func uniqueLocationName(locations []Location, name string, self platform.LocationID) error {
	name = strings.TrimSpace(name)
	for _, location := range locations {
		if location.ID() != self && strings.EqualFold(location.Name(), name) {
			return ErrInvalid
		}
	}
	return nil
}
