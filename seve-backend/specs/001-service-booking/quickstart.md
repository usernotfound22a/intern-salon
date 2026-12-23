# Quickstart: Service Booking

Validates the HTTP API in [contracts/openapi.yaml](contracts/openapi.yaml) against a running process. The commands below are the acceptance run. Interactive calls use Swagger UI at `/docs`.

## Prerequisites

- Go 1.27 or newer
- PostgreSQL 16 or newer, with the `btree_gist` extension available
- An SMTP server the process can reach, or a local catcher on port 1025

## Setup

From the repository root:

```bash
go test ./...
```

Expected: every package passes with no database and no network. Packages under `internal/postgres` that talk to a real database are behind the `postgres` build tag and are skipped here.

Apply the schema and start the API:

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

Expected: the process listens on `:8080`. A missing required variable exits before it listens.

## Health

```bash
curl -sS -D - http://localhost:8080/health
```

Expected: `200` and `{"status":"ok"}`. The response includes `X-Request-ID`. No database call is required.

## Interactive docs

Open [http://localhost:8080/docs](http://localhost:8080/docs). That page is Swagger UI for every route in [contracts/openapi.yaml](contracts/openapi.yaml). The raw document is [http://localhost:8080/openapi.yaml](http://localhost:8080/openapi.yaml).

Create an account with `POST /v1/accounts`, copy `token`, and choose Authorize. Requests are sent to the same host that served the page. Sample bodies are filled in. Replace ids with values from earlier responses.

## Publish a bookable location

```bash
TOKEN=$(curl -sS -X POST http://localhost:8080/v1/accounts \
  -H 'Content-Type: application/json' \
  -d '{"name":"Ada Owner","email":"ada@example.com","password":"correct horse"}' \
  | jq -r .token)

curl -sS -X POST http://localhost:8080/v1/business \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{
    "name":"North Salon",
    "contact_email":"hello@north.example",
    "currency":"USD",
    "location":{
      "name":"Main",
      "address":"1 High Street",
      "city":"Kathmandu",
      "time_zone":"Asia/Kathmandu",
      "phone":"+9771000000",
      "hours":[{"weekday":"monday","opens":"09:00","closes":"17:00"}]
    }
  }'
```

Expected: account `201` with a bearer token. Business `201` with one location. A second `POST /v1/business` with the same token returns `409` and `code` `business_exists`.

Create a 45-minute service and a professional assigned to that location, using the ids from the business response:

```bash
curl -sS -X POST http://localhost:8080/v1/services \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"name":"Haircut","duration_minutes":45,"price_minor":2500}'

curl -sS -X POST http://localhost:8080/v1/professionals \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{
    "name":"Sam",
    "service_ids":["SERVICE_ID"],
    "assignments":[{
      "location_id":"LOCATION_ID",
      "hours":[{"weekday":"monday","opens":"09:00","closes":"17:00"}]
    }]
  }'
```

Expected: both calls return `201`.

## Find the location and book

```bash
curl -sS 'http://localhost:8080/v1/search?q=Haircut&city=Kathmandu'
curl -sS http://localhost:8080/v1/locations/LOCATION_ID/profile
curl -sS 'http://localhost:8080/v1/locations/LOCATION_ID/availability?service_id=SERVICE_ID&date=NEXT_MONDAY'
```

Expected: search returns the Main location. The profile shows the haircut and Sam, and no client names. Availability returns 15-minute starts whose 45-minute visits end at or before 17:00.

```bash
CLIENT=$(curl -sS -X POST http://localhost:8080/v1/accounts \
  -H 'Content-Type: application/json' \
  -d '{"name":"Blair","email":"blair@example.com","password":"correct horse"}' \
  | jq -r .token)

curl -sS -X POST http://localhost:8080/v1/appointments \
  -H "Authorization: Bearer $CLIENT" -H 'Content-Type: application/json' \
  -d '{"location_id":"LOCATION_ID","service_id":"SERVICE_ID","professional_id":"PROFESSIONAL_ID","start":"CHOSEN_START"}'
```

Expected: `201` with status `booked`, the copied price `2500`, and currency `USD`. Repeating the same start with a second client returns `409` and `code` `time_taken`. `GET /v1/schedule?date=NEXT_MONDAY` with the owner token lists the visit. The catcher receives one confirmation message.

## Change the visit

```bash
curl -sS -X POST http://localhost:8080/v1/appointments/APPOINTMENT_ID/reschedule \
  -H "Authorization: Bearer $CLIENT" -H 'Content-Type: application/json' \
  -d '{"start":"LATER_START","location_id":"OTHER_LOCATION_ID"}'
```

Expected: `409` and `code` `location_mismatch`. The stored visit stays on the original location.

```bash
curl -sS -X POST http://localhost:8080/v1/appointments/APPOINTMENT_ID/cancel \
  -H "Authorization: Bearer $CLIENT"
```

Expected: `200`. Status is `cancelled_on_time` when the start is more than 24 hours away, and `late_cancellation` when it is sooner and still in the future. A second cancel returns `409` and `code` `status_final`.

## Failure shape

```bash
curl -sS -D - -X POST http://localhost:8080/v1/sessions \
  -H 'Content-Type: application/json' \
  -d '{"email":"ada@example.com","password":"wrong password"}'
```

Expected: `401` and a body with `code` `invalid_credentials` and a `message`. The log line for that request contains the same `X-Request-ID` as the response, plus method, path, status, and duration.
