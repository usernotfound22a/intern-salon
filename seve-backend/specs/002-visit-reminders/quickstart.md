# Quickstart: Visit Reminders

Validates the reminder rules in [data-model.md](data-model.md) and the email text in [contracts/reminders.md](contracts/reminders.md). The public HTTP API does not change. Booking setup, when a live process is used, is the one in [../001-service-booking/quickstart.md](../001-service-booking/quickstart.md).

## Prerequisites

- Go 1.27 or newer
- PostgreSQL 16 or newer, only for the database test
- An SMTP catcher, only for the manual hour-before check

## Rules without a database

From the repository root:

```bash
go test ./internal/scheduling/ -count=1
```

Expected:

- A visit agreed more than 24 hours ahead, still booked at the due time, produces one day-before message and, at 60 minutes before the start, one hour-before message. Each is sent once.
- The on-time subjects are `Your visit is one day away` and `Your visit is one hour away`. A send more than 15 minutes after the due time uses the late subject from the contract and still includes the location, service, professional, start, and end.
- A start agreed after a reminder's due time produces no message of that kind. A start agreed with less than 60 minutes remaining produces no reminder.
- At exactly 60 minutes before the start, only the hour-before reminder is produced. At the start instant, nothing is produced.
- A closed account, or an empty client email, records a skip and does not call the sender. The visit status and start stay as they were.
- A second dispatch for the same visit, start, and kind does not call the sender again.
- A failed send leaves no decision row, and a later dispatch inside the window sends once.
- Pausing a location, blocking time, deactivating the professional, and the cancellation notice do not remove a reminder that the window and agreement rules allow.

`go test ./...` still passes with no database and no network.

## One database transaction

```bash
export SEVE_DATABASE_URL=postgres://seve:seve@localhost:5432/seve?sslmode=disable
go test -tags postgres ./internal/postgres/scheduling/ -count=1
```

Expected: the package passes. The reminder test locks one booked visit, writes one `outbound_mail` row with `sent_at` set and one `visit_reminder` row, and a second call adds nothing. A visit whose `start_agreed_at` is null and whose window is open is eligible. Cancelling or moving the start before the dispatch writes no reminder mail for the old start. The send does not change the appointment row.

Skip remains the result when `SEVE_DATABASE_URL` is unset. The default `go test ./...` does not require PostgreSQL.

## Manual hour-before check

Start PostgreSQL and an SMTP catcher on port 1025. Apply migrations by starting the process. `006_reminders.sql` runs with the others.

```bash
export SEVE_HTTP_ADDR=:8080
export SEVE_DATABASE_URL=postgres://seve:seve@localhost:5432/seve?sslmode=disable
export SEVE_CORS_ORIGINS=http://localhost:3000
export SEVE_SMTP_HOST=localhost
export SEVE_SMTP_PORT=1025
export SEVE_SMTP_USERNAME=seve
export SEVE_SMTP_PASSWORD=seve
export SEVE_SMTP_FROM=bookings@example.com
go run ./cmd/seve
```

Expected: the process listens, and it starts the reminder runner beside the mail poller.

Book a visit about 60 minutes ahead, using the booking flow in the service-booking quickstart. The default minimum notice is 15 minutes, so a start 60 minutes ahead on the 15-minute grid is allowed. Within a few seconds the catcher shows one message with subject `Your visit is one hour away` and the location, service, professional, start, and end. It does not show `Your visit is one day away` for that visit.

Query the same visit after the message arrives:

```bash
psql "$SEVE_DATABASE_URL" -c \
  "SELECT r.kind, r.outcome, m.subject, m.sent_at IS NOT NULL AS sent
   FROM visit_reminder r
   JOIN outbound_mail m ON m.id = r.mail_id
   WHERE r.appointment_id = '<appointment-id>';"
```

Expected: one `hour_before` row, outcome `sent`, subject `Your visit is one hour away`, and `sent` true. The appointment status is still `booked`.

Cancel that visit through the existing cancel route. Expected: the cancellation email is `Visit cancelled`. No second reminder is delivered for that start.
