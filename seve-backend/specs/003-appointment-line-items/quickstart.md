# Quickstart: Appointment Line Items

Validates the ordered lines in [data-model.md](data-model.md) and the HTTP and email contract in [contracts/appointments.md](contracts/appointments.md). Account, business, and one-service setup, when a live process is used, is the flow in [../001-service-booking/quickstart.md](../001-service-booking/quickstart.md).

## Prerequisites

- Go 1.27 or newer
- PostgreSQL 16 or newer, only for the database test and the manual booking
- An SMTP catcher on port 1025, only for the manual booking

## Rules without a database

From the repository root:

```bash
go test ./internal/scheduling/ ./internal/scheduling/httpapi/ -count=1
```

Expected:

- A request with `service_id` still confirms one line. The response `service_name`, `duration_minutes`, and `price_minor` equal that line. `lines` has length 1.
- A request with `service_ids` of Haircut then Color, and no `service_id`, confirms one visit. Line 1 is Haircut and line 2 is Color. The visit duration is the sum, the visit price is the sum, and the visit end is the start plus that sum. Color's derived start equals Haircut's derived end.
- The same service id twice produces two lines and counts the duration and price twice.
- A list of 11 ids, or an empty `service_ids` without `service_id`, returns `400` and `invalid_body` and writes no visit.
- A body that includes a valid `service_id` books that one service even when `service_ids` is also present, including when that array is longer than 10 or contains a non-UUID.
- A professional who performs only Haircut cannot be booked for Haircut then Color. The response is `409` and `professional_unavailable`.
- When two professionals perform both services and the caller omits `professional_id`, the visit is assigned to the one with the lowest id who is free for the whole range.
- A start that fits Haircut and does not fit Haircut plus Color is not offered and cannot be confirmed.
- After confirmation, a menu price or duration change leaves the stored lines unchanged. A move uses the stored sum.
- A move to a professional who performs only one of the stored services is refused, and the original professional stays.
- A one-service reminder body still contains one `Service: Haircut` line. A two-service body contains `Service: Haircut` and then `Service: Color` before `Professional:`.

`go test ./...` still passes with no database and no network.

## One database transaction

```bash
export SEVE_DATABASE_URL=postgres://seve:seve@localhost:5432/seve?sslmode=disable
go test -tags postgres ./internal/postgres/scheduling/ -count=1
```

Expected: the package passes. A new two-service booking writes one `appointments` row and two `appointment_lines` rows in one transaction. An overlapping confirm writes neither a second appointment nor its lines. A move updates the appointment range and does not change the line rows. The migration test reads `007_appointment_lines.sql` and finds the copy of each existing appointment into position 1 before `service_id`, `service_name`, `duration_minutes`, and `price_minor` are dropped.

Skip remains the result when `SEVE_DATABASE_URL` is unset. The default `go test ./...` does not require PostgreSQL.

## Manual cut-then-color booking

Start PostgreSQL and an SMTP catcher on port 1025. Apply migrations by starting the process. `007_appointment_lines.sql` runs with the others.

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

Publish the location, a 45-minute Haircut priced 2500, a 90-minute Color priced 8000, and one professional who performs both, using the service-booking quickstart. Then:

```bash
curl -sS "http://localhost:8080/v1/locations/LOCATION_ID/availability?service_ids=HAIRCUT_ID&service_ids=COLOR_ID&date=NEXT_MONDAY"
```

Expected: `200`. `service_ids` is Haircut then Color. `service_id` is the Haircut id. Each slot's end is 135 minutes after its start, and every end is at or before 17:00.

```bash
curl -sS -X POST http://localhost:8080/v1/appointments \
  -H "Authorization: Bearer $CLIENT" -H 'Content-Type: application/json' \
  -d '{"location_id":"LOCATION_ID","service_ids":["HAIRCUT_ID","COLOR_ID"],"professional_id":"PROFESSIONAL_ID","start":"CHOSEN_START"}'
```

Expected: `201`. `lines` has Haircut at position 1 and Color at position 2. `duration_minutes` is 135 and `price_minor` is 10500. The visit has one professional. The catcher receives `Visit booked` with `Service: Haircut` and then `Service: Color`.

Confirm the same location with the old body:

```bash
curl -sS -X POST http://localhost:8080/v1/appointments \
  -H "Authorization: Bearer $CLIENT" -H 'Content-Type: application/json' \
  -d '{"location_id":"LOCATION_ID","service_id":"HAIRCUT_ID","professional_id":"PROFESSIONAL_ID","start":"A_LATER_FREE_START"}'
```

Expected: `201` with one line. `service_name` is Haircut, `duration_minutes` is 45, and `price_minor` is 2500.

Open the owner day:

```bash
curl -sS "http://localhost:8080/v1/schedule?date=NEXT_MONDAY" -H "Authorization: Bearer $TOKEN"
```

Expected: the sequenced visit appears once. Its `lines` name Haircut and then Color.

Query the stored lines:

```bash
psql "$SEVE_DATABASE_URL" -c \
  "SELECT position, service_name, duration_minutes, price_minor
   FROM appointment_lines
   WHERE appointment_id = '<appointment-id>'
   ORDER BY position;"
```

Expected: position 1 Haircut 45 and 2500, position 2 Color 90 and 8000. `appointments` has one row for that id, and `ends_at` is 135 minutes after `starts_at`.
