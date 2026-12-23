package scheduling

import (
	"context"
	"sort"
	"sync"
	"time"

	"seve/internal/platform"
)

// MemRepository is a handwritten store for scheduling tests.
type MemRepository struct {
	mu        sync.Mutex
	visits    map[platform.AppointmentID]Record
	blocks    map[platform.TimeBlockID]TimeBlock
	waits     map[platform.WaitID]Wait
	reminders map[reminderKey]reminderRow
	Mail      []Mail
}

// NewMemRepository returns an empty store.
func NewMemRepository() *MemRepository {
	return &MemRepository{
		visits:    map[platform.AppointmentID]Record{},
		blocks:    map[platform.TimeBlockID]TimeBlock{},
		waits:     map[platform.WaitID]Wait{},
		reminders: map[reminderKey]reminderRow{},
	}
}

var _ Repository = (*MemRepository)(nil)

func (m *MemRepository) Book(ctx context.Context, rec Record, mail Mail, decide Decider) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.finish(ctx, rec.Appointment.BusinessID(), decide, func() error {
		if err := m.conflict(rec.Appointment, platform.AppointmentID{}); err != nil {
			return err
		}
		m.visits[rec.Appointment.ID()] = rec
		m.Mail = append(m.Mail, mail)
		return nil
	})
}

func (m *MemRepository) SaveBooked(ctx context.Context, rec Record, mail Mail, decide Decider) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.finish(ctx, rec.Appointment.BusinessID(), decide, func() error {
		current, ok := m.visits[rec.Appointment.ID()]
		if !ok || current.Appointment.Status() != statusBooked {
			return ErrStatusFinal
		}
		if err := m.conflict(rec.Appointment, rec.Appointment.ID()); err != nil {
			return err
		}
		m.visits[rec.Appointment.ID()] = rec
		m.Mail = append(m.Mail, mail)
		return nil
	})
}

func (m *MemRepository) SaveStatus(ctx context.Context, rec Record, mail *Mail, decide Decider) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.finish(ctx, rec.Appointment.BusinessID(), decide, func() error {
		if _, ok := m.visits[rec.Appointment.ID()]; !ok {
			return ErrNotFound
		}
		m.visits[rec.Appointment.ID()] = rec
		if mail != nil {
			m.Mail = append(m.Mail, *mail)
		}
		return nil
	})
}

func (m *MemRepository) finish(ctx context.Context, business platform.BusinessID, decide Decider, apply func() error) error {
	if decide == nil {
		return apply()
	}
	before := m.snapshot(business)
	visits := cloneVisits(m.visits)
	blocks := cloneBlocks(m.blocks)
	waits := cloneWaits(m.waits)
	mail := append([]Mail(nil), m.Mail...)
	restore := func() {
		m.visits, m.blocks, m.waits, m.Mail = visits, blocks, waits, mail
	}
	if err := apply(); err != nil {
		restore()
		return err
	}
	effect, err := decide(ctx, before, m.snapshot(business))
	if err != nil {
		restore()
		return err
	}
	if err := m.applyEffect(effect); err != nil {
		restore()
		return err
	}
	return nil
}

func (m *MemRepository) snapshot(business platform.BusinessID) Snapshot {
	var visits []Record
	for _, rec := range m.visits {
		if rec.Appointment.BusinessID() == business {
			visits = append(visits, rec)
		}
	}
	var blocks []TimeBlock
	for _, block := range m.blocks {
		if block.BusinessID() == business {
			blocks = append(blocks, block)
		}
	}
	var waits []Wait
	for _, wait := range m.waits {
		if wait.business == business && wait.status == statusActive {
			waits = append(waits, wait)
		}
	}
	return Snapshot{Visits: visits, Blocks: blocks, Waits: waits}
}

func (m *MemRepository) applyEffect(effect Effect) error {
	ended := map[platform.WaitID]bool{}
	for _, end := range effect.Ends {
		wait, ok := m.waits[end.WaitID]
		if !ok || wait.status != statusActive {
			continue
		}
		next, err := wait.transition(end.Status)
		if err != nil {
			return err
		}
		m.waits[end.WaitID] = next
		ended[end.WaitID] = true
	}
	for _, id := range effect.Clear {
		if ended[id] {
			continue
		}
		wait, ok := m.waits[id]
		if !ok || wait.status != statusActive {
			continue
		}
		m.waits[id] = wait.WithoutOpening()
	}
	for _, opening := range effect.Openings {
		if ended[opening.WaitID] {
			continue
		}
		wait, ok := m.waits[opening.WaitID]
		if !ok || wait.status != statusActive || wait.opening != nil {
			continue
		}
		m.waits[opening.WaitID] = wait.WithOpening(opening.Mail.ID)
		m.Mail = append(m.Mail, opening.Mail)
	}
	return nil
}

func cloneVisits(in map[platform.AppointmentID]Record) map[platform.AppointmentID]Record {
	out := make(map[platform.AppointmentID]Record, len(in))
	for id, rec := range in {
		out[id] = rec
	}
	return out
}

func cloneBlocks(in map[platform.TimeBlockID]TimeBlock) map[platform.TimeBlockID]TimeBlock {
	out := make(map[platform.TimeBlockID]TimeBlock, len(in))
	for id, block := range in {
		out[id] = block
	}
	return out
}

func cloneWaits(in map[platform.WaitID]Wait) map[platform.WaitID]Wait {
	out := make(map[platform.WaitID]Wait, len(in))
	for id, wait := range in {
		out[id] = wait
	}
	return out
}

func (m *MemRepository) SaveWait(_ context.Context, wait Wait, duration int, candidates []platform.ProfessionalID) (Wait, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.waits == nil {
		m.waits = map[platform.WaitID]Wait{}
	}
	for _, existing := range m.waits {
		if existing.status == statusActive && sameRequest(existing, wait) {
			return existing, false, nil
		}
	}
	active := 0
	for _, existing := range m.waits {
		if existing.client == wait.client && existing.status == statusActive {
			active++
		}
	}
	if active >= 10 {
		return Wait{}, false, ErrWaitLimit
	}
	end := wait.starts.Add(time.Duration(duration) * time.Minute)
	if !stillTaken(m.visits, wait.client, candidates, wait.starts, end) {
		return Wait{}, false, ErrTimeOpen
	}
	m.waits[wait.id] = wait
	return wait, true, nil
}

func sameRequest(a, b Wait) bool {
	return a.client == b.client && a.location == b.location && a.starts.Equal(b.starts) && a.serviceKey == b.serviceKey && sameProfessional(a.professional, b.professional)
}

func sameProfessional(a, b *platform.ProfessionalID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func stillTaken(visits map[platform.AppointmentID]Record, client platform.AccountID, candidates []platform.ProfessionalID, start, end time.Time) bool {
	if len(candidates) == 0 {
		return false
	}
	rows := make([]Record, 0, len(visits))
	for _, rec := range visits {
		rows = append(rows, rec)
	}
	for _, id := range candidates {
		if !overlappedByOther(rows, client, id, start, end) {
			return false
		}
	}
	return true
}

func (m *MemRepository) ListActiveWaits(_ context.Context, client platform.AccountID) ([]Wait, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Wait
	for _, wait := range m.waits {
		if wait.client == client && wait.status == statusActive {
			out = append(out, wait)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].starts.Equal(out[j].starts) {
			return out[i].starts.Before(out[j].starts)
		}
		return out[i].id.String() < out[j].id.String()
	})
	return out, nil
}

func (m *MemRepository) ExpireWaits(_ context.Context, ids []platform.WaitID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range ids {
		wait, ok := m.waits[id]
		if !ok || wait.status != statusActive {
			continue
		}
		next, err := wait.Expire()
		if err != nil {
			return err
		}
		m.waits[id] = next
	}
	return nil
}

func (m *MemRepository) LeaveWait(_ context.Context, client platform.AccountID, id platform.WaitID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	wait, ok := m.waits[id]
	if !ok || wait.client != client || wait.status != statusActive {
		return ErrNotFound
	}
	next, err := wait.Leave()
	if err != nil {
		return ErrNotFound
	}
	m.waits[id] = next
	return nil
}

func (m *MemRepository) EndWaits(_ context.Context, client platform.AccountID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, wait := range m.waits {
		if wait.client != client || wait.status != statusActive {
			continue
		}
		next, err := wait.Close()
		if err != nil {
			return err
		}
		m.waits[id] = next
	}
	return nil
}

func (m *MemRepository) conflict(appt Appointment, ignore platform.AppointmentID) error {
	if appt.Status() != statusBooked {
		return nil
	}
	for _, rec := range m.visits {
		other := rec.Appointment
		if other.ID() == ignore || other.ID() == appt.ID() || other.Status() != statusBooked || other.ProfessionalID() != appt.ProfessionalID() {
			continue
		}
		if overlaps(other.Starts(), other.Ends(), appt.Starts(), appt.Ends()) {
			return ErrTimeTaken
		}
	}
	for _, block := range m.blocks {
		if block.blocks(appt.ProfessionalID(), appt.LocationID(), appt.Starts(), appt.Ends()) {
			return ErrProfessionalUnavailable
		}
	}
	return nil
}

func (m *MemRepository) Get(_ context.Context, id platform.AppointmentID) (Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.visits[id]
	if !ok {
		return Record{}, ErrNotFound
	}
	return rec, nil
}

func (m *MemRepository) ListByClient(_ context.Context, client platform.AccountID) ([]Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Record
	for _, rec := range m.visits {
		if rec.Appointment.ClientID() == client {
			out = append(out, rec)
		}
	}
	return out, nil
}

func (m *MemRepository) ListByBusiness(_ context.Context, business platform.BusinessID) ([]Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Record
	for _, rec := range m.visits {
		if business.IsZero() || rec.Appointment.BusinessID() == business {
			out = append(out, rec)
		}
	}
	return out, nil
}

func (m *MemRepository) CreateBlock(_ context.Context, block TimeBlock) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.blocks[block.ID()] = block
	return nil
}

func (m *MemRepository) ListBlocks(_ context.Context, business platform.BusinessID) ([]TimeBlock, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []TimeBlock
	for _, block := range m.blocks {
		if block.BusinessID() == business {
			out = append(out, block)
		}
	}
	return out, nil
}

func (m *MemRepository) DeleteBlock(_ context.Context, id platform.TimeBlockID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.blocks[id]; !ok {
		return ErrNotFound
	}
	delete(m.blocks, id)
	return nil
}

func (m *MemRepository) GetBlock(_ context.Context, id platform.TimeBlockID) (TimeBlock, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	block, ok := m.blocks[id]
	if !ok {
		return TimeBlock{}, ErrNotFound
	}
	return block, nil
}

type reminderKey struct {
	appointment platform.AppointmentID
	start       int64
	kind        string
}

type reminderRow struct {
	outcome string
	mailID  platform.MailID
}

func (m *MemRepository) DueCandidates(_ context.Context, now time.Time, limit int) ([]ReminderCandidate, error) {
	if limit <= 0 {
		limit = reminderBatch
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.reminders == nil {
		m.reminders = map[reminderKey]reminderRow{}
	}
	type item struct {
		candidate ReminderCandidate
		start     time.Time
	}
	var items []item
	for id, rec := range m.visits {
		if rec.Appointment.Status() != statusBooked {
			continue
		}
		for _, kind := range []string{KindDayBefore, KindHourBefore} {
			due, open := reminderWindow(rec.Appointment.Starts(), kind, now)
			if !open || !eligibleAgreement(rec.Appointment.StartAgreedAt(), due) {
				continue
			}
			key := reminderKey{appointment: id, start: rec.Appointment.Starts().UTC().UnixNano(), kind: kind}
			if _, exists := m.reminders[key]; exists {
				continue
			}
			items = append(items, item{candidate: ReminderCandidate{AppointmentID: id, Kind: kind}, start: rec.Appointment.Starts()})
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if !items[i].start.Equal(items[j].start) {
			return items[i].start.Before(items[j].start)
		}
		return items[i].candidate.Kind < items[j].candidate.Kind
	})
	if len(items) > limit {
		items = items[:limit]
	}
	out := make([]ReminderCandidate, len(items))
	for i, item := range items {
		out[i] = item.candidate
	}
	return out, nil
}

func (m *MemRepository) DeliverReminder(_ context.Context, id platform.AppointmentID, kind string, _ time.Time, decide func(Record) (Decision, error)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.reminders == nil {
		m.reminders = map[reminderKey]reminderRow{}
	}
	rec, ok := m.visits[id]
	if !ok {
		return nil
	}
	key := reminderKey{appointment: id, start: rec.Appointment.Starts().UTC().UnixNano(), kind: kind}
	if _, exists := m.reminders[key]; exists {
		return nil
	}
	decision, err := decide(rec)
	if err != nil {
		return err
	}
	switch decision.Action {
	case ActionSend:
		m.reminders[key] = reminderRow{outcome: "sent", mailID: decision.Mail.ID}
		m.Mail = append(m.Mail, decision.Mail)
	case ActionSkip:
		m.reminders[key] = reminderRow{outcome: "skipped"}
	default:
		return nil
	}
	return nil
}
