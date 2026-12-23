package discovery

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"seve/internal/discovery"
	"seve/internal/platform"
	"seve/internal/postgres"
)

// Store reads catalog tables for search and profiles.
type Store struct {
	pool *pgxpool.Pool
}

// New returns a discovery store.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

var _ discovery.SearchStore = (*Store)(nil)

// All returns every location with its business menu and staff.
func (s *Store) All(ctx context.Context) ([]discovery.Snapshot, error) {
	return s.load(ctx, nil)
}

// One returns one location snapshot.
func (s *Store) One(ctx context.Context, locationID string) (discovery.Snapshot, error) {
	id, err := platform.ParseLocationID(locationID)
	if err != nil {
		return discovery.Snapshot{}, discovery.ErrNotFound
	}
	rows, err := s.load(ctx, &id)
	if err != nil {
		return discovery.Snapshot{}, err
	}
	if len(rows) == 0 {
		return discovery.Snapshot{}, discovery.ErrNotFound
	}
	return rows[0], nil
}

func (s *Store) load(ctx context.Context, only *platform.LocationID) ([]discovery.Snapshot, error) {
	var arg any
	if only != nil {
		arg = postgres.UUID(*only)
	}
	rows, err := s.pool.Query(ctx, `
		SELECT l.id, l.business_id, l.name, l.address, l.city, l.time_zone, l.phone, l.state,
		       b.name, b.description, b.accepting
		FROM locations l
		JOIN businesses b ON b.id = l.business_id
		WHERE $1::uuid IS NULL OR l.id = $1`, arg)
	if err != nil {
		return nil, fmt.Errorf("search locations: %w", err)
	}
	defer rows.Close()
	var snaps []discovery.Snapshot
	businesses := map[string]struct{}{}
	locations := map[string]int{}
	for rows.Next() {
		var locID, businessID pgtype.UUID
		var snap discovery.Snapshot
		if err := rows.Scan(&locID, &businessID, &snap.Location.Name, &snap.Location.Address, &snap.Location.City, &snap.Location.TimeZone, &snap.Location.Phone, &snap.Location.State, &snap.BusinessName, &snap.Description, &snap.Accepting); err != nil {
			return nil, fmt.Errorf("search locations: %w", err)
		}
		snap.Location.ID = platform.LocationID(locID.Bytes).String()
		snap.Location.BusinessID = platform.BusinessID(businessID.Bytes).String()
		locations[snap.Location.ID] = len(snaps)
		businesses[snap.Location.BusinessID] = struct{}{}
		snaps = append(snaps, snap)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if len(snaps) == 0 {
		return []discovery.Snapshot{}, nil
	}
	if err := s.attach(ctx, snaps, locations, businesses); err != nil {
		return nil, err
	}
	return snaps, nil
}

func (s *Store) attach(ctx context.Context, snaps []discovery.Snapshot, locations map[string]int, businesses map[string]struct{}) error {
	ids := make([]pgtype.UUID, 0, len(businesses))
	for id := range businesses {
		parsed, err := platform.ParseBusinessID(id)
		if err != nil {
			return err
		}
		ids = append(ids, postgres.UUID(parsed))
	}
	if err := s.attachHours(ctx, snaps, locations); err != nil {
		return err
	}
	services, err := s.services(ctx, ids)
	if err != nil {
		return err
	}
	people, err := s.professionals(ctx, ids)
	if err != nil {
		return err
	}
	for i := range snaps {
		snaps[i].Services = services[snaps[i].Location.BusinessID]
		snaps[i].Professionals = people[snaps[i].Location.BusinessID]
		if snaps[i].Services == nil {
			snaps[i].Services = []discovery.MenuItem{}
		}
		if snaps[i].Professionals == nil {
			snaps[i].Professionals = []discovery.Professional{}
		}
		if snaps[i].Location.Hours == nil {
			snaps[i].Location.Hours = []discovery.Hour{}
		}
	}
	return nil
}

func (s *Store) attachHours(ctx context.Context, snaps []discovery.Snapshot, locations map[string]int) error {
	ids := make([]pgtype.UUID, 0, len(locations))
	for id := range locations {
		parsed, err := platform.ParseLocationID(id)
		if err != nil {
			return err
		}
		ids = append(ids, postgres.UUID(parsed))
	}
	rows, err := s.pool.Query(ctx, `SELECT location_id, weekday, opens, closes FROM location_hours WHERE location_id = ANY($1)`, ids)
	if err != nil {
		return fmt.Errorf("search hours: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id pgtype.UUID
		var hour discovery.Hour
		if err := rows.Scan(&id, &hour.Weekday, &hour.Opens, &hour.Closes); err != nil {
			return err
		}
		key := platform.LocationID(id.Bytes).String()
		index, ok := locations[key]
		if !ok {
			continue
		}
		snaps[index].Location.Hours = append(snaps[index].Location.Hours, hour)
	}
	return rows.Err()
}

func (s *Store) services(ctx context.Context, businesses []pgtype.UUID) (map[string][]discovery.MenuItem, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, business_id, name, description, duration_minutes, price_minor, currency, state
		FROM services WHERE business_id = ANY($1)`, businesses)
	if err != nil {
		return nil, fmt.Errorf("search services: %w", err)
	}
	defer rows.Close()
	out := map[string][]discovery.MenuItem{}
	for rows.Next() {
		var id, businessID pgtype.UUID
		var item discovery.MenuItem
		if err := rows.Scan(&id, &businessID, &item.Name, &item.Description, &item.Duration, &item.PriceMinor, &item.Currency, &item.State); err != nil {
			return nil, err
		}
		item.ID = platform.ServiceID(id.Bytes).String()
		item.BusinessID = platform.BusinessID(businessID.Bytes).String()
		out[item.BusinessID] = append(out[item.BusinessID], item)
	}
	return out, rows.Err()
}

func (s *Store) professionals(ctx context.Context, businesses []pgtype.UUID) (map[string][]discovery.Professional, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, business_id, name, state FROM professionals WHERE business_id = ANY($1)`, businesses)
	if err != nil {
		return nil, fmt.Errorf("search professionals: %w", err)
	}
	people := map[string]discovery.Professional{}
	order := map[string][]string{}
	for rows.Next() {
		var id, businessID pgtype.UUID
		var person discovery.Professional
		if err := rows.Scan(&id, &businessID, &person.Name, &person.State); err != nil {
			rows.Close()
			return nil, err
		}
		person.ID = platform.ProfessionalID(id.Bytes).String()
		business := platform.BusinessID(businessID.Bytes).String()
		people[person.ID] = person
		order[business] = append(order[business], person.ID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if len(people) == 0 {
		return map[string][]discovery.Professional{}, nil
	}
	ids := make([]pgtype.UUID, 0, len(people))
	for id := range people {
		parsed, err := platform.ParseProfessionalID(id)
		if err != nil {
			return nil, err
		}
		ids = append(ids, postgres.UUID(parsed))
	}
	if err := s.attachServices(ctx, people, ids); err != nil {
		return nil, err
	}
	if err := s.attachAssignments(ctx, people, ids); err != nil {
		return nil, err
	}
	out := map[string][]discovery.Professional{}
	for business, ids := range order {
		for _, id := range ids {
			out[business] = append(out[business], people[id])
		}
	}
	return out, nil
}

func (s *Store) attachServices(ctx context.Context, people map[string]discovery.Professional, ids []pgtype.UUID) error {
	rows, err := s.pool.Query(ctx, `SELECT professional_id, service_id FROM professional_services WHERE professional_id = ANY($1)`, ids)
	if err != nil {
		return fmt.Errorf("search staff services: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var personID, serviceID pgtype.UUID
		if err := rows.Scan(&personID, &serviceID); err != nil {
			return err
		}
		key := platform.ProfessionalID(personID.Bytes).String()
		person := people[key]
		person.ServiceIDs = append(person.ServiceIDs, platform.ServiceID(serviceID.Bytes).String())
		people[key] = person
	}
	return rows.Err()
}

func (s *Store) attachAssignments(ctx context.Context, people map[string]discovery.Professional, ids []pgtype.UUID) error {
	hours := map[string]map[string][]discovery.Hour{}
	rows, err := s.pool.Query(ctx, `SELECT professional_id, location_id, weekday, opens, closes FROM assignment_hours WHERE professional_id = ANY($1)`, ids)
	if err != nil {
		return fmt.Errorf("search assignment hours: %w", err)
	}
	for rows.Next() {
		var personID, locationID pgtype.UUID
		var hour discovery.Hour
		if err := rows.Scan(&personID, &locationID, &hour.Weekday, &hour.Opens, &hour.Closes); err != nil {
			rows.Close()
			return err
		}
		person := platform.ProfessionalID(personID.Bytes).String()
		location := platform.LocationID(locationID.Bytes).String()
		if hours[person] == nil {
			hours[person] = map[string][]discovery.Hour{}
		}
		hours[person][location] = append(hours[person][location], hour)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	rows, err = s.pool.Query(ctx, `SELECT professional_id, location_id FROM professional_assignments WHERE professional_id = ANY($1)`, ids)
	if err != nil {
		return fmt.Errorf("search assignments: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var personID, locationID pgtype.UUID
		if err := rows.Scan(&personID, &locationID); err != nil {
			return err
		}
		key := platform.ProfessionalID(personID.Bytes).String()
		location := platform.LocationID(locationID.Bytes).String()
		person := people[key]
		person.Assignments = append(person.Assignments, discovery.Assignment{LocationID: location, Hours: hours[key][location]})
		people[key] = person
	}
	return rows.Err()
}
