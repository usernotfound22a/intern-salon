//go:build postgres

package pgscheduling_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"seve/internal/platform"
	"seve/internal/postgres"
	pgscheduling "seve/internal/postgres/scheduling"
	"seve/internal/scheduling"
)

func TestBookedRangesExcludeOverlap(t *testing.T) {
	url := os.Getenv("SEVE_DATABASE_URL")
	if url == "" {
		t.Skip("SEVE_DATABASE_URL is unset")
	}
	ctx := context.Background()
	pool, err := postgres.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	repo := pgscheduling.New(pool)
	gen := platform.RandomGenerator{}
	businessID, _ := platform.NewBusinessID(gen)
	locationID, _ := platform.NewLocationID(gen)
	otherLocation, _ := platform.NewLocationID(gen)
	professionalID, _ := platform.NewProfessionalID(gen)
	otherProfessional, _ := platform.NewProfessionalID(gen)
	clientID, _ := platform.NewAccountID(gen)
	serviceID, _ := platform.NewServiceID(gen)
	start := time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)
	if err := repo.Book(ctx, record(t, gen, businessID, locationID, professionalID, clientID, serviceID, start, "booked"), mail(t, gen), nil); err != nil {
		t.Fatal(err)
	}
	err = repo.Book(ctx, record(t, gen, businessID, otherLocation, professionalID, clientID, serviceID, start.Add(15*time.Minute), "booked"), mail(t, gen), nil)
	if err != scheduling.ErrTimeTaken {
		t.Fatalf("overlap %v", err)
	}
	if err := repo.Book(ctx, record(t, gen, businessID, locationID, otherProfessional, clientID, serviceID, start, "booked"), mail(t, gen), nil); err != nil {
		t.Fatalf("other professional %v", err)
	}
	if err := repo.Book(ctx, record(t, gen, businessID, locationID, professionalID, clientID, serviceID, start, "cancelled_on_time"), mail(t, gen), nil); err != nil {
		t.Fatalf("cancelled overlap %v", err)
	}
}

func TestConcurrentBookingsCannotDoubleBookProfessional(t *testing.T) {
	ctx := context.Background()
	_, repo := openScheduling(t)
	gen := platform.RandomGenerator{}
	businessID, _ := platform.NewBusinessID(gen)
	locationID, _ := platform.NewLocationID(gen)
	professionalID, _ := platform.NewProfessionalID(gen)
	clientID, _ := platform.NewAccountID(gen)
	serviceID, _ := platform.NewServiceID(gen)
	start := time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)

	type request struct {
		record scheduling.Record
		mail   scheduling.Mail
	}
	requests := []request{
		{record: record(t, gen, businessID, locationID, professionalID, clientID, serviceID, start, "booked"), mail: mail(t, gen)},
		{record: record(t, gen, businessID, locationID, professionalID, clientID, serviceID, start, "booked"), mail: mail(t, gen)},
	}
	begin := make(chan struct{})
	results := make(chan error, len(requests))
	var workers sync.WaitGroup
	for _, current := range requests {
		workers.Add(1)
		go func(current request) {
			defer workers.Done()
			<-begin
			results <- repo.Book(ctx, current.record, current.mail, nil)
		}(current)
	}
	close(begin)
	workers.Wait()
	close(results)

	succeeded, taken := 0, 0
	for err := range results {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, scheduling.ErrTimeTaken):
			taken++
		default:
			t.Fatalf("unexpected booking error: %v", err)
		}
	}
	if succeeded != 1 || taken != 1 {
		t.Fatalf("successful bookings %d, time-taken errors %d", succeeded, taken)
	}
	rows, err := repo.ListByBusiness(ctx, businessID)
	if err != nil || len(rows) != 1 {
		t.Fatalf("stored bookings %d, err %v", len(rows), err)
	}
}

func TestDeliverReminderOnce(t *testing.T) {
	ctx := context.Background()
	pool, repo := openScheduling(t)
	gen := platform.RandomGenerator{}
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	rec, email := bookVisit(t, ctx, pool, repo, gen, now.Add(24*time.Hour), nil, false)
	before := appointmentSnapshot(t, ctx, pool, rec.Appointment.ID())
	if !strings.HasSuffix(before, " null") {
		t.Fatalf("agreement %s", before)
	}
	calls := 0
	if err := repo.DeliverReminder(ctx, rec.Appointment.ID(), scheduling.KindDayBefore, now, sendDecision(t, gen, scheduling.KindDayBefore, now, &calls)); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("decide calls %d", calls)
	}
	assertSent(t, ctx, pool, rec.Appointment.ID(), email, "Your visit is one day away")
	if err := repo.DeliverReminder(ctx, rec.Appointment.ID(), scheduling.KindDayBefore, now, sendDecision(t, gen, scheduling.KindDayBefore, now, &calls)); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || reminderCount(t, ctx, pool, rec.Appointment.ID()) != 1 {
		t.Fatalf("second call wrote or sent again: calls %d", calls)
	}
	if got := appointmentSnapshot(t, ctx, pool, rec.Appointment.ID()); got != before {
		t.Fatalf("appointment changed\n%s\n%s", before, got)
	}
}

func TestDeliverReminderSkipAndStale(t *testing.T) {
	ctx := context.Background()
	pool, repo := openScheduling(t)
	gen := platform.RandomGenerator{}
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	start := now.Add(24 * time.Hour)

	t.Run("skip", func(t *testing.T) {
		rec, email := bookVisit(t, ctx, pool, repo, gen, start, nil, true)
		beforeMails := reminderMailCount(t, ctx, pool, email)
		if err := repo.DeliverReminder(ctx, rec.Appointment.ID(), scheduling.KindDayBefore, now, sendDecision(t, gen, scheduling.KindDayBefore, now, new(int))); err != nil {
			t.Fatal(err)
		}
		var outcome string
		var empty bool
		if err := pool.QueryRow(ctx, `SELECT outcome, mail_id IS NULL FROM visit_reminder WHERE appointment_id = $1`, postgres.UUID(rec.Appointment.ID())).Scan(&outcome, &empty); err != nil {
			t.Fatal(err)
		}
		if outcome != "skipped" || !empty {
			t.Fatalf("outcome %s empty %v", outcome, empty)
		}
		if reminderMailCount(t, ctx, pool, email) != beforeMails {
			t.Fatal("skip wrote outbound mail")
		}
	})

	t.Run("cancelled", func(t *testing.T) {
		rec, _ := bookVisit(t, ctx, pool, repo, gen, start, nil, false)
		cancelled := retimed(rec, rec.Appointment.Starts(), rec.Appointment.Ends(), "cancelled_on_time", nil)
		if err := repo.SaveStatus(ctx, cancelled, nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := repo.DeliverReminder(ctx, rec.Appointment.ID(), scheduling.KindDayBefore, now, sendDecision(t, gen, scheduling.KindDayBefore, now, new(int))); err != nil {
			t.Fatal(err)
		}
		if reminderCount(t, ctx, pool, rec.Appointment.ID()) != 0 {
			t.Fatal("cancelled visit wrote a reminder")
		}
	})

	t.Run("moved", func(t *testing.T) {
		rec, _ := bookVisit(t, ctx, pool, repo, gen, start, nil, false)
		far := now.Add(10 * 24 * time.Hour)
		moved := retimed(rec, far, far.Add(45*time.Minute), "booked", &now)
		if err := repo.SaveBooked(ctx, moved, mail(t, gen), nil); err != nil {
			t.Fatal(err)
		}
		if err := repo.DeliverReminder(ctx, rec.Appointment.ID(), scheduling.KindDayBefore, now, sendDecision(t, gen, scheduling.KindDayBefore, now, new(int))); err != nil {
			t.Fatal(err)
		}
		if reminderCount(t, ctx, pool, rec.Appointment.ID()) != 0 {
			t.Fatal("moved visit wrote a reminder for the old start")
		}
	})

	t.Run("sender error", func(t *testing.T) {
		rec, email := bookVisit(t, ctx, pool, repo, gen, start, nil, false)
		before := reminderMailCount(t, ctx, pool, email)
		err := repo.DeliverReminder(ctx, rec.Appointment.ID(), scheduling.KindDayBefore, now, func(scheduling.Record) (scheduling.Decision, error) {
			return scheduling.Decision{}, errors.New("smtp refused")
		})
		if err == nil {
			t.Fatal("expected smtp error")
		}
		if reminderCount(t, ctx, pool, rec.Appointment.ID()) != 0 || reminderMailCount(t, ctx, pool, email) != before {
			t.Fatal("failed send left a row")
		}
	})

	t.Run("professional", func(t *testing.T) {
		agreed := now.Add(-48 * time.Hour)
		businessID, locationID, joID, renamedID := insertProfessionals(t, ctx, pool, gen)
		clientID, _ := platform.NewAccountID(gen)
		serviceID, _ := platform.NewServiceID(gen)
		email := insertAccount(t, ctx, pool, clientID, false)
		id, _ := platform.NewAppointmentID(gen)
		appt := scheduling.LoadAppointment(id, businessID, locationID, joID, clientID, []scheduling.Line{scheduling.LoadLine(serviceID, "Haircut", 45, 2500)}, "USD", start, start.Add(45*time.Minute), "UTC", "booked", &agreed)
		rec := scheduling.Record{Appointment: appt, ClientEmail: email}
		if err := repo.Book(ctx, rec, mail(t, gen), nil); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE appointments SET professional_id = $2 WHERE id = $1`, postgres.UUID(id), postgres.UUID(renamedID)); err != nil {
			t.Fatal(err)
		}
		before := appointmentSnapshot(t, ctx, pool, id)
		if err := repo.DeliverReminder(ctx, id, scheduling.KindDayBefore, now, sendDecision(t, gen, scheduling.KindDayBefore, now, new(int))); err != nil {
			t.Fatal(err)
		}
		var body string
		if err := pool.QueryRow(ctx, `SELECT m.body FROM visit_reminder r JOIN outbound_mail m ON m.id = r.mail_id WHERE r.appointment_id = $1`, postgres.UUID(id)).Scan(&body); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(body, "Professional: Renamed") {
			t.Fatalf("body %s", body)
		}
		if got := appointmentSnapshot(t, ctx, pool, id); got != before {
			t.Fatalf("professional change was not left alone\n%s\n%s", before, got)
		}
	})
}

func openScheduling(t *testing.T) (*pgxpool.Pool, *pgscheduling.Repository) {
	t.Helper()
	url := os.Getenv("SEVE_DATABASE_URL")
	if url == "" {
		t.Skip("SEVE_DATABASE_URL is unset")
	}
	ctx := context.Background()
	pool, err := postgres.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool, pgscheduling.New(pool)
}

func bookVisit(t *testing.T, ctx context.Context, pool *pgxpool.Pool, repo *pgscheduling.Repository, gen platform.Generator, start time.Time, agreed *time.Time, closed bool) (scheduling.Record, string) {
	t.Helper()
	businessID, _ := platform.NewBusinessID(gen)
	locationID, _ := platform.NewLocationID(gen)
	professionalID, _ := platform.NewProfessionalID(gen)
	clientID, _ := platform.NewAccountID(gen)
	serviceID, _ := platform.NewServiceID(gen)
	email := insertAccount(t, ctx, pool, clientID, closed)
	id, err := platform.NewAppointmentID(gen)
	if err != nil {
		t.Fatal(err)
	}
	appt := scheduling.LoadAppointment(id, businessID, locationID, professionalID, clientID, []scheduling.Line{scheduling.LoadLine(serviceID, "Haircut", 45, 2500)}, "USD", start, start.Add(45*time.Minute), "UTC", "booked", agreed)
	rec := scheduling.Record{Appointment: appt, ClientEmail: email}
	if err := repo.Book(ctx, rec, mail(t, gen), nil); err != nil {
		t.Fatal(err)
	}
	return rec, email
}

func insertAccount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id platform.AccountID, closed bool) string {
	t.Helper()
	email := id.String() + "@example.com"
	var closedAt *time.Time
	if closed {
		at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
		closedAt = &at
	}
	if _, err := pool.Exec(ctx, `INSERT INTO accounts (id, name, email, password_hash, closed_at) VALUES ($1, 'Blair', $2, 'x', $3)`, postgres.UUID(id), email, closedAt); err != nil {
		t.Fatal(err)
	}
	return email
}

func insertProfessionals(t *testing.T, ctx context.Context, pool *pgxpool.Pool, gen platform.Generator) (platform.BusinessID, platform.LocationID, platform.ProfessionalID, platform.ProfessionalID) {
	t.Helper()
	businessID, _ := platform.NewBusinessID(gen)
	ownerID, _ := platform.NewAccountID(gen)
	locationID, _ := platform.NewLocationID(gen)
	joID, _ := platform.NewProfessionalID(gen)
	renamedID, _ := platform.NewProfessionalID(gen)
	if _, err := pool.Exec(ctx, `INSERT INTO businesses (id, owner_account_id, name, contact_email, currency, cancellation_notice_minutes, minimum_notice_minutes) VALUES ($1, $2, 'North', 'ada@example.com', 'USD', 1440, 15)`, postgres.UUID(businessID), postgres.UUID(ownerID)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO locations (id, business_id, name, address, city, time_zone, phone, state) VALUES ($1, $2, 'Main', '1 Road', 'Kathmandu', 'UTC', '555', 'active')`, postgres.UUID(locationID), postgres.UUID(businessID)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professionals (id, business_id, name, email, state) VALUES ($1, $2, 'Jo', $3, 'active')`, postgres.UUID(joID), postgres.UUID(businessID), joID.String()+"@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO professionals (id, business_id, name, email, state) VALUES ($1, $2, 'Renamed', $3, 'active')`, postgres.UUID(renamedID), postgres.UUID(businessID), renamedID.String()+"@example.com"); err != nil {
		t.Fatal(err)
	}
	return businessID, locationID, joID, renamedID
}

func sendDecision(t *testing.T, gen platform.Generator, kind string, now time.Time, calls *int) func(scheduling.Record) (scheduling.Decision, error) {
	t.Helper()
	return func(rec scheduling.Record) (scheduling.Decision, error) {
		*calls++
		decision := scheduling.Decide(rec, kind, now)
		if decision.Action != scheduling.ActionSend {
			return decision, nil
		}
		id, err := platform.NewMailID(gen)
		if err != nil {
			return scheduling.Decision{}, err
		}
		decision.Mail.ID = id
		decision.Mail.CreatedAt = now
		return decision, nil
	}
}

func retimed(rec scheduling.Record, start, end time.Time, status string, agreed *time.Time) scheduling.Record {
	a := rec.Appointment
	rec.Appointment = scheduling.LoadAppointment(
		a.ID(), a.BusinessID(), a.LocationID(), a.ProfessionalID(), a.ClientID(), a.Lines(),
		a.Currency(), start, end, a.TimeZone(), status, agreed,
	)
	return rec
}

func appointmentSnapshot(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id platform.AppointmentID) string {
	t.Helper()
	var status, zone, location, professional string
	var starts, ends time.Time
	var agreed pgtype.Timestamptz
	if err := pool.QueryRow(ctx, `SELECT status, starts_at, ends_at, location_id::text, professional_id::text, time_zone, start_agreed_at FROM appointments WHERE id = $1`, postgres.UUID(id)).Scan(&status, &starts, &ends, &location, &professional, &zone, &agreed); err != nil {
		t.Fatal(err)
	}
	agreedText := "null"
	if agreed.Valid {
		agreedText = agreed.Time.UTC().Format(time.RFC3339Nano)
	}
	return fmt.Sprintf("%s %s %s %s %s %s %s", status, starts.UTC().Format(time.RFC3339Nano), ends.UTC().Format(time.RFC3339Nano), location, professional, zone, agreedText)
}

func reminderCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id platform.AppointmentID) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM visit_reminder WHERE appointment_id = $1`, postgres.UUID(id)).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func reminderMailCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, email string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM outbound_mail WHERE to_address = $1 AND subject LIKE 'Your visit%'`, email).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func assertSent(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id platform.AppointmentID, email, subject string) {
	t.Helper()
	var kind, outcome, to, gotSubject string
	var sent bool
	err := pool.QueryRow(ctx, `
		SELECT r.kind, r.outcome, m.to_address, m.subject, m.sent_at IS NOT NULL
		FROM visit_reminder r JOIN outbound_mail m ON m.id = r.mail_id
		WHERE r.appointment_id = $1`, postgres.UUID(id)).Scan(&kind, &outcome, &to, &gotSubject, &sent)
	if err != nil {
		t.Fatal(err)
	}
	if kind != scheduling.KindDayBefore || outcome != "sent" || to != email || gotSubject != subject || !sent {
		t.Fatalf("kind %s outcome %s to %s subject %s sent %v", kind, outcome, to, gotSubject, sent)
	}
}

func record(t *testing.T, gen platform.Generator, business platform.BusinessID, location platform.LocationID, professional platform.ProfessionalID, client platform.AccountID, service platform.ServiceID, start time.Time, status string) scheduling.Record {
	t.Helper()
	id, err := platform.NewAppointmentID(gen)
	if err != nil {
		t.Fatal(err)
	}
	appt := scheduling.LoadAppointment(id, business, location, professional, client, []scheduling.Line{scheduling.LoadLine(service, "Haircut", 45, 2500)}, "USD", start, start.Add(45*time.Minute), "UTC", status, nil)
	return scheduling.Record{Appointment: appt, ClientEmail: "blair@example.com"}
}

func mail(t *testing.T, gen platform.Generator) scheduling.Mail {
	t.Helper()
	id, err := platform.NewMailID(gen)
	if err != nil {
		t.Fatal(err)
	}
	return scheduling.Mail{ID: id, To: "blair@example.com", Subject: "Visit", Body: "Haircut", CreatedAt: time.Now()}
}

func TestAppointmentLinesShareTheVisit(t *testing.T) {
	ctx := context.Background()
	pool, repo := openScheduling(t)
	gen := platform.RandomGenerator{}
	businessID, _ := platform.NewBusinessID(gen)
	locationID, _ := platform.NewLocationID(gen)
	professionalID, _ := platform.NewProfessionalID(gen)
	clientID, _ := platform.NewAccountID(gen)
	haircutID, _ := platform.NewServiceID(gen)
	colorID, _ := platform.NewServiceID(gen)
	start := time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)
	id, err := platform.NewAppointmentID(gen)
	if err != nil {
		t.Fatal(err)
	}
	lines := []scheduling.Line{
		scheduling.LoadLine(haircutID, "Haircut", 45, 2500),
		scheduling.LoadLine(colorID, "Color", 90, 8000),
	}
	appt := scheduling.LoadAppointment(id, businessID, locationID, professionalID, clientID, lines, "USD", start, start.Add(135*time.Minute), "UTC", "booked", nil)
	if err := repo.Book(ctx, scheduling.Record{Appointment: appt, ClientEmail: "blair@example.com"}, mail(t, gen), nil); err != nil {
		t.Fatal(err)
	}
	var appointments int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM appointments WHERE id = $1`, postgres.UUID(id)).Scan(&appointments); err != nil || appointments != 1 {
		t.Fatalf("appointments %d %v", appointments, err)
	}
	var dropped int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'appointments'
		  AND column_name IN ('service_id', 'service_name', 'duration_minutes', 'price_minor')`).Scan(&dropped); err != nil || dropped != 0 {
		t.Fatalf("dropped columns %d %v", dropped, err)
	}
	rows, err := pool.Query(ctx, `
		SELECT position, service_name, duration_minutes, price_minor
		FROM appointment_lines WHERE appointment_id = $1 ORDER BY position`, postgres.UUID(id))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var position, duration int
		var name string
		var price int64
		if err := rows.Scan(&position, &name, &duration, &price); err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%d %s %d %d", position, name, duration, price))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "1 Haircut 45 2500" || got[1] != "2 Color 90 8000" {
		t.Fatalf("lines %v", got)
	}

	otherID, _ := platform.NewAppointmentID(gen)
	overlap := scheduling.LoadAppointment(otherID, businessID, locationID, professionalID, clientID, lines, "USD", start.Add(15*time.Minute), start.Add(150*time.Minute), "UTC", "booked", nil)
	if err := repo.Book(ctx, scheduling.Record{Appointment: overlap, ClientEmail: "blair@example.com"}, mail(t, gen), nil); err != scheduling.ErrTimeTaken {
		t.Fatalf("overlap %v", err)
	}
	var extra, extraLines int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM appointments WHERE id = $1`, postgres.UUID(otherID)).Scan(&extra); err != nil || extra != 0 {
		t.Fatalf("overlap appointment %d %v", extra, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM appointment_lines WHERE appointment_id = $1`, postgres.UUID(otherID)).Scan(&extraLines); err != nil || extraLines != 0 {
		t.Fatalf("overlap lines %d %v", extraLines, err)
	}

	movedStart := start.Add(3 * time.Hour)
	moved := scheduling.LoadAppointment(id, businessID, locationID, professionalID, clientID, lines, "USD", movedStart, movedStart.Add(135*time.Minute), "UTC", "booked", nil)
	if err := repo.SaveBooked(ctx, scheduling.Record{Appointment: moved, ClientEmail: "blair@example.com"}, mail(t, gen), nil); err != nil {
		t.Fatal(err)
	}
	var storedStart time.Time
	if err := pool.QueryRow(ctx, `SELECT starts_at FROM appointments WHERE id = $1`, postgres.UUID(id)).Scan(&storedStart); err != nil || !storedStart.Equal(movedStart) {
		t.Fatalf("moved start %s %v", storedStart, err)
	}
	var still string
	if err := pool.QueryRow(ctx, `
		SELECT string_agg(position::text || ' ' || service_name || ' ' || duration_minutes::text, ',' ORDER BY position)
		FROM appointment_lines WHERE appointment_id = $1`, postgres.UUID(id)).Scan(&still); err != nil || still != "1 Haircut 45,2 Color 90" {
		t.Fatalf("lines after move %s %v", still, err)
	}

	loaded, err := repo.Get(ctx, id)
	if err != nil || len(loaded.Appointment.Lines()) != 2 || loaded.Appointment.Lines()[1].Name() != "Color" {
		t.Fatalf("get %v %+v", err, loaded.Appointment.Lines())
	}
	if _, err := pool.Exec(ctx, `DELETE FROM appointment_lines WHERE appointment_id = $1`, postgres.UUID(id)); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Get(ctx, id); err == nil {
		t.Fatal("appointment with no lines was returned")
	}

	freshID, _ := platform.NewAppointmentID(gen)
	freshStart := start.Add(24 * time.Hour)
	fresh := scheduling.LoadAppointment(freshID, businessID, locationID, professionalID, clientID, lines, "USD", freshStart, freshStart.Add(135*time.Minute), "UTC", "booked", nil)
	if err := repo.Book(ctx, scheduling.Record{Appointment: fresh, ClientEmail: "blair@example.com"}, mail(t, gen), nil); err != nil {
		t.Fatal(err)
	}
	calls := 0
	err = repo.DeliverReminder(ctx, freshID, scheduling.KindDayBefore, freshStart.Add(-24*time.Hour), func(rec scheduling.Record) (scheduling.Decision, error) {
		calls++
		if len(rec.Appointment.Lines()) != 2 || rec.Appointment.Lines()[0].Name() != "Haircut" || rec.Appointment.Lines()[1].Name() != "Color" {
			t.Fatalf("decide lines %+v", rec.Appointment.Lines())
		}
		return scheduling.Decision{Action: scheduling.ActionSkip}, nil
	})
	if err != nil || calls != 1 {
		t.Fatalf("deliver %v calls %d", err, calls)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM appointment_lines WHERE appointment_id = $1`, postgres.UUID(freshID)); err != nil {
		t.Fatal(err)
	}
	calls = 0
	err = repo.DeliverReminder(ctx, freshID, scheduling.KindHourBefore, freshStart.Add(-time.Hour), func(scheduling.Record) (scheduling.Decision, error) {
		calls++
		return scheduling.Decision{Action: scheduling.ActionSkip}, nil
	})
	if err == nil || calls != 0 {
		t.Fatalf("missing lines err %v calls %d", err, calls)
	}
}

func TestWaitReleaseIsTransactional(t *testing.T) {
	ctx := context.Background()
	pool, repo := openScheduling(t)
	gen := platform.RandomGenerator{}
	businessID, _ := platform.NewBusinessID(gen)
	locationID, _ := platform.NewLocationID(gen)
	professionalID, _ := platform.NewProfessionalID(gen)
	clientID, _ := platform.NewAccountID(gen)
	waiterID, _ := platform.NewAccountID(gen)
	serviceID, _ := platform.NewServiceID(gen)
	start := time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)
	rec := record(t, gen, businessID, locationID, professionalID, clientID, serviceID, start, "booked")
	if err := repo.Book(ctx, rec, mail(t, gen), nil); err != nil {
		t.Fatal(err)
	}
	if err := repo.Book(ctx, record(t, gen, businessID, locationID, professionalID, clientID, serviceID, start, "booked"), mail(t, gen), nil); err != scheduling.ErrTimeTaken {
		t.Fatalf("overlap %v", err)
	}
	var appointments, waits int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM appointments WHERE professional_id = $1 AND starts_at = $2`, postgres.UUID(professionalID), start).Scan(&appointments); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM waits WHERE business_id = $1`, postgres.UUID(businessID)).Scan(&waits); err != nil {
		t.Fatal(err)
	}
	if appointments != 1 || waits != 0 {
		t.Fatalf("appointments %d waits %d", appointments, waits)
	}
	waitID, _ := platform.NewWaitID(gen)
	prof := professionalID
	wait, err := scheduling.NewWait(waitID, waiterID, businessID, locationID, &prof, []platform.ServiceID{serviceID}, start, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	saved, created, err := repo.SaveWait(ctx, wait.WithAccount("waiter@example.com", false), 45, []platform.ProfessionalID{professionalID})
	if err != nil || !created {
		t.Fatalf("save %v created %v", err, created)
	}
	cancelled := scheduling.LoadAppointment(rec.Appointment.ID(), businessID, locationID, professionalID, clientID, rec.Appointment.Lines(), "USD", start, start.Add(45*time.Minute), "UTC", "cancelled_on_time", nil)
	fail := func(context.Context, scheduling.Snapshot, scheduling.Snapshot) (scheduling.Effect, error) {
		return scheduling.Effect{}, errors.New("stop")
	}
	var mailsBefore int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM outbound_mail`).Scan(&mailsBefore); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveStatus(ctx, scheduling.Record{Appointment: cancelled, ClientEmail: "blair@example.com"}, &scheduling.Mail{ID: mail(t, gen).ID, To: "blair@example.com", Subject: "Visit cancelled", Body: "cancelled", CreatedAt: time.Now()}, fail); err == nil {
		t.Fatal("decide error was ignored")
	}
	loaded, err := repo.Get(ctx, rec.Appointment.ID())
	if err != nil || loaded.Appointment.Status() != "booked" {
		t.Fatalf("status %s %v", loaded.Appointment.Status(), err)
	}
	var mailsAfter int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM outbound_mail`).Scan(&mailsAfter); err != nil || mailsAfter != mailsBefore {
		t.Fatalf("mails %d %d %v", mailsBefore, mailsAfter, err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM waits WHERE id = $1`, postgres.UUID(saved.ID())).Scan(&status); err != nil || status != "active" {
		t.Fatalf("wait %s %v", status, err)
	}
	openingID, _ := platform.NewMailID(gen)
	decide := func(context.Context, scheduling.Snapshot, scheduling.Snapshot) (scheduling.Effect, error) {
		return scheduling.Effect{Openings: []scheduling.Opening{{WaitID: saved.ID(), Mail: scheduling.Mail{
			ID: openingID, To: "waiter@example.com", Subject: "A time you asked for is open", Body: "open", CreatedAt: time.Now(),
		}}}}, nil
	}
	if err := repo.SaveStatus(ctx, scheduling.Record{Appointment: cancelled, ClientEmail: "blair@example.com"}, &scheduling.Mail{ID: mail(t, gen).ID, To: "blair@example.com", Subject: "Visit cancelled", Body: "cancelled", CreatedAt: time.Now()}, decide); err != nil {
		t.Fatal(err)
	}
	var opening pgtype.UUID
	var sent bool
	if err := pool.QueryRow(ctx, `SELECT opening_mail_id FROM waits WHERE id = $1`, postgres.UUID(saved.ID())).Scan(&opening); err != nil || !opening.Valid {
		t.Fatalf("opening id %v %v", opening, err)
	}
	if err := pool.QueryRow(ctx, `SELECT sent_at IS NOT NULL FROM outbound_mail WHERE id = $1`, postgres.UUID(openingID)).Scan(&sent); err != nil || sent {
		t.Fatalf("sent %v %v", sent, err)
	}
	clear := func(context.Context, scheduling.Snapshot, scheduling.Snapshot) (scheduling.Effect, error) {
		return scheduling.Effect{Clear: []platform.WaitID{saved.ID()}}, nil
	}
	fresh := record(t, gen, businessID, locationID, professionalID, clientID, serviceID, start, "booked")
	var openings int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM outbound_mail WHERE subject = 'A time you asked for is open'`).Scan(&openings); err != nil {
		t.Fatal(err)
	}
	if err := repo.Book(ctx, fresh, mail(t, gen), clear); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT opening_mail_id FROM waits WHERE id = $1`, postgres.UUID(saved.ID())).Scan(&opening); err != nil || opening.Valid {
		t.Fatalf("cleared %v %v", opening, err)
	}
	var openingsAfter int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM outbound_mail WHERE subject = 'A time you asked for is open'`).Scan(&openingsAfter); err != nil || openingsAfter != openings {
		t.Fatalf("openings %d %d %v", openings, openingsAfter, err)
	}
}
