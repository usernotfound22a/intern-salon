# Quickstart: Slot Waitlist

Validates the wait in [data-model.md](data-model.md) and the HTTP and email contract in [contracts/waits.md](contracts/waits.md). Account, location, service, and professional setup, when a live process is used, is the flow in [../001-service-booking/quickstart.md](../001-service-booking/quickstart.md).

## Prerequisites

- Go 1.27 or newer
- PostgreSQL 16 or newer, only for the database test and the manual booking
- An SMTP catcher on port 1025, only for the manual booking

## Rules without a database

From the repository root:

```bash
go test ./internal/scheduling/ ./internal/scheduling/httpapi/ ./internal/identity/ ./internal/platform/ -count=1
```

Expected:

- `POST /v1/appointments` for a taken start is still `409` `time_taken`. The message is `That time was just taken. Choose another, or ask to be notified if it frees up.` It writes no visit and no wait. A refused move uses that same message and leaves the original visit in place.
- `POST /v1/waits` with that same location, service, professional, and start returns `201`. `reserved` is `false`. No visit is written. A second identical call returns `200` and the same wait id.
- Omitting `professional_id` when every qualifying professional is taken stores `any_professional: true` and omits `professional_id` and `professional_name`.
- A start that is open returns `409` `time_open` and writes no wait. A start blocked only by the caller's own visit returns `409` `already_booked` and writes no wait. Hours, blocks, notice, and a location that is not accepting bookings do not write a wait.
- The eleventh distinct active wait returns `409` `wait_limit`. The first ten remain.
- `GET /v1/waits` returns only the caller's active waits. `GET /v1/schedule` for the owner does not include a wait.
- `DELETE /v1/waits/{waitID}` returns `204`. A later cancellation sends that client no opening email.
- Cancelling another client's visit that makes the waited start bookable queues one email with subject `A time you asked for is open`. The body says the time is not reserved, names the current service, duration, and minor price, and does not name another client. The cancelled time can still be confirmed by a client who was not waiting.
- The client who cancelled, and a closed account, receive no opening email. Complete, no-show, and deleting a block queue none.
- A successful move queues an opening email for the previous time and none for the destination. A refused move leaves the original visit in place and writes no opening email.
- After the opening email is queued, a second evaluation while the start stays bookable does not queue another copy. A later booking by someone else clears that opening. The next cancellation may queue one new email.
- Confirming the waited start ends the wait and still sends `Visit booked`, not the opening subject.
- Closing an account asks scheduling to end that client's active waits and queues no opening email.

`go test ./...` still passes with no database and no network.

## One database transaction

```bash
export SEVE_DATABASE_URL=postgres://seve:seve@localhost:5432/seve?sslmode=disable
go test -tags postgres ./internal/postgres/scheduling/ -count=1
```

Expected: the package passes. A cancellation that makes one active wait bookable updates the appointment, inserts the cancellation mail, inserts one opening mail, and sets that wait's `opening_mail_id` in one transaction. A new booking that covers the waited start clears `opening_mail_id` and does not insert an opening mail. Two overlapping confirms still leave one appointment and no wait row. `008_waits.sql` creates `waits` and `wait_services` and does not rewrite `appointments`.

Skip remains the result when `SEVE_DATABASE_URL` is unset. The default `go test ./...` does not require PostgreSQL.

## Manual lost confirmation

Start PostgreSQL and an SMTP catcher on port 1025. Apply migrations by starting the process. `008_waits.sql` runs with the others.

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

Book a visit as the first client, using the service-booking quickstart. As a second signed-in client, confirm that same start:

```bash
curl -sS -X POST http://localhost:8080/v1/appointments \
  -H "Authorization: Bearer $SECOND" -H 'Content-Type: application/json' \
  -d '{"location_id":"LOCATION_ID","service_id":"SERVICE_ID","professional_id":"PROFESSIONAL_ID","start":"TAKEN_START"}'
```

Expected: `409` and `time_taken`. The schedule still has one visit.

```bash
curl -sS -X POST http://localhost:8080/v1/waits \
  -H "Authorization: Bearer $SECOND" -H 'Content-Type: application/json' \
  -d '{"location_id":"LOCATION_ID","service_id":"SERVICE_ID","professional_id":"PROFESSIONAL_ID","start":"TAKEN_START"}'
```

Expected: `201`. `reserved` is `false`. `GET /v1/waits` with `$SECOND` lists that wait. `GET /v1/schedule` does not.

Cancel the first client's visit. Expected: the catcher receives `Visit cancelled` for the first client and `A time you asked for is open` for the second. A third client can confirm `TAKEN_START` and receive `201` before the second client does.
