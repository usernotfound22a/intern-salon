package scheduling

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"seve/internal/platform"
)

// Actor is the signed-in account.
type Actor struct {
	AccountID platform.AccountID
	Email     string
	Name      string
	Phone     string
}

// Repository stores appointments, blocks, and the mail written with them.
type Repository interface {
	Book(ctx context.Context, rec Record, mail Mail, decide Decider) error
	SaveBooked(ctx context.Context, rec Record, mail Mail, decide Decider) error
	SaveStatus(ctx context.Context, rec Record, mail *Mail, decide Decider) error
	SaveWait(ctx context.Context, wait Wait, duration int, candidates []platform.ProfessionalID) (Wait, bool, error)
	ListActiveWaits(ctx context.Context, client platform.AccountID) ([]Wait, error)
	ExpireWaits(ctx context.Context, ids []platform.WaitID) error
	LeaveWait(ctx context.Context, client platform.AccountID, id platform.WaitID) error
	EndWaits(ctx context.Context, client platform.AccountID) error
	Get(ctx context.Context, id platform.AppointmentID) (Record, error)
	ListByClient(ctx context.Context, client platform.AccountID) ([]Record, error)
	ListByBusiness(ctx context.Context, business platform.BusinessID) ([]Record, error)
	CreateBlock(ctx context.Context, block TimeBlock) error
	ListBlocks(ctx context.Context, business platform.BusinessID) ([]TimeBlock, error)
	DeleteBlock(ctx context.Context, id platform.TimeBlockID) error
	GetBlock(ctx context.Context, id platform.TimeBlockID) (TimeBlock, error)
	DueCandidates(ctx context.Context, now time.Time, limit int) ([]ReminderCandidate, error)
	DeliverReminder(ctx context.Context, id platform.AppointmentID, kind string, now time.Time, decide func(Record) (Decision, error)) error
}

// Service owns scheduling use cases.
type Service struct {
	repo   Repository
	reader CatalogReader
	clock  platform.Clock
	ids    platform.Generator
	sender Sender
}

// NewService wires scheduling use cases. The catalog reader is the caller's interface.
func NewService(repo Repository, reader CatalogReader, clock platform.Clock, ids platform.Generator, sender Sender) *Service {
	return &Service{repo: repo, reader: reader, clock: clock, ids: ids, sender: sender}
}

// Availability lists open starts for an ordered sequence of services on one civil date.
func (s *Service) Availability(ctx context.Context, locationID platform.LocationID, serviceIDs []platform.ServiceID, date string, professionalID *platform.ProfessionalID) (string, []Slot, error) {
	location, business, services, err := s.offer(ctx, locationID, serviceIDs)
	if err != nil {
		return "", nil, err
	}
	loc, err := time.LoadLocation(location.TimeZone)
	if err != nil {
		return "", nil, ErrInvalid
	}
	day, err := time.ParseInLocation("2006-01-02", date, loc)
	if err != nil {
		return "", nil, fmt.Errorf("date: %w", ErrInvalid)
	}
	people, err := s.candidates(ctx, business.ID, location.ID, serviceIDs, professionalID)
	if err != nil {
		return "", nil, err
	}
	if professionalID != nil && len(people) == 0 {
		return "", nil, ErrProfessionalUnavailable
	}
	blocks, visits, err := s.busy(ctx, business.ID)
	if err != nil {
		return "", nil, err
	}
	span := ServiceView{Duration: totalDuration(services)}
	var slots []Slot
	for _, person := range people {
		slots = append(slots, startsFor(location, person, span, day, loc, s.clock.Now(), time.Duration(business.Minimum)*time.Minute, blocks, visits, platform.AppointmentID{})...)
	}
	sort.Slice(slots, func(i, j int) bool {
		if slots[i].Start.Equal(slots[j].Start) {
			return platform.LessProfessional(slots[i].ProfessionalID, slots[j].ProfessionalID)
		}
		return slots[i].Start.Before(slots[j].Start)
	})
	return location.TimeZone, slots, nil
}

// Book confirms one visit for an ordered sequence of services. A refused call leaves stored visits unchanged.
func (s *Service) Book(ctx context.Context, actor Actor, locationID platform.LocationID, serviceIDs []platform.ServiceID, professionalID *platform.ProfessionalID, start time.Time) (Record, error) {
	return s.book(ctx, actor, locationID, serviceIDs, professionalID, start)
}

// BookForClient lets a business owner book for a client with an existing visit.
func (s *Service) BookForClient(ctx context.Context, actor Actor, clientID platform.AccountID, locationID platform.LocationID, serviceIDs []platform.ServiceID, professionalID *platform.ProfessionalID, start time.Time) (Record, error) {
	business, err := s.reader.BusinessByOwner(ctx, actor.AccountID)
	if err != nil {
		return Record{}, ErrNotFound
	}
	rows, err := s.repo.ListByBusiness(ctx, business.ID)
	if err != nil {
		return Record{}, err
	}
	var client Actor
	for _, row := range rows {
		rec := row
		if rec.Appointment.ClientID() == clientID && !rec.ClientClosed {
			client = Actor{
				AccountID: clientID, Name: rec.ClientName,
				Email: rec.ClientEmail, Phone: rec.ClientPhone,
			}
			break
		}
	}
	if client.AccountID.IsZero() {
		return Record{}, ErrNotFound
	}
	return s.book(ctx, client, locationID, serviceIDs, professionalID, start)
}

func (s *Service) book(ctx context.Context, actor Actor, locationID platform.LocationID, serviceIDs []platform.ServiceID, professionalID *platform.ProfessionalID, start time.Time) (Record, error) {
	location, business, services, err := s.offer(ctx, locationID, serviceIDs)
	if err != nil {
		return Record{}, err
	}
	loc, err := time.LoadLocation(location.TimeZone)
	if err != nil {
		return Record{}, ErrInvalid
	}
	start = start.In(loc)
	people, err := s.candidates(ctx, business.ID, location.ID, serviceIDs, professionalID)
	if err != nil {
		return Record{}, err
	}
	blocks, visits, err := s.busy(ctx, business.ID)
	if err != nil {
		return Record{}, err
	}
	notice := time.Duration(business.Minimum) * time.Minute
	span := ServiceView{Duration: totalDuration(services)}
	chosen, reason := chooseOpen(people, professionalID, func(person ProfessionalView) error {
		if !fitsHours(location, person, span, start, loc) {
			return ErrProfessionalUnavailable
		}
		return rejectStart(start, s.clock.Now(), notice, loc, span.Duration, person.ID, location.ID, blocks, visits, platform.AppointmentID{})
	})
	if reason != nil {
		return Record{}, reason
	}
	id, err := platform.NewAppointmentID(s.ids)
	if err != nil {
		return Record{}, err
	}
	lines, err := linesFrom(services)
	if err != nil {
		return Record{}, err
	}
	appt, err := NewAppointment(id, business.ID, location.ID, chosen.ID, actor.AccountID, lines, business.Currency, start, location.TimeZone)
	if err != nil {
		return Record{}, err
	}
	appt = appt.agree(s.clock.Now())
	rec := Record{Appointment: appt, LocationName: location.Name, ProfessionalName: chosen.Name, ClientName: actor.Name, ClientEmail: actor.Email, ClientPhone: actor.Phone}
	mail, err := s.message(actor.Email, "Visit booked", "Your visit is booked.", rec, "")
	if err != nil {
		return Record{}, err
	}
	if err := s.repo.Book(ctx, rec, mail, s.absorb()); err != nil {
		return Record{}, err
	}
	return s.repo.Get(ctx, appt.ID())
}

// Get returns one visit the actor may see.
func (s *Service) Get(ctx context.Context, actor Actor, id platform.AppointmentID) (Record, error) {
	rec, err := s.repo.Get(ctx, id)
	if err != nil {
		return Record{}, ErrNotFound
	}
	if !s.canSee(ctx, actor, rec) {
		return Record{}, ErrNotFound
	}
	return rec, nil
}

// List returns the actor's own visits.
func (s *Service) List(ctx context.Context, actor Actor, scope string, limit, offset int) ([]Record, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 || offset < 0 || (scope != "" && scope != "upcoming" && scope != "past") {
		return nil, ErrInvalid
	}
	if scope == "" {
		scope = "upcoming"
	}
	rows, err := s.repo.ListByClient(ctx, actor.AccountID)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	var filtered []Record
	for _, rec := range rows {
		upcoming := !rec.Appointment.Starts().Before(now)
		if scope == "upcoming" && upcoming || scope == "past" && !upcoming {
			filtered = append(filtered, rec)
		}
	}
	sort.Slice(filtered, func(i, j int) bool { return filtered[i].Appointment.Starts().Before(filtered[j].Appointment.Starts()) })
	if offset >= len(filtered) {
		return []Record{}, nil
	}
	end := offset + limit
	if end > len(filtered) {
		end = len(filtered)
	}
	return filtered[offset:end], nil
}

func (s *Service) offer(ctx context.Context, locationID platform.LocationID, serviceIDs []platform.ServiceID) (LocationView, BusinessView, []ServiceView, error) {
	if len(serviceIDs) < 1 || len(serviceIDs) > 10 {
		return LocationView{}, BusinessView{}, nil, ErrInvalid
	}
	location, err := s.reader.Location(ctx, locationID)
	if err != nil {
		return LocationView{}, BusinessView{}, nil, ErrNotFound
	}
	business, err := s.reader.Business(ctx, location.BusinessID)
	if err != nil {
		return LocationView{}, BusinessView{}, nil, err
	}
	services := make([]ServiceView, 0, len(serviceIDs))
	for _, id := range serviceIDs {
		service, err := s.reader.Service(ctx, id)
		if err != nil || service.BusinessID != business.ID {
			return LocationView{}, BusinessView{}, nil, ErrNotFound
		}
		services = append(services, service)
	}
	if !business.Accepting || location.State != "active" {
		return LocationView{}, BusinessView{}, nil, ErrNotBookable
	}
	for _, service := range services {
		if service.State != "active" {
			return LocationView{}, BusinessView{}, nil, ErrNotBookable
		}
	}
	return location, business, services, nil
}

func linesFrom(services []ServiceView) ([]Line, error) {
	lines := make([]Line, 0, len(services))
	for _, service := range services {
		line, err := NewLine(service.ID, service.Name, service.Duration, service.PriceMinor)
		if err != nil {
			return nil, ErrInvalid
		}
		lines = append(lines, line)
	}
	return lines, nil
}

func totalDuration(services []ServiceView) int {
	total := 0
	for _, service := range services {
		total += service.Duration
	}
	return total
}

func (s *Service) candidates(ctx context.Context, business platform.BusinessID, location platform.LocationID, services []platform.ServiceID, only *platform.ProfessionalID) ([]ProfessionalView, error) {
	people, err := s.reader.Professionals(ctx, business)
	if err != nil {
		return nil, err
	}
	var out []ProfessionalView
	for _, person := range people {
		if only != nil && person.ID != *only {
			continue
		}
		if eligibleAll(person, location, services) {
			out = append(out, person)
		}
	}
	return out, nil
}

func chooseOpen(people []ProfessionalView, only *platform.ProfessionalID, open func(ProfessionalView) error) (ProfessionalView, error) {
	var chosen ProfessionalView
	found := false
	var last error = ErrProfessionalUnavailable
	taken := false
	if len(people) == 0 {
		return ProfessionalView{}, ErrProfessionalUnavailable
	}
	for _, person := range people {
		err := open(person)
		if err != nil {
			if err == ErrTimeTaken {
				taken = true
			}
			last = err
			continue
		}
		if only != nil {
			return person, nil
		}
		if !found || platform.LessProfessional(person.ID, chosen.ID) {
			chosen = person
			found = true
		}
	}
	if !found {
		if taken {
			return ProfessionalView{}, ErrTimeTaken
		}
		return ProfessionalView{}, last
	}
	return chosen, nil
}

func fitsHours(location LocationView, person ProfessionalView, service ServiceView, start time.Time, loc *time.Location) bool {
	day := civilDate(start, loc)
	locOpen, locClose, ok1 := hoursFor(location.Hours, day)
	proOpen, proClose, ok2 := hoursFor(assignmentHours(person, location.ID), day)
	if !ok1 || !ok2 {
		return false
	}
	min := start.Hour()*60 + start.Minute()
	startMin := locOpen
	if proOpen > startMin {
		startMin = proOpen
	}
	endMin := locClose
	if proClose < endMin {
		endMin = proClose
	}
	return min >= startMin && min+service.Duration <= endMin
}

func (s *Service) busy(ctx context.Context, business platform.BusinessID) ([]TimeBlock, []Record, error) {
	blocks, err := s.repo.ListBlocks(ctx, business)
	if err != nil {
		return nil, nil, err
	}
	visits, err := s.repo.ListByBusiness(ctx, business)
	if err != nil {
		return nil, nil, err
	}
	return blocks, visits, nil
}

func (s *Service) canSee(ctx context.Context, actor Actor, rec Record) bool {
	if rec.Appointment.ClientID() == actor.AccountID {
		return true
	}
	if business, err := s.reader.Business(ctx, rec.Appointment.BusinessID()); err == nil && business.OwnerID == actor.AccountID {
		return true
	}
	people, err := s.reader.ProfessionalsByEmail(ctx, strings.ToLower(actor.Email))
	if err != nil {
		return false
	}
	for _, person := range people {
		if person.ID == rec.Appointment.ProfessionalID() && person.BusinessID == rec.Appointment.BusinessID() {
			return true
		}
	}
	return false
}

func (s *Service) message(to, subject, lead string, rec Record, change string) (Mail, error) {
	id, err := platform.NewMailID(s.ids)
	if err != nil {
		return Mail{}, err
	}
	loc, err := time.LoadLocation(rec.Appointment.TimeZone())
	if err != nil {
		loc = time.UTC
	}
	body := lead + "\nLocation: " + rec.LocationName + "\n" + serviceLines(rec.Appointment) + "\nProfessional: " + rec.ProfessionalName +
		"\nStart: " + rec.Appointment.Starts().In(loc).Format(time.RFC3339) + "\nEnd: " + rec.Appointment.Ends().In(loc).Format(time.RFC3339)
	if change != "" {
		body += "\nChanged: " + change
	}
	return Mail{ID: id, To: to, Subject: subject, Body: body, CreatedAt: s.clock.Now()}, nil
}

func startsFor(location LocationView, person ProfessionalView, service ServiceView, day time.Time, loc *time.Location, now time.Time, notice time.Duration, blocks []TimeBlock, visits []Record, ignore platform.AppointmentID) []Slot {
	locOpen, locClose, ok1 := hoursFor(location.Hours, day)
	proOpen, proClose, ok2 := hoursFor(assignmentHours(person, location.ID), day)
	if !ok1 || !ok2 {
		return nil
	}
	startMin := locOpen
	if proOpen > startMin {
		startMin = proOpen
	}
	endMin := locClose
	if proClose < endMin {
		endMin = proClose
	}
	var slots []Slot
	for min := startMin; min+service.Duration <= endMin; min += 15 {
		start := time.Date(day.Year(), day.Month(), day.Day(), min/60, min%60, 0, 0, loc)
		if rejectStart(start, now, notice, loc, service.Duration, person.ID, location.ID, blocks, visits, ignore) == nil {
			slots = append(slots, Slot{
				Start: start, End: start.Add(time.Duration(service.Duration) * time.Minute),
				ProfessionalID: person.ID, ProfessionalName: person.Name,
			})
		}
	}
	return slots
}

func startAllowed(location LocationView, person ProfessionalView, service ServiceView, start time.Time, loc *time.Location, now time.Time, notice time.Duration, blocks []TimeBlock, visits []Record, ignore platform.AppointmentID) bool {
	if !onGrid(start) || !withinHorizon(start, now, loc) {
		return false
	}
	day := civilDate(start, loc)
	for _, slot := range startsFor(location, person, service, day, loc, now, notice, blocks, visits, ignore) {
		if slot.Start.Equal(start) {
			return true
		}
	}
	return false
}

func rejectStart(start, now time.Time, notice time.Duration, loc *time.Location, duration int, professional platform.ProfessionalID, location platform.LocationID, blocks []TimeBlock, visits []Record, ignore platform.AppointmentID) error {
	if !onGrid(start) || !withinHorizon(start, now, loc) || start.Before(now) || start.Before(now.Add(notice)) {
		return ErrProfessionalUnavailable
	}
	end := start.Add(time.Duration(duration) * time.Minute)
	for _, block := range blocks {
		if block.blocks(professional, location, start, end) {
			return ErrProfessionalUnavailable
		}
	}
	for _, visit := range visits {
		appt := visit.Appointment
		if appt.ID() == ignore || appt.Status() != statusBooked || appt.ProfessionalID() != professional {
			continue
		}
		if overlaps(appt.Starts(), appt.Ends(), start, end) {
			return ErrTimeTaken
		}
	}
	return nil
}
