package scheduling

import (
	"context"
	"sort"
	"strings"
	"time"

	"seve/internal/platform"
)

// Reschedule moves a booked visit.
func (s *Service) Reschedule(ctx context.Context, actor Actor, id platform.AppointmentID, start time.Time, locationID *platform.LocationID, professionalID *platform.ProfessionalID) (Record, error) {
	rec, err := s.repo.Get(ctx, id)
	if err != nil || !s.canChange(ctx, actor, rec) {
		return Record{}, ErrNotFound
	}
	if rec.Appointment.Status() != statusBooked {
		return Record{}, ErrStatusFinal
	}
	business, err := s.reader.Business(ctx, rec.Appointment.BusinessID())
	if err != nil {
		return Record{}, err
	}
	owner := business.OwnerID == actor.AccountID
	destLocation := rec.Appointment.LocationID()
	if locationID != nil && *locationID != destLocation {
		if !owner {
			return Record{}, ErrLocationMismatch
		}
		destLocation = *locationID
	}
	destProfessional := rec.Appointment.ProfessionalID()
	if professionalID != nil && *professionalID != destProfessional {
		if !owner {
			return Record{}, ErrProfessionalUnavailable
		}
		destProfessional = *professionalID
	}
	if !owner {
		notice := time.Duration(business.Cancellation) * time.Minute
		cutoff := rec.Appointment.Starts().Add(-notice)
		if s.clock.Now().After(cutoff) {
			return Record{}, ErrNoticePassed
		}
	}
	location, err := s.reader.Location(ctx, destLocation)
	if err != nil || location.BusinessID != business.ID || location.State != "active" {
		return Record{}, ErrProfessionalUnavailable
	}
	people, err := s.reader.Professionals(ctx, business.ID)
	if err != nil {
		return Record{}, err
	}
	var person ProfessionalView
	found := false
	for _, candidate := range people {
		if candidate.ID == destProfessional {
			person = candidate
			found = true
		}
	}
	if !found || !eligibleAll(person, destLocation, rec.Appointment.ServiceIDs()) {
		return Record{}, ErrProfessionalUnavailable
	}
	loc, err := time.LoadLocation(location.TimeZone)
	if err != nil {
		return Record{}, ErrInvalid
	}
	start = start.In(loc)
	blocks, visits, err := s.busy(ctx, business.ID)
	if err != nil {
		return Record{}, err
	}
	notice := time.Duration(0)
	if !owner {
		notice = time.Duration(business.Minimum) * time.Minute
	}
	view := ServiceView{Duration: rec.Appointment.Duration(), Name: rec.Appointment.ServiceName()}
	end := start.Add(time.Duration(rec.Appointment.Duration()) * time.Minute)
	if !startAllowed(location, person, view, start, loc, s.clock.Now(), notice, blocks, visits, rec.Appointment.ID()) {
		openWithoutVisits := startAllowed(location, person, view, start, loc, s.clock.Now(), notice, blocks, nil, rec.Appointment.ID())
		if openWithoutVisits && blockedByVisit(visits, person.ID, rec.Appointment.ID(), start, end) {
			return Record{}, ErrTimeTaken
		}
		return Record{}, ErrProfessionalUnavailable
	}
	next, err := rec.Appointment.Move(destLocation, person.ID, start, location.TimeZone, s.clock.Now())
	if err != nil {
		return Record{}, err
	}
	updated := rec
	updated.Appointment = next
	updated.LocationName = location.Name
	updated.ProfessionalName = person.Name
	mail, err := s.message(rec.ClientEmail, "Visit moved", "Your visit was moved.", updated, "time, professional, or location")
	if err != nil {
		return Record{}, err
	}
	if err := s.repo.SaveBooked(ctx, updated, mail, s.release(actor.AccountID)); err != nil {
		return Record{}, err
	}
	return s.repo.Get(ctx, id)
}

func blockedByVisit(visits []Record, professional platform.ProfessionalID, ignore platform.AppointmentID, start, end time.Time) bool {
	for _, visit := range visits {
		appt := visit.Appointment
		if appt.ID() == ignore || appt.Status() != statusBooked || appt.ProfessionalID() != professional {
			continue
		}
		if overlaps(appt.Starts(), appt.Ends(), start, end) {
			return true
		}
	}
	return false
}

// Cancel records who cancelled and frees the time.
func (s *Service) Cancel(ctx context.Context, actor Actor, id platform.AppointmentID) (Record, error) {
	rec, err := s.repo.Get(ctx, id)
	if err != nil || !s.canChange(ctx, actor, rec) {
		return Record{}, ErrNotFound
	}
	business, err := s.reader.Business(ctx, rec.Appointment.BusinessID())
	if err != nil {
		return Record{}, err
	}
	var next Appointment
	if business.OwnerID == actor.AccountID {
		next, err = rec.Appointment.CancelByBusiness(s.clock.Now())
	} else {
		next, err = rec.Appointment.CancelByClient(s.clock.Now(), time.Duration(business.Cancellation)*time.Minute)
	}
	if err != nil {
		return Record{}, err
	}
	rec.Appointment = next
	mail, err := s.message(rec.ClientEmail, "Visit cancelled", "Your visit was cancelled.", rec, "cancelled")
	if err != nil {
		return Record{}, err
	}
	if err := s.repo.SaveStatus(ctx, rec, &mail, s.release(actor.AccountID)); err != nil {
		return Record{}, err
	}
	return s.repo.Get(ctx, id)
}

func (s *Service) canChange(ctx context.Context, actor Actor, rec Record) bool {
	if rec.Appointment.ClientID() == actor.AccountID {
		return true
	}
	business, err := s.reader.Business(ctx, rec.Appointment.BusinessID())
	return err == nil && business.OwnerID == actor.AccountID
}

// Schedule returns one civil date for the owner, or the professional's own visits.
func (s *Service) Schedule(ctx context.Context, actor Actor, date string, locationID *platform.LocationID, professionalID *platform.ProfessionalID) ([]Record, error) {
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return nil, ErrInvalid
	}
	if business, err := s.reader.BusinessByOwner(ctx, actor.AccountID); err == nil {
		rows, err := s.repo.ListByBusiness(ctx, business.ID)
		if err != nil {
			return nil, err
		}
		return sortSchedule(filterDate(rows, date, locationID, professionalID)), nil
	}
	people, err := s.reader.ProfessionalsByEmail(ctx, strings.ToLower(actor.Email))
	if err != nil || len(people) == 0 {
		return nil, ErrNotFound
	}
	var filtered []Record
	for _, person := range people {
		rows, err := s.repo.ListByBusiness(ctx, person.BusinessID)
		if err != nil {
			return nil, err
		}
		id := person.ID
		filtered = append(filtered, filterDate(rows, date, locationID, &id)...)
	}
	return sortSchedule(uniqueRecords(filtered)), nil
}

func sortSchedule(rows []Record) []Record {
	sort.Slice(rows, func(i, j int) bool {
		left, right := rows[i].Appointment, rows[j].Appointment
		if !left.Starts().Equal(right.Starts()) {
			return left.Starts().Before(right.Starts())
		}
		return left.ID().String() < right.ID().String()
	})
	return rows
}

func filterDate(rows []Record, date string, locationID *platform.LocationID, professionalID *platform.ProfessionalID) []Record {
	var out []Record
	for _, rec := range rows {
		loc, err := time.LoadLocation(rec.Appointment.TimeZone())
		if err != nil {
			continue
		}
		if rec.Appointment.Starts().In(loc).Format("2006-01-02") != date {
			continue
		}
		if locationID != nil && rec.Appointment.LocationID() != *locationID {
			continue
		}
		if professionalID != nil && rec.Appointment.ProfessionalID() != *professionalID {
			continue
		}
		out = append(out, rec)
	}
	return out
}

func uniqueRecords(rows []Record) []Record {
	seen := map[platform.AppointmentID]struct{}{}
	var out []Record
	for _, rec := range rows {
		if _, ok := seen[rec.Appointment.ID()]; ok {
			continue
		}
		seen[rec.Appointment.ID()] = struct{}{}
		out = append(out, rec)
	}
	return out
}

// Complete marks a started visit completed.
func (s *Service) Complete(ctx context.Context, actor Actor, id platform.AppointmentID) (Record, error) {
	return s.finish(ctx, actor, id, true)
}

// NoShow marks a started visit as a no-show.
func (s *Service) NoShow(ctx context.Context, actor Actor, id platform.AppointmentID) (Record, error) {
	return s.finish(ctx, actor, id, false)
}

func (s *Service) finish(ctx context.Context, actor Actor, id platform.AppointmentID, complete bool) (Record, error) {
	rec, err := s.repo.Get(ctx, id)
	if err != nil || !s.canFinish(ctx, actor, rec) {
		return Record{}, ErrNotFound
	}
	var next Appointment
	if complete {
		next, err = rec.Appointment.Complete(s.clock.Now())
	} else {
		next, err = rec.Appointment.NoShow(s.clock.Now())
	}
	if err != nil {
		return Record{}, err
	}
	rec.Appointment = next
	if err := s.repo.SaveStatus(ctx, rec, nil, nil); err != nil {
		return Record{}, err
	}
	return rec, nil
}

func (s *Service) canFinish(ctx context.Context, actor Actor, rec Record) bool {
	if business, err := s.reader.Business(ctx, rec.Appointment.BusinessID()); err == nil && business.OwnerID == actor.AccountID {
		return true
	}
	people, err := s.reader.ProfessionalsByEmail(ctx, strings.ToLower(actor.Email))
	if err != nil {
		return false
	}
	for _, person := range people {
		if person.ID == rec.Appointment.ProfessionalID() {
			return true
		}
	}
	return false
}

// CreateBlock saves a professional or location block. Existing visits stay booked.
func (s *Service) CreateBlock(ctx context.Context, actor Actor, kind string, professionalID *platform.ProfessionalID, locationID *platform.LocationID, start, end time.Time) (TimeBlock, error) {
	var prof platform.ProfessionalID
	var loc platform.LocationID
	if professionalID != nil {
		prof = *professionalID
	}
	if locationID != nil {
		loc = *locationID
	}
	business, person, owner, err := s.blockActor(ctx, actor)
	if err != nil {
		return TimeBlock{}, err
	}
	if !owner {
		if kind != "professional" || person.ID != prof {
			return TimeBlock{}, ErrNotFound
		}
		business = person.BusinessID
	}
	id, err := platform.NewTimeBlockID(s.ids)
	if err != nil {
		return TimeBlock{}, err
	}
	block, err := NewTimeBlock(id, business, kind, prof, loc, start, end)
	if err != nil {
		return TimeBlock{}, err
	}
	if err := s.repo.CreateBlock(ctx, block); err != nil {
		return TimeBlock{}, err
	}
	return block, nil
}

// ListBlocks returns blocks in the window.
func (s *Service) ListBlocks(ctx context.Context, actor Actor, from, to time.Time) ([]TimeBlock, error) {
	if !from.Before(to) {
		return nil, ErrInvalid
	}
	business, person, owner, err := s.blockActor(ctx, actor)
	if err != nil {
		return nil, err
	}
	if !owner {
		business = person.BusinessID
	}
	blocks, err := s.repo.ListBlocks(ctx, business)
	if err != nil {
		return nil, err
	}
	var out []TimeBlock
	for _, block := range blocks {
		if !overlaps(block.Starts(), block.Ends(), from, to) {
			continue
		}
		if !owner && (block.Kind() != "professional" || block.ProfessionalID() != person.ID) {
			continue
		}
		out = append(out, block)
	}
	return out, nil
}

// DeleteBlock removes a block the actor may manage.
func (s *Service) DeleteBlock(ctx context.Context, actor Actor, id platform.TimeBlockID) error {
	block, err := s.repo.GetBlock(ctx, id)
	if err != nil {
		return ErrNotFound
	}
	business, person, owner, err := s.blockActor(ctx, actor)
	if err != nil {
		return err
	}
	if owner {
		if block.BusinessID() != business {
			return ErrNotFound
		}
	} else if block.Kind() != "professional" || block.ProfessionalID() != person.ID {
		return ErrNotFound
	}
	return s.repo.DeleteBlock(ctx, id)
}

func (s *Service) blockActor(ctx context.Context, actor Actor) (platform.BusinessID, ProfessionalView, bool, error) {
	if business, err := s.reader.BusinessByOwner(ctx, actor.AccountID); err == nil {
		return business.ID, ProfessionalView{}, true, nil
	}
	people, err := s.reader.ProfessionalsByEmail(ctx, strings.ToLower(actor.Email))
	if err != nil || len(people) == 0 {
		return platform.BusinessID{}, ProfessionalView{}, false, ErrNotFound
	}
	return people[0].BusinessID, people[0], false, nil
}
