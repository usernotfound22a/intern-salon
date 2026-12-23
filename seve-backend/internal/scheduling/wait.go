package scheduling

import (
	"context"
	"errors"
	"strings"
	"time"

	"seve/internal/platform"
)

// Wait is one client's request to be told when a start opens. It does not reserve the time.
type Wait struct {
	id           platform.WaitID
	client       platform.AccountID
	business     platform.BusinessID
	location     platform.LocationID
	professional *platform.ProfessionalID
	services     []platform.ServiceID
	serviceKey   string
	starts       time.Time
	status       string
	opening      *platform.MailID
	created      time.Time
	email        string
	closed       bool
}

// WaitRecord is a wait plus the current menu values shown to the client.
type WaitRecord struct {
	Wait             Wait
	LocationName     string
	TimeZone         string
	Services         []ServiceView
	ProfessionalName string
}

// NewWait stores an active request. created is the caller's clock.
func NewWait(id platform.WaitID, client platform.AccountID, business platform.BusinessID, location platform.LocationID, professional *platform.ProfessionalID, serviceIDs []platform.ServiceID, start, created time.Time) (Wait, error) {
	if id.IsZero() || client.IsZero() || business.IsZero() || location.IsZero() || start.IsZero() || created.IsZero() {
		return Wait{}, ErrInvalid
	}
	if len(serviceIDs) < 1 || len(serviceIDs) > 10 {
		return Wait{}, ErrInvalid
	}
	ids := make([]platform.ServiceID, len(serviceIDs))
	for i, serviceID := range serviceIDs {
		if serviceID.IsZero() {
			return Wait{}, ErrInvalid
		}
		ids[i] = serviceID
	}
	var named *platform.ProfessionalID
	if professional != nil {
		if professional.IsZero() {
			return Wait{}, ErrInvalid
		}
		copyID := *professional
		named = &copyID
	}
	return Wait{
		id: id, client: client, business: business, location: location, professional: named,
		services: ids, serviceKey: serviceKey(ids), starts: start, status: statusActive, created: created,
	}, nil
}

// LoadWait rebuilds a stored row, including a terminal status.
func LoadWait(id platform.WaitID, client platform.AccountID, business platform.BusinessID, location platform.LocationID, professional *platform.ProfessionalID, serviceIDs []platform.ServiceID, start time.Time, status string, opening *platform.MailID, created time.Time, email string, closed bool) Wait {
	ids := append([]platform.ServiceID(nil), serviceIDs...)
	var named *platform.ProfessionalID
	if professional != nil && !professional.IsZero() {
		copyID := *professional
		named = &copyID
	}
	var mail *platform.MailID
	if opening != nil && !opening.IsZero() {
		copyID := *opening
		mail = &copyID
	}
	return Wait{
		id: id, client: client, business: business, location: location, professional: named,
		services: ids, serviceKey: serviceKey(ids), starts: start, status: status, opening: mail,
		created: created, email: email, closed: closed,
	}
}

func serviceKey(ids []platform.ServiceID) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = id.String()
	}
	return strings.Join(parts, ",")
}

func (w Wait) ID() platform.WaitID             { return w.id }
func (w Wait) ClientID() platform.AccountID    { return w.client }
func (w Wait) BusinessID() platform.BusinessID { return w.business }
func (w Wait) LocationID() platform.LocationID { return w.location }
func (w Wait) ServiceKey() string              { return w.serviceKey }
func (w Wait) Starts() time.Time               { return w.starts }
func (w Wait) Status() string                  { return w.status }
func (w Wait) CreatedAt() time.Time            { return w.created }
func (w Wait) Email() string                   { return w.email }
func (w Wait) AccountClosed() bool             { return w.closed }

// ProfessionalID is nil when the client asked for any qualifying professional.
func (w Wait) ProfessionalID() *platform.ProfessionalID {
	if w.professional == nil {
		return nil
	}
	id := *w.professional
	return &id
}

// ServiceIDs returns the services in the order the client asked for.
func (w Wait) ServiceIDs() []platform.ServiceID {
	return append([]platform.ServiceID(nil), w.services...)
}

// OpeningMailID reports the mail queued for the current opening, if any.
func (w Wait) OpeningMailID() (platform.MailID, bool) {
	if w.opening == nil {
		return platform.MailID{}, false
	}
	return *w.opening, true
}

// WithAccount records the address release uses when it decides whether to write.
func (w Wait) WithAccount(email string, closed bool) Wait {
	w.email = email
	w.closed = closed
	return w
}

// WithOpening stores the mail row queued for this opening.
func (w Wait) WithOpening(id platform.MailID) Wait {
	w.opening = &id
	return w
}

// WithoutOpening clears the current opening so a later one can be queued.
func (w Wait) WithoutOpening() Wait {
	w.opening = nil
	return w
}

// Leave ends an active request because the client withdrew it.
func (w Wait) Leave() (Wait, error) { return w.transition(statusWaitLeft) }

// MarkBooked ends an active request because the client confirmed that start.
func (w Wait) MarkBooked() (Wait, error) { return w.transition(statusBooked) }

// Expire ends an active request because the start is inside the booking notice.
func (w Wait) Expire() (Wait, error) { return w.transition(statusWaitExpired) }

// Close ends an active request because the account can no longer be mailed.
func (w Wait) Close() (Wait, error) { return w.transition(statusWaitClosed) }

func (w Wait) transition(next string) (Wait, error) {
	switch next {
	case statusWaitLeft, statusBooked, statusWaitExpired, statusWaitClosed:
	default:
		return w, ErrInvalid
	}
	if w.status != statusActive {
		return w, ErrInvalid
	}
	w.status = next
	return w, nil
}

// JoinWait stores a notification request after a lost confirmation. It does not create a visit.
func (s *Service) JoinWait(ctx context.Context, actor Actor, locationID platform.LocationID, serviceIDs []platform.ServiceID, professionalID *platform.ProfessionalID, start time.Time) (WaitRecord, bool, error) {
	location, business, services, err := s.offer(ctx, locationID, serviceIDs)
	if err != nil {
		return WaitRecord{}, false, err
	}
	loc, err := time.LoadLocation(location.TimeZone)
	if err != nil {
		loc = time.UTC
	}
	start = start.In(loc)
	people, err := s.candidates(ctx, business.ID, location.ID, serviceIDs, professionalID)
	if err != nil {
		return WaitRecord{}, false, err
	}
	if len(people) == 0 {
		return WaitRecord{}, false, ErrProfessionalUnavailable
	}
	blocks, visits, err := s.busy(ctx, business.ID)
	if err != nil {
		return WaitRecord{}, false, err
	}
	notice := time.Duration(business.Minimum) * time.Minute
	span := ServiceView{Duration: totalDuration(services)}
	end := start.Add(time.Duration(span.Duration) * time.Minute)
	open, other, self, unavailable := false, false, false, false
	var taken []platform.ProfessionalID
	for _, person := range people {
		if !fitsHours(location, person, span, start, loc) {
			unavailable = true
			continue
		}
		reason := rejectStart(start, s.clock.Now(), notice, loc, span.Duration, person.ID, location.ID, blocks, visits, platform.AppointmentID{})
		switch {
		case reason == nil:
			open = true
		case errors.Is(reason, ErrTimeTaken):
			if overlappedByOther(visits, actor.AccountID, person.ID, start, end) {
				other = true
				taken = append(taken, person.ID)
			} else {
				self = true
			}
		default:
			unavailable = true
		}
	}
	if open {
		return WaitRecord{}, false, ErrTimeOpen
	}
	if !other {
		if self && !unavailable {
			return WaitRecord{}, false, ErrAlreadyBooked
		}
		return WaitRecord{}, false, ErrProfessionalUnavailable
	}
	id, err := platform.NewWaitID(s.ids)
	if err != nil {
		return WaitRecord{}, false, err
	}
	name := ""
	if professionalID != nil {
		for _, person := range people {
			if person.ID == *professionalID {
				name = person.Name
			}
		}
	}
	wait, err := NewWait(id, actor.AccountID, business.ID, location.ID, professionalID, serviceIDs, start, s.clock.Now())
	if err != nil {
		return WaitRecord{}, false, err
	}
	wait = wait.WithAccount(actor.Email, false)
	saved, created, err := s.repo.SaveWait(ctx, wait, span.Duration, taken)
	if err != nil {
		return WaitRecord{}, false, err
	}
	return WaitRecord{
		Wait: saved, LocationName: location.Name, TimeZone: location.TimeZone,
		Services: services, ProfessionalName: name,
	}, created, nil
}

// ListWaits returns the caller's active waits in start order and expires those inside the notice.
func (s *Service) ListWaits(ctx context.Context, actor Actor) ([]WaitRecord, error) {
	rows, err := s.repo.ListActiveWaits(ctx, actor.AccountID)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	keep := make([]Wait, 0, len(rows))
	var expire []platform.WaitID
	for _, wait := range rows {
		business, err := s.reader.Business(ctx, wait.BusinessID())
		if err != nil {
			return nil, err
		}
		notice := time.Duration(business.Minimum) * time.Minute
		if wait.Starts().Before(now.Add(notice)) {
			expire = append(expire, wait.ID())
			continue
		}
		keep = append(keep, wait)
	}
	if len(expire) > 0 {
		if err := s.repo.ExpireWaits(ctx, expire); err != nil {
			return nil, err
		}
	}
	out := make([]WaitRecord, 0, len(keep))
	for _, wait := range keep {
		rec, err := s.presentWait(ctx, wait)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, nil
}

// LeaveWait withdraws one active wait owned by the caller.
func (s *Service) LeaveWait(ctx context.Context, actor Actor, id platform.WaitID) error {
	return s.repo.LeaveWait(ctx, actor.AccountID, id)
}

// EndWaits closes every active wait for an account and writes no mail.
func (s *Service) EndWaits(ctx context.Context, accountID platform.AccountID) error {
	return s.repo.EndWaits(ctx, accountID)
}

func (s *Service) presentWait(ctx context.Context, wait Wait) (WaitRecord, error) {
	location, err := s.reader.Location(ctx, wait.LocationID())
	if err != nil {
		return WaitRecord{}, err
	}
	services := make([]ServiceView, 0, len(wait.ServiceIDs()))
	for _, id := range wait.ServiceIDs() {
		service, err := s.reader.Service(ctx, id)
		if err != nil {
			return WaitRecord{}, err
		}
		services = append(services, service)
	}
	name := ""
	if professional := wait.ProfessionalID(); professional != nil {
		people, err := s.reader.Professionals(ctx, wait.BusinessID())
		if err != nil {
			return WaitRecord{}, err
		}
		for _, person := range people {
			if person.ID == *professional {
				name = person.Name
			}
		}
	}
	return WaitRecord{
		Wait: wait, LocationName: location.Name, TimeZone: location.TimeZone,
		Services: services, ProfessionalName: name,
	}, nil
}

func overlappedByOther(visits []Record, client platform.AccountID, professional platform.ProfessionalID, start, end time.Time) bool {
	for _, visit := range visits {
		appt := visit.Appointment
		if appt.Status() != statusBooked || appt.ProfessionalID() != professional || appt.ClientID() == client {
			continue
		}
		if overlaps(appt.Starts(), appt.Ends(), start, end) {
			return true
		}
	}
	return false
}

func sameIDs(a, b []platform.ServiceID) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func holdsMatching(visits []Record, wait Wait) bool {
	for _, visit := range visits {
		appt := visit.Appointment
		if appt.Status() != statusBooked || appt.ClientID() != wait.ClientID() || appt.LocationID() != wait.LocationID() {
			continue
		}
		if !appt.Starts().Equal(wait.Starts()) || !sameIDs(appt.ServiceIDs(), wait.ServiceIDs()) {
			continue
		}
		if professional := wait.ProfessionalID(); professional != nil && appt.ProfessionalID() != *professional {
			continue
		}
		return true
	}
	return false
}
