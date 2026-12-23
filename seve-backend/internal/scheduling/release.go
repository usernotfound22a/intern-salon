package scheduling

import (
	"context"
	"strings"
	"time"

	"seve/internal/platform"
)

// Snapshot is the booked visits, blocks, and active waits visible inside one transaction.
type Snapshot struct {
	Visits []Record
	Blocks []TimeBlock
	Waits  []Wait
}

// Decider chooses wait effects from the state before and after an appointment write.
// A nil decider leaves waits unread. The function may read the catalog and must not
// call the scheduling repository.
type Decider func(ctx context.Context, before, after Snapshot) (Effect, error)

// Effect is the wait changes applied before the appointment transaction commits.
type Effect struct {
	Openings []Opening
	Clear    []platform.WaitID
	Ends     []End
}

// Opening is one email queued for a wait that became bookable.
type Opening struct {
	WaitID platform.WaitID
	Mail   Mail
}

// End moves an active wait to a terminal status.
type End struct {
	WaitID platform.WaitID
	Status string
}

func (s *Service) release(actor platform.AccountID) Decider {
	return func(ctx context.Context, before, after Snapshot) (Effect, error) {
		return s.effects(ctx, actor, before, after, false)
	}
}

func (s *Service) absorb() Decider {
	return func(ctx context.Context, before, after Snapshot) (Effect, error) {
		return s.effects(ctx, platform.AccountID{}, before, after, true)
	}
}

func (s *Service) effects(ctx context.Context, actor platform.AccountID, before, after Snapshot, absorb bool) (Effect, error) {
	var effect Effect
	now := s.clock.Now()
	for _, wait := range before.Waits {
		if wait.Status() != statusActive {
			continue
		}
		if wait.AccountClosed() || strings.TrimSpace(wait.Email()) == "" {
			effect.Ends = append(effect.Ends, End{WaitID: wait.ID(), Status: statusWaitClosed})
			continue
		}
		business, err := s.reader.Business(ctx, wait.BusinessID())
		if err != nil {
			return Effect{}, err
		}
		notice := time.Duration(business.Minimum) * time.Minute
		if wait.Starts().Before(now.Add(notice)) {
			effect.Ends = append(effect.Ends, End{WaitID: wait.ID(), Status: statusWaitExpired})
			continue
		}
		menu, ok, err := s.waitMenu(ctx, wait)
		if err != nil {
			return Effect{}, err
		}
		beforeOpen := ok && menu.bookable(wait.Starts(), now, before.Blocks, before.Visits)
		afterOpen := ok && menu.bookable(wait.Starts(), now, after.Blocks, after.Visits)
		_, hasOpening := wait.OpeningMailID()
		if holdsMatching(after.Visits, wait) {
			effect.Ends = append(effect.Ends, End{WaitID: wait.ID(), Status: statusBooked})
			continue
		}
		if absorb {
			if beforeOpen && !afterOpen && hasOpening {
				effect.Clear = append(effect.Clear, wait.ID())
			}
			continue
		}
		if wait.ClientID() == actor {
			if !afterOpen && hasOpening {
				effect.Clear = append(effect.Clear, wait.ID())
			}
			continue
		}
		if !afterOpen {
			if hasOpening {
				effect.Clear = append(effect.Clear, wait.ID())
			}
			continue
		}
		if beforeOpen || hasOpening {
			continue
		}
		mail, err := s.openingMail(wait, menu)
		if err != nil {
			return Effect{}, err
		}
		effect.Openings = append(effect.Openings, Opening{WaitID: wait.ID(), Mail: mail})
	}
	return effect, nil
}

type waitMenu struct {
	location LocationView
	business BusinessView
	services []ServiceView
	people   []ProfessionalView
	loc      *time.Location
}

func (s *Service) waitMenu(ctx context.Context, wait Wait) (waitMenu, bool, error) {
	location, err := s.reader.Location(ctx, wait.LocationID())
	if err != nil {
		return waitMenu{}, false, err
	}
	business, err := s.reader.Business(ctx, location.BusinessID)
	if err != nil {
		return waitMenu{}, false, err
	}
	if !business.Accepting || location.State != "active" {
		return waitMenu{}, false, nil
	}
	loc, err := time.LoadLocation(location.TimeZone)
	if err != nil {
		loc = time.UTC
	}
	services := make([]ServiceView, 0, len(wait.ServiceIDs()))
	for _, id := range wait.ServiceIDs() {
		service, err := s.reader.Service(ctx, id)
		if err != nil {
			return waitMenu{}, false, err
		}
		if service.BusinessID != business.ID || service.State != "active" {
			return waitMenu{}, false, nil
		}
		services = append(services, service)
	}
	if len(services) == 0 {
		return waitMenu{}, false, nil
	}
	people, err := s.candidates(ctx, business.ID, location.ID, wait.ServiceIDs(), wait.ProfessionalID())
	if err != nil {
		return waitMenu{}, false, err
	}
	if len(people) == 0 {
		return waitMenu{}, false, nil
	}
	return waitMenu{location: location, business: business, services: services, people: people, loc: loc}, true, nil
}

func (m waitMenu) bookable(start, now time.Time, blocks []TimeBlock, visits []Record) bool {
	start = start.In(m.loc)
	notice := time.Duration(m.business.Minimum) * time.Minute
	span := ServiceView{Duration: totalDuration(m.services)}
	for _, person := range m.people {
		if !fitsHours(m.location, person, span, start, m.loc) {
			continue
		}
		if rejectStart(start, now, notice, m.loc, span.Duration, person.ID, m.location.ID, blocks, visits, platform.AppointmentID{}) == nil {
			return true
		}
	}
	return false
}

func (s *Service) openingMail(wait Wait, menu waitMenu) (Mail, error) {
	id, err := platform.NewMailID(s.ids)
	if err != nil {
		return Mail{}, err
	}
	start := wait.Starts().In(menu.loc)
	end := start.Add(time.Duration(totalDuration(menu.services)) * time.Minute)
	name := ""
	anyProfessional := wait.ProfessionalID() == nil
	if !anyProfessional {
		for _, person := range menu.people {
			if person.ID == *wait.ProfessionalID() {
				name = person.Name
			}
		}
	}
	return Mail{
		ID: id, To: wait.Email(), Subject: openingSubject,
		Body:      openingBody(menu.location.Name, menu.services, menu.business.Currency, name, anyProfessional, start, end),
		CreatedAt: s.clock.Now(),
	}, nil
}
