package catalog

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"

	"seve/internal/catalog"
	"seve/internal/platform"
	"seve/internal/postgres"
	"seve/internal/scheduling"
)

// Reader satisfies scheduling.CatalogReader from the catalog tables.
type Reader struct {
	repo *Repository
}

// NewReader returns a catalog reader for scheduling.
func NewReader(pool *pgxpool.Pool) *Reader {
	return &Reader{repo: New(pool)}
}

var _ scheduling.CatalogReader = (*Reader)(nil)

// Business loads one business.
func (r *Reader) Business(ctx context.Context, id platform.BusinessID) (scheduling.BusinessView, error) {
	business, err := scanBusiness(r.repo.pool.QueryRow(ctx, businessSelect+` WHERE id = $1`, postgres.UUID(id)))
	if err != nil {
		return scheduling.BusinessView{}, mapNotFound(err)
	}
	return businessView(business), nil
}

// BusinessByOwner loads the business owned by an account.
func (r *Reader) BusinessByOwner(ctx context.Context, owner platform.AccountID) (scheduling.BusinessView, error) {
	business, _, err := r.repo.BusinessByOwner(ctx, owner)
	if err != nil {
		return scheduling.BusinessView{}, mapNotFound(err)
	}
	return businessView(business), nil
}

// Location loads one location and its hours.
func (r *Reader) Location(ctx context.Context, id platform.LocationID) (scheduling.LocationView, error) {
	location, err := r.repo.GetLocation(ctx, id)
	if err != nil {
		return scheduling.LocationView{}, mapNotFound(err)
	}
	return locationView(location), nil
}

// Service loads one menu item.
func (r *Reader) Service(ctx context.Context, id platform.ServiceID) (scheduling.ServiceView, error) {
	item, err := r.repo.GetService(ctx, id)
	if err != nil {
		return scheduling.ServiceView{}, mapNotFound(err)
	}
	return serviceView(item), nil
}

// Professionals loads the staff of one business.
func (r *Reader) Professionals(ctx context.Context, businessID platform.BusinessID) ([]scheduling.ProfessionalView, error) {
	people, err := r.repo.ListProfessionals(ctx, businessID)
	if err != nil {
		return nil, err
	}
	return professionalViews(people), nil
}

// ProfessionalsByEmail loads every professional row with that email.
func (r *Reader) ProfessionalsByEmail(ctx context.Context, email string) ([]scheduling.ProfessionalView, error) {
	people, err := r.repo.professionals(ctx, `email = $1`, email)
	if err != nil {
		return nil, err
	}
	return professionalViews(people), nil
}

func mapNotFound(err error) error {
	if errors.Is(err, catalog.ErrNotFound) {
		return scheduling.ErrNotFound
	}
	return err
}

func businessView(business catalog.Business) scheduling.BusinessView {
	return scheduling.BusinessView{
		ID: business.ID(), OwnerID: business.OwnerID(), Name: business.Name(),
		Accepting: business.Accepting(), Cancellation: business.CancellationNotice(),
		Minimum: business.MinimumNotice(), Currency: business.Currency(),
	}
}

func locationView(location catalog.Location) scheduling.LocationView {
	hours := location.Hours()
	viewHours := make([]scheduling.Hour, len(hours))
	for i, hour := range hours {
		viewHours[i] = scheduling.Hour{Weekday: hour.Weekday, Opens: hour.Opens, Closes: hour.Closes}
	}
	return scheduling.LocationView{
		ID: location.ID(), BusinessID: location.BusinessID(), Name: location.Name(),
		Address: location.Address(), City: location.City(), TimeZone: location.TimeZone(),
		Phone: location.Phone(), State: location.State(), Hours: viewHours,
	}
}

func serviceView(item catalog.MenuItem) scheduling.ServiceView {
	return scheduling.ServiceView{
		ID: item.ID(), BusinessID: item.BusinessID(), Name: item.Name(),
		Duration: item.Duration(), PriceMinor: item.PriceMinor(), Currency: item.Currency(), State: item.State(),
	}
}

func professionalViews(people []catalog.Professional) []scheduling.ProfessionalView {
	out := make([]scheduling.ProfessionalView, len(people))
	for i, person := range people {
		assignments := person.Assignments()
		views := make([]scheduling.AssignmentView, len(assignments))
		for j, assignment := range assignments {
			hours := make([]scheduling.Hour, len(assignment.Hours))
			for k, hour := range assignment.Hours {
				hours[k] = scheduling.Hour{Weekday: hour.Weekday, Opens: hour.Opens, Closes: hour.Closes}
			}
			views[j] = scheduling.AssignmentView{LocationID: assignment.LocationID, Hours: hours}
		}
		out[i] = scheduling.ProfessionalView{
			ID: person.ID(), BusinessID: person.BusinessID(), Name: person.Name(), Email: person.Email(),
			State: person.State(), ServiceIDs: person.ServiceIDs(), Assignments: views,
		}
	}
	return out
}
