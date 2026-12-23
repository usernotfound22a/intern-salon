package catalog

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"seve/internal/catalog"
	"seve/internal/platform"
	"seve/internal/postgres"
)

// Repository stores businesses, locations, services, and professionals.
type Repository struct {
	pool *pgxpool.Pool
}

// New returns a catalog repository.
func New(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ catalog.Repository = (*Repository)(nil)

type execer interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// CreateBusiness inserts the business and its first location in one transaction.
func (r *Repository) CreateBusiness(ctx context.Context, business catalog.Business, location catalog.Location) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("create business: %w", err)
	}
	defer tx.Rollback(ctx)
	if err := insertBusiness(ctx, tx, business); err != nil {
		return err
	}
	if err := insertLocation(ctx, tx, location); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("create business: %w", err)
	}
	return nil
}

// UpdateBusiness saves business fields. Currency is not written.
func (r *Repository) UpdateBusiness(ctx context.Context, business catalog.Business) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE businesses
		SET name = $2, description = $3, contact_email = $4, accepting = $5,
		    cancellation_notice_minutes = $6, minimum_notice_minutes = $7
		WHERE id = $1`,
		postgres.UUID(business.ID()), business.Name(), business.Description(), business.ContactEmail(),
		business.Accepting(), business.CancellationNotice(), business.MinimumNotice())
	if err != nil {
		return fmt.Errorf("update business: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return catalog.ErrNotFound
	}
	return nil
}

// BusinessByOwner returns the owner's business and its locations.
func (r *Repository) BusinessByOwner(ctx context.Context, owner platform.AccountID) (catalog.Business, []catalog.Location, error) {
	business, err := scanBusiness(r.pool.QueryRow(ctx, businessSelect+` WHERE owner_account_id = $1`, postgres.UUID(owner)))
	if err != nil {
		return catalog.Business{}, nil, err
	}
	locations, err := r.locations(ctx, r.pool, `business_id = $1`, postgres.UUID(business.ID()))
	if err != nil {
		return catalog.Business{}, nil, err
	}
	return business, locations, nil
}

// CreateLocation inserts a location and its hours.
func (r *Repository) CreateLocation(ctx context.Context, location catalog.Location) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("create location: %w", err)
	}
	defer tx.Rollback(ctx)
	if err := insertLocation(ctx, tx, location); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// UpdateLocation replaces location fields and hours.
func (r *Repository) UpdateLocation(ctx context.Context, location catalog.Location) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("update location: %w", err)
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `
		UPDATE locations
		SET name = $2, address = $3, city = $4, time_zone = $5, phone = $6, state = $7
		WHERE id = $1`,
		postgres.UUID(location.ID()), location.Name(), location.Address(), location.City(), location.TimeZone(), location.Phone(), location.State())
	if err != nil {
		if postgres.SQLState(err) == "23505" {
			return catalog.ErrInvalid
		}
		return fmt.Errorf("update location: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return catalog.ErrNotFound
	}
	if _, err := tx.Exec(ctx, `DELETE FROM location_hours WHERE location_id = $1`, postgres.UUID(location.ID())); err != nil {
		return fmt.Errorf("update location: %w", err)
	}
	if err := insertHours(ctx, tx, location.ID(), location.Hours()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ListLocations returns every location of a business.
func (r *Repository) ListLocations(ctx context.Context, businessID platform.BusinessID) ([]catalog.Location, error) {
	return r.locations(ctx, r.pool, `business_id = $1`, postgres.UUID(businessID))
}

// GetLocation returns one location.
func (r *Repository) GetLocation(ctx context.Context, id platform.LocationID) (catalog.Location, error) {
	rows, err := r.locations(ctx, r.pool, `id = $1`, postgres.UUID(id))
	if err != nil {
		return catalog.Location{}, err
	}
	if len(rows) == 0 {
		return catalog.Location{}, catalog.ErrNotFound
	}
	return rows[0], nil
}

// CreateService inserts a menu item.
func (r *Repository) CreateService(ctx context.Context, item catalog.MenuItem) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO services (id, business_id, name, description, duration_minutes, price_minor, currency, state)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		postgres.UUID(item.ID()), postgres.UUID(item.BusinessID()), item.Name(), item.Description(),
		item.Duration(), item.PriceMinor(), item.Currency(), item.State())
	if err != nil {
		return fmt.Errorf("create service: %w", err)
	}
	return nil
}

// UpdateService saves a menu item.
func (r *Repository) UpdateService(ctx context.Context, item catalog.MenuItem) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE services
		SET name = $2, description = $3, duration_minutes = $4, price_minor = $5, state = $6
		WHERE id = $1`,
		postgres.UUID(item.ID()), item.Name(), item.Description(), item.Duration(), item.PriceMinor(), item.State())
	if err != nil {
		return fmt.Errorf("update service: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return catalog.ErrNotFound
	}
	return nil
}

// ListServices returns the business menu.
func (r *Repository) ListServices(ctx context.Context, businessID platform.BusinessID) ([]catalog.MenuItem, error) {
	return r.services(ctx, `business_id = $1`, postgres.UUID(businessID))
}

// GetService returns one menu item.
func (r *Repository) GetService(ctx context.Context, id platform.ServiceID) (catalog.MenuItem, error) {
	rows, err := r.services(ctx, `id = $1`, postgres.UUID(id))
	if err != nil {
		return catalog.MenuItem{}, err
	}
	if len(rows) == 0 {
		return catalog.MenuItem{}, catalog.ErrNotFound
	}
	return rows[0], nil
}

// CreateProfessional inserts a professional and their services and assignments.
func (r *Repository) CreateProfessional(ctx context.Context, professional catalog.Professional) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("create professional: %w", err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `INSERT INTO professionals (id, business_id, name, email, state) VALUES ($1, $2, $3, $4, $5)`,
		postgres.UUID(professional.ID()), postgres.UUID(professional.BusinessID()), professional.Name(), nullEmail(professional.Email()), professional.State())
	if err != nil {
		if postgres.SQLState(err) == "23505" {
			return catalog.ErrInvalid
		}
		return fmt.Errorf("create professional: %w", err)
	}
	if err := replaceProfessionalChildren(ctx, tx, professional); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// UpdateProfessional replaces a professional and their links.
func (r *Repository) UpdateProfessional(ctx context.Context, professional catalog.Professional) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("update professional: %w", err)
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE professionals SET name = $2, email = $3, state = $4 WHERE id = $1`,
		postgres.UUID(professional.ID()), professional.Name(), nullEmail(professional.Email()), professional.State())
	if err != nil {
		if postgres.SQLState(err) == "23505" {
			return catalog.ErrInvalid
		}
		return fmt.Errorf("update professional: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return catalog.ErrNotFound
	}
	if err := clearProfessionalChildren(ctx, tx, professional.ID()); err != nil {
		return err
	}
	if err := replaceProfessionalChildren(ctx, tx, professional); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ListProfessionals returns the business staff.
func (r *Repository) ListProfessionals(ctx context.Context, businessID platform.BusinessID) ([]catalog.Professional, error) {
	return r.professionals(ctx, `business_id = $1`, postgres.UUID(businessID))
}

// GetProfessional returns one professional.
func (r *Repository) GetProfessional(ctx context.Context, id platform.ProfessionalID) (catalog.Professional, error) {
	rows, err := r.professionals(ctx, `id = $1`, postgres.UUID(id))
	if err != nil {
		return catalog.Professional{}, err
	}
	if len(rows) == 0 {
		return catalog.Professional{}, catalog.ErrNotFound
	}
	return rows[0], nil
}

const businessSelect = `SELECT id, owner_account_id, name, description, contact_email, currency, accepting, cancellation_notice_minutes, minimum_notice_minutes FROM businesses`

func insertBusiness(ctx context.Context, db execer, business catalog.Business) error {
	_, err := db.Exec(ctx, `
		INSERT INTO businesses (
			id, owner_account_id, name, description, contact_email, currency, accepting,
			cancellation_notice_minutes, minimum_notice_minutes
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		postgres.UUID(business.ID()), postgres.UUID(business.OwnerID()), business.Name(), business.Description(),
		business.ContactEmail(), business.Currency(), business.Accepting(), business.CancellationNotice(), business.MinimumNotice())
	if err != nil {
		if postgres.SQLState(err) == "23505" {
			return catalog.ErrBusinessExists
		}
		return fmt.Errorf("create business: %w", err)
	}
	return nil
}

func scanBusiness(row pgx.Row) (catalog.Business, error) {
	var id, owner pgtype.UUID
	var name, description, email, currency string
	var accepting bool
	var cancellation, minimum int
	err := row.Scan(&id, &owner, &name, &description, &email, &currency, &accepting, &cancellation, &minimum)
	if errors.Is(err, pgx.ErrNoRows) {
		return catalog.Business{}, catalog.ErrNotFound
	}
	if err != nil {
		return catalog.Business{}, fmt.Errorf("scan business: %w", err)
	}
	return catalog.LoadBusiness(postgres.ID[platform.BusinessID](id), postgres.ID[platform.AccountID](owner), name, description, email, currency, accepting, cancellation, minimum), nil
}

func insertLocation(ctx context.Context, db execer, location catalog.Location) error {
	_, err := db.Exec(ctx, `
		INSERT INTO locations (id, business_id, name, address, city, time_zone, phone, state)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		postgres.UUID(location.ID()), postgres.UUID(location.BusinessID()), location.Name(), location.Address(),
		location.City(), location.TimeZone(), location.Phone(), location.State())
	if err != nil {
		if postgres.SQLState(err) == "23505" {
			return catalog.ErrInvalid
		}
		return fmt.Errorf("insert location: %w", err)
	}
	return insertHours(ctx, db, location.ID(), location.Hours())
}

func insertHours(ctx context.Context, db execer, locationID platform.LocationID, hours []catalog.Hour) error {
	for _, hour := range hours {
		_, err := db.Exec(ctx, `INSERT INTO location_hours (location_id, weekday, opens, closes) VALUES ($1, $2, $3, $4)`,
			postgres.UUID(locationID), hour.Weekday, hour.Opens, hour.Closes)
		if err != nil {
			return fmt.Errorf("insert hours: %w", err)
		}
	}
	return nil
}

func (r *Repository) locations(ctx context.Context, db execer, where string, arg any) ([]catalog.Location, error) {
	rows, err := db.Query(ctx, `
		SELECT id, business_id, name, address, city, time_zone, phone, state
		FROM locations WHERE `+where+` ORDER BY name`, arg)
	if err != nil {
		return nil, fmt.Errorf("list locations: %w", err)
	}
	defer rows.Close()
	var locations []catalog.Location
	var ids []platform.LocationID
	for rows.Next() {
		var id, businessID pgtype.UUID
		var name, address, city, zone, phone, state string
		if err := rows.Scan(&id, &businessID, &name, &address, &city, &zone, &phone, &state); err != nil {
			return nil, fmt.Errorf("list locations: %w", err)
		}
		locID := postgres.ID[platform.LocationID](id)
		ids = append(ids, locID)
		locations = append(locations, catalog.LoadLocation(locID, postgres.ID[platform.BusinessID](businessID), name, address, city, zone, phone, state, nil))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list locations: %w", err)
	}
	if len(locations) == 0 {
		return []catalog.Location{}, nil
	}
	hours, err := locationHours(ctx, db, ids)
	if err != nil {
		return nil, err
	}
	for i := range locations {
		locations[i] = catalog.LoadLocation(locations[i].ID(), locations[i].BusinessID(), locations[i].Name(), locations[i].Address(), locations[i].City(), locations[i].TimeZone(), locations[i].Phone(), locations[i].State(), hours[locations[i].ID()])
	}
	return locations, nil
}

func locationHours(ctx context.Context, db execer, ids []platform.LocationID) (map[platform.LocationID][]catalog.Hour, error) {
	rows, err := db.Query(ctx, `SELECT location_id, weekday, opens, closes FROM location_hours WHERE location_id = ANY($1)`, postgres.UUIDs(ids))
	if err != nil {
		return nil, fmt.Errorf("location hours: %w", err)
	}
	defer rows.Close()
	out := map[platform.LocationID][]catalog.Hour{}
	for rows.Next() {
		var id pgtype.UUID
		var hour catalog.Hour
		if err := rows.Scan(&id, &hour.Weekday, &hour.Opens, &hour.Closes); err != nil {
			return nil, fmt.Errorf("location hours: %w", err)
		}
		locID := postgres.ID[platform.LocationID](id)
		out[locID] = append(out[locID], hour)
	}
	return out, rows.Err()
}

func (r *Repository) services(ctx context.Context, where string, arg any) ([]catalog.MenuItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, business_id, name, description, duration_minutes, price_minor, currency, state
		FROM services WHERE `+where+` ORDER BY name`, arg)
	if err != nil {
		return nil, fmt.Errorf("list services: %w", err)
	}
	defer rows.Close()
	out := []catalog.MenuItem{}
	for rows.Next() {
		var id, businessID pgtype.UUID
		var name, description, currency, state string
		var duration int
		var price int64
		if err := rows.Scan(&id, &businessID, &name, &description, &duration, &price, &currency, &state); err != nil {
			return nil, fmt.Errorf("list services: %w", err)
		}
		out = append(out, catalog.LoadMenuItem(postgres.ID[platform.ServiceID](id), postgres.ID[platform.BusinessID](businessID), name, description, currency, state, duration, price))
	}
	return out, rows.Err()
}

func (r *Repository) professionals(ctx context.Context, where string, arg any) ([]catalog.Professional, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, business_id, name, email, state FROM professionals WHERE `+where+` ORDER BY name`, arg)
	if err != nil {
		return nil, fmt.Errorf("list professionals: %w", err)
	}
	defer rows.Close()
	var people []catalog.Professional
	var ids []platform.ProfessionalID
	for rows.Next() {
		var id, businessID pgtype.UUID
		var name, state string
		var email *string
		if err := rows.Scan(&id, &businessID, &name, &email, &state); err != nil {
			return nil, fmt.Errorf("list professionals: %w", err)
		}
		personID := postgres.ID[platform.ProfessionalID](id)
		ids = append(ids, personID)
		address := ""
		if email != nil {
			address = *email
		}
		people = append(people, catalog.LoadProfessional(personID, postgres.ID[platform.BusinessID](businessID), name, address, state, nil, nil))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(people) == 0 {
		return []catalog.Professional{}, nil
	}
	services, assignments, err := professionalLinks(ctx, r.pool, ids)
	if err != nil {
		return nil, err
	}
	for i := range people {
		people[i] = catalog.LoadProfessional(people[i].ID(), people[i].BusinessID(), people[i].Name(), people[i].Email(), people[i].State(), services[people[i].ID()], assignments[people[i].ID()])
	}
	return people, nil
}

func professionalLinks(ctx context.Context, db execer, ids []platform.ProfessionalID) (map[platform.ProfessionalID][]platform.ServiceID, map[platform.ProfessionalID][]catalog.Assignment, error) {
	services := map[platform.ProfessionalID][]platform.ServiceID{}
	rows, err := db.Query(ctx, `SELECT professional_id, service_id FROM professional_services WHERE professional_id = ANY($1)`, postgres.UUIDs(ids))
	if err != nil {
		return nil, nil, fmt.Errorf("professional services: %w", err)
	}
	for rows.Next() {
		var personID, serviceID pgtype.UUID
		if err := rows.Scan(&personID, &serviceID); err != nil {
			rows.Close()
			return nil, nil, err
		}
		id := postgres.ID[platform.ProfessionalID](personID)
		services[id] = append(services[id], postgres.ID[platform.ServiceID](serviceID))
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	rows.Close()
	assignments := map[platform.ProfessionalID][]catalog.Assignment{}
	hours := map[platform.ProfessionalID]map[platform.LocationID][]catalog.Hour{}
	rows, err = db.Query(ctx, `SELECT professional_id, location_id, weekday, opens, closes FROM assignment_hours WHERE professional_id = ANY($1)`, postgres.UUIDs(ids))
	if err != nil {
		return nil, nil, fmt.Errorf("assignment hours: %w", err)
	}
	for rows.Next() {
		var personID, locationID pgtype.UUID
		var hour catalog.Hour
		if err := rows.Scan(&personID, &locationID, &hour.Weekday, &hour.Opens, &hour.Closes); err != nil {
			rows.Close()
			return nil, nil, err
		}
		id := postgres.ID[platform.ProfessionalID](personID)
		loc := postgres.ID[platform.LocationID](locationID)
		if hours[id] == nil {
			hours[id] = map[platform.LocationID][]catalog.Hour{}
		}
		hours[id][loc] = append(hours[id][loc], hour)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	rows.Close()
	rows, err = db.Query(ctx, `SELECT professional_id, location_id FROM professional_assignments WHERE professional_id = ANY($1)`, postgres.UUIDs(ids))
	if err != nil {
		return nil, nil, fmt.Errorf("assignments: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var personID, locationID pgtype.UUID
		if err := rows.Scan(&personID, &locationID); err != nil {
			return nil, nil, err
		}
		id := postgres.ID[platform.ProfessionalID](personID)
		loc := postgres.ID[platform.LocationID](locationID)
		assignments[id] = append(assignments[id], catalog.Assignment{LocationID: loc, Hours: hours[id][loc]})
	}
	return services, assignments, rows.Err()
}

func clearProfessionalChildren(ctx context.Context, db execer, id platform.ProfessionalID) error {
	for _, query := range []string{
		`DELETE FROM assignment_hours WHERE professional_id = $1`,
		`DELETE FROM professional_assignments WHERE professional_id = $1`,
		`DELETE FROM professional_services WHERE professional_id = $1`,
	} {
		if _, err := db.Exec(ctx, query, postgres.UUID(id)); err != nil {
			return fmt.Errorf("clear professional: %w", err)
		}
	}
	return nil
}

func replaceProfessionalChildren(ctx context.Context, db execer, professional catalog.Professional) error {
	for _, serviceID := range professional.ServiceIDs() {
		if _, err := db.Exec(ctx, `INSERT INTO professional_services (professional_id, service_id) VALUES ($1, $2)`,
			postgres.UUID(professional.ID()), postgres.UUID(serviceID)); err != nil {
			return fmt.Errorf("link service: %w", err)
		}
	}
	for _, assignment := range professional.Assignments() {
		if _, err := db.Exec(ctx, `INSERT INTO professional_assignments (professional_id, location_id) VALUES ($1, $2)`,
			postgres.UUID(professional.ID()), postgres.UUID(assignment.LocationID)); err != nil {
			return fmt.Errorf("link location: %w", err)
		}
		for _, hour := range assignment.Hours {
			if _, err := db.Exec(ctx, `INSERT INTO assignment_hours (professional_id, location_id, weekday, opens, closes) VALUES ($1, $2, $3, $4, $5)`,
				postgres.UUID(professional.ID()), postgres.UUID(assignment.LocationID), hour.Weekday, hour.Opens, hour.Closes); err != nil {
				return fmt.Errorf("assignment hours: %w", err)
			}
		}
	}
	return nil
}

func nullEmail(email string) any {
	if email == "" {
		return nil
	}
	return email
}
