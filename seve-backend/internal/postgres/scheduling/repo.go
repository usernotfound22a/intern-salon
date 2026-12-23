package pgscheduling

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"seve/internal/platform"
	"seve/internal/postgres"
	"seve/internal/scheduling"
)

// Repository stores appointments and the mail written with them.
type Repository struct {
	pool *pgxpool.Pool
}

// New returns a scheduling repository.
func New(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ scheduling.Repository = (*Repository)(nil)

// Book checks the free range, inserts the appointment, and inserts mail in one transaction.
func (r *Repository) Book(ctx context.Context, rec scheduling.Record, mail scheduling.Mail, decide scheduling.Decider) error {
	return r.writeBooked(ctx, rec, mail, false, decide)
}

// SaveBooked updates a booked visit and inserts mail in one transaction.
func (r *Repository) SaveBooked(ctx context.Context, rec scheduling.Record, mail scheduling.Mail, decide scheduling.Decider) error {
	return r.writeBooked(ctx, rec, mail, true, decide)
}

// SaveStatus updates a visit that is leaving or staying in its status, and inserts mail when present.
func (r *Repository) SaveStatus(ctx context.Context, rec scheduling.Record, mail *scheduling.Mail, decide scheduling.Decider) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("save status: %w", err)
	}
	defer tx.Rollback(ctx)
	var before scheduling.Snapshot
	if decide != nil {
		before, err = loadSnapshot(ctx, tx, rec.Appointment.BusinessID(), true)
		if err != nil {
			return err
		}
	}
	tag, err := tx.Exec(ctx, `UPDATE appointments SET status = $2 WHERE id = $1`,
		postgres.UUID(rec.Appointment.ID()), rec.Appointment.Status())
	if err != nil {
		if postgres.SQLState(err) == "23P01" {
			return scheduling.ErrTimeTaken
		}
		return fmt.Errorf("save status: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return scheduling.ErrNotFound
	}
	if mail != nil {
		if err := postgres.InsertMail(ctx, tx, mail.ID, mail.To, mail.Subject, mail.Body, mail.CreatedAt); err != nil {
			return err
		}
	}
	if err := applyDecide(ctx, tx, rec.Appointment.BusinessID(), before, decide); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Get loads one appointment with the names shown to callers.
func (r *Repository) Get(ctx context.Context, id platform.AppointmentID) (scheduling.Record, error) {
	rows, err := r.list(ctx, `a.id = $1`, postgres.UUID(id))
	if err != nil {
		return scheduling.Record{}, err
	}
	if len(rows) == 0 {
		return scheduling.Record{}, scheduling.ErrNotFound
	}
	return rows[0], nil
}

func (r *Repository) writeBooked(ctx context.Context, rec scheduling.Record, mail scheduling.Mail, update bool, decide scheduling.Decider) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("save appointment: %w", err)
	}
	defer tx.Rollback(ctx)
	appt := rec.Appointment
	var before scheduling.Snapshot
	if decide != nil {
		before, err = loadSnapshot(ctx, tx, appt.BusinessID(), true)
		if err != nil {
			return err
		}
	}
	if appt.Status() == "booked" {
		if err := taken(ctx, tx, appt); err != nil {
			return err
		}
		if err := blocked(ctx, tx, appt); err != nil {
			return err
		}
	}
	if update {
		tag, err := tx.Exec(ctx, `
			UPDATE appointments
			SET location_id = $2, professional_id = $3, starts_at = $4, ends_at = $5, time_zone = $6, start_agreed_at = $7
			WHERE id = $1 AND status = 'booked'`,
			postgres.UUID(appt.ID()), postgres.UUID(appt.LocationID()), postgres.UUID(appt.ProfessionalID()),
			appt.Starts(), appt.Ends(), appt.TimeZone(), appt.StartAgreedAt())
		if err != nil {
			if postgres.SQLState(err) == "23P01" {
				return scheduling.ErrTimeTaken
			}
			return fmt.Errorf("save appointment: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return scheduling.ErrStatusFinal
		}
	} else if err := insertAppointment(ctx, tx, appt); err != nil {
		return err
	}
	if !update {
		if err := insertLines(ctx, tx, appt); err != nil {
			return err
		}
	}
	if err := postgres.InsertMail(ctx, tx, mail.ID, mail.To, mail.Subject, mail.Body, mail.CreatedAt); err != nil {
		return err
	}
	if err := applyDecide(ctx, tx, appt.BusinessID(), before, decide); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		if postgres.SQLState(err) == "23P01" {
			return scheduling.ErrTimeTaken
		}
		return fmt.Errorf("save appointment: %w", err)
	}
	return nil
}

func taken(ctx context.Context, tx pgx.Tx, appt scheduling.Appointment) error {
	var overlap bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM appointments
			WHERE professional_id = $1 AND status = 'booked' AND id <> $2
			  AND starts_at < $3 AND ends_at > $4
		)`, postgres.UUID(appt.ProfessionalID()), postgres.UUID(appt.ID()), appt.Ends(), appt.Starts()).Scan(&overlap)
	if err != nil {
		return fmt.Errorf("check appointment: %w", err)
	}
	if overlap {
		return scheduling.ErrTimeTaken
	}
	return nil
}

func blocked(ctx context.Context, tx pgx.Tx, appt scheduling.Appointment) error {
	var hit bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM time_blocks
			WHERE business_id = $1 AND starts_at < $2 AND ends_at > $3
			  AND (
			    (kind = 'professional' AND professional_id = $4)
			    OR (kind = 'location' AND location_id = $5)
			  )
		)`, postgres.UUID(appt.BusinessID()), appt.Ends(), appt.Starts(), postgres.UUID(appt.ProfessionalID()), postgres.UUID(appt.LocationID())).Scan(&hit)
	if err != nil {
		return fmt.Errorf("check block: %w", err)
	}
	if hit {
		return scheduling.ErrProfessionalUnavailable
	}
	return nil
}

func insertAppointment(ctx context.Context, tx pgx.Tx, appt scheduling.Appointment) error {
	if len(appt.Lines()) == 0 {
		return fmt.Errorf("insert appointment: no lines")
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO appointments (
			id, business_id, location_id, professional_id, client_account_id,
			currency, starts_at, ends_at, time_zone, status, start_agreed_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		postgres.UUID(appt.ID()), postgres.UUID(appt.BusinessID()), postgres.UUID(appt.LocationID()),
		postgres.UUID(appt.ProfessionalID()), postgres.UUID(appt.ClientID()),
		appt.Currency(), appt.Starts(), appt.Ends(), appt.TimeZone(), appt.Status(), appt.StartAgreedAt())
	if err != nil {
		if postgres.SQLState(err) == "23P01" {
			return scheduling.ErrTimeTaken
		}
		return fmt.Errorf("insert appointment: %w", err)
	}
	return nil
}

func insertLines(ctx context.Context, tx pgx.Tx, appt scheduling.Appointment) error {
	for i, line := range appt.Lines() {
		_, err := tx.Exec(ctx, `
			INSERT INTO appointment_lines (
				appointment_id, position, service_id, service_name, duration_minutes, price_minor
			) VALUES ($1,$2,$3,$4,$5,$6)`,
			postgres.UUID(appt.ID()), i+1, postgres.UUID(line.ServiceID()), line.Name(), line.Duration(), line.PriceMinor())
		if err != nil {
			return fmt.Errorf("insert appointment line: %w", err)
		}
	}
	return nil
}

const appointmentSelect = `
SELECT a.id, a.business_id, a.location_id, a.professional_id, a.client_account_id,
       a.currency, a.starts_at, a.ends_at,
       a.time_zone, a.status, a.start_agreed_at, COALESCE(l.name, ''), COALESCE(p.name, ''),
       CASE WHEN ac.closed_at IS NULL THEN COALESCE(ac.name, '') ELSE '' END,
       CASE WHEN ac.closed_at IS NULL THEN COALESCE(ac.email, '') ELSE '' END,
       CASE WHEN ac.closed_at IS NULL THEN COALESCE(ac.phone, '') ELSE '' END,
       COALESCE(ac.closed_at IS NOT NULL, false)
FROM appointments a
LEFT JOIN locations l ON l.id = a.location_id
LEFT JOIN professionals p ON p.id = a.professional_id
LEFT JOIN accounts ac ON ac.id = a.client_account_id
`

func (r *Repository) list(ctx context.Context, where string, args ...any) ([]scheduling.Record, error) {
	rows, err := r.pool.Query(ctx, appointmentSelect+` WHERE `+where+` ORDER BY a.starts_at`, args...)
	if err != nil {
		return nil, fmt.Errorf("list appointments: %w", err)
	}
	defer rows.Close()
	out := []scheduling.Record{}
	for rows.Next() {
		rec, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list appointments: %w", err)
	}
	if err := attachLines(ctx, r.pool, out); err != nil {
		return nil, err
	}
	return out, nil
}

type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func attachLines(ctx context.Context, q queryer, recs []scheduling.Record) error {
	if len(recs) == 0 {
		return nil
	}
	ids := make([]platform.AppointmentID, len(recs))
	for i, rec := range recs {
		ids[i] = rec.Appointment.ID()
	}
	rows, err := q.Query(ctx, `
		SELECT appointment_id, service_id, service_name, duration_minutes, price_minor
		FROM appointment_lines
		WHERE appointment_id = ANY($1)
		ORDER BY appointment_id, position`, postgres.UUIDs(ids))
	if err != nil {
		return fmt.Errorf("list appointment lines: %w", err)
	}
	defer rows.Close()
	grouped := map[platform.AppointmentID][]scheduling.Line{}
	for rows.Next() {
		var appointmentID, serviceID pgtype.UUID
		var name string
		var duration int
		var price int64
		if err := rows.Scan(&appointmentID, &serviceID, &name, &duration, &price); err != nil {
			return fmt.Errorf("scan appointment line: %w", err)
		}
		id := postgres.ID[platform.AppointmentID](appointmentID)
		grouped[id] = append(grouped[id], scheduling.LoadLine(postgres.ID[platform.ServiceID](serviceID), name, duration, price))
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("list appointment lines: %w", err)
	}
	for i, rec := range recs {
		lines := grouped[rec.Appointment.ID()]
		if len(lines) == 0 {
			return fmt.Errorf("appointment %s has no lines", rec.Appointment.ID())
		}
		appt := rec.Appointment
		recs[i].Appointment = scheduling.LoadAppointment(
			appt.ID(), appt.BusinessID(), appt.LocationID(), appt.ProfessionalID(), appt.ClientID(),
			lines, appt.Currency(), appt.Starts(), appt.Ends(), appt.TimeZone(), appt.Status(), appt.StartAgreedAt())
	}
	return nil
}

func scanRecord(row pgx.Row) (scheduling.Record, error) {
	var id, businessID, locationID, professionalID, clientID pgtype.UUID
	var currency, zone, status, locationName, professionalName, clientName, clientEmail, clientPhone string
	var starts, ends time.Time
	var agreedAt pgtype.Timestamptz
	var closed bool
	err := row.Scan(&id, &businessID, &locationID, &professionalID, &clientID,
		&currency, &starts, &ends, &zone, &status, &agreedAt,
		&locationName, &professionalName, &clientName, &clientEmail, &clientPhone, &closed)
	if errors.Is(err, pgx.ErrNoRows) {
		return scheduling.Record{}, scheduling.ErrNotFound
	}
	if err != nil {
		return scheduling.Record{}, fmt.Errorf("scan appointment: %w", err)
	}
	appt := scheduling.LoadAppointment(
		postgres.ID[platform.AppointmentID](id), postgres.ID[platform.BusinessID](businessID),
		postgres.ID[platform.LocationID](locationID), postgres.ID[platform.ProfessionalID](professionalID),
		postgres.ID[platform.AccountID](clientID), nil, currency, starts, ends, zone, status, agreedTime(agreedAt))
	return scheduling.Record{
		Appointment: appt, LocationName: locationName, ProfessionalName: professionalName,
		ClientName: clientName, ClientEmail: clientEmail, ClientPhone: clientPhone, ClientClosed: closed,
	}, nil
}

func agreedTime(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	instant := value.Time.UTC()
	return &instant
}

const dueCandidatesSQL = `
SELECT a.id, k.kind
FROM appointments a
CROSS JOIN (VALUES ('day_before'::text), ('hour_before'::text)) AS k(kind)
WHERE a.status = 'booked'
AND NOT EXISTS (
    SELECT 1 FROM visit_reminder r
    WHERE r.appointment_id = a.id AND r.starts_at = a.starts_at AND r.kind = k.kind
)
AND (
    (k.kind = 'day_before'
        AND a.starts_at - interval '24 hours' <= $1
        AND $1 < a.starts_at - interval '1 hour'
        AND (a.start_agreed_at IS NULL OR a.start_agreed_at <= a.starts_at - interval '24 hours'))
    OR (k.kind = 'hour_before'
        AND a.starts_at - interval '1 hour' <= $1
        AND $1 < a.starts_at
        AND (a.start_agreed_at IS NULL OR a.start_agreed_at <= a.starts_at - interval '1 hour'))
)
ORDER BY a.starts_at, k.kind
LIMIT $2`

// DueCandidates lists booked visits with an open reminder and no decision yet.
func (r *Repository) DueCandidates(ctx context.Context, now time.Time, limit int) ([]scheduling.ReminderCandidate, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := r.pool.Query(ctx, dueCandidatesSQL, now.UTC(), limit)
	if err != nil {
		return nil, fmt.Errorf("due reminders: %w", err)
	}
	defer rows.Close()
	out := []scheduling.ReminderCandidate{}
	for rows.Next() {
		var id pgtype.UUID
		var kind string
		if err := rows.Scan(&id, &kind); err != nil {
			return nil, fmt.Errorf("due reminders: %w", err)
		}
		out = append(out, scheduling.ReminderCandidate{AppointmentID: postgres.ID[platform.AppointmentID](id), Kind: kind})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("due reminders: %w", err)
	}
	return out, nil
}

// DeliverReminder locks one visit, asks the caller what to do, and writes that decision.
func (r *Repository) DeliverReminder(ctx context.Context, id platform.AppointmentID, kind string, now time.Time, decide func(scheduling.Record) (scheduling.Decision, error)) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("deliver reminder: %w", err)
	}
	defer tx.Rollback(ctx)
	rec, err := scanRecord(tx.QueryRow(ctx, appointmentSelect+` WHERE a.id = $1 FOR UPDATE OF a`, postgres.UUID(id)))
	if errors.Is(err, scheduling.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	locked := []scheduling.Record{rec}
	if err := attachLines(ctx, tx, locked); err != nil {
		return err
	}
	rec = locked[0]
	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM visit_reminder
			WHERE appointment_id = $1 AND starts_at = $2 AND kind = $3
		)`, postgres.UUID(id), rec.Appointment.Starts(), kind).Scan(&exists); err != nil {
		return fmt.Errorf("deliver reminder: %w", err)
	}
	if exists {
		return nil
	}
	decision, err := decide(rec)
	if err != nil {
		return err
	}
	switch decision.Action {
	case scheduling.ActionSend:
		if decision.Mail.ID == (platform.MailID{}) {
			return fmt.Errorf("deliver reminder: mail id is required")
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO outbound_mail (id, to_address, subject, body, created_at, sent_at)
			VALUES ($1, $2, $3, $4, $5, $5)`,
			postgres.UUID(decision.Mail.ID), decision.Mail.To, decision.Mail.Subject, decision.Mail.Body, now.UTC()); err != nil {
			if postgres.SQLState(err) == "23505" {
				return nil
			}
			return fmt.Errorf("deliver reminder: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO visit_reminder (id, appointment_id, starts_at, kind, outcome, mail_id, created_at)
			VALUES (gen_random_uuid(), $1, $2, $3, 'sent', $4, $5)`,
			postgres.UUID(id), rec.Appointment.Starts(), kind, postgres.UUID(decision.Mail.ID), now.UTC()); err != nil {
			if postgres.SQLState(err) == "23505" {
				return nil
			}
			return fmt.Errorf("deliver reminder: %w", err)
		}
	case scheduling.ActionSkip:
		if _, err := tx.Exec(ctx, `
			INSERT INTO visit_reminder (id, appointment_id, starts_at, kind, outcome, mail_id, created_at)
			VALUES (gen_random_uuid(), $1, $2, $3, 'skipped', NULL, $4)`,
			postgres.UUID(id), rec.Appointment.Starts(), kind, now.UTC()); err != nil {
			if postgres.SQLState(err) == "23505" {
				return nil
			}
			return fmt.Errorf("deliver reminder: %w", err)
		}
	default:
		return nil
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("deliver reminder: %w", err)
	}
	return nil
}
