# Implementation Plan: Appointment Line Items

**Branch**: `003-appointment-line-items` | **Date**: 2026-11-21 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/003-appointment-line-items/spec.md`

**Note**: This template is filled in by the `/speckit-plan` command; its definition describes the execution workflow.

## Summary

A visit today copies one service name, duration, and price. Clients need to confirm a sequence such as cut then color: one professional, one start, and one continuous range whose length is the sum of the services. The technical approach keeps the appointment as one row and stores the sequence in `appointment_lines`. Existing `service_id` requests stay valid on `/v1/`. Responses add `lines`, and the booking, move, cancellation, and reminder emails repeat `Service:` once per line.

## Technical Context

**Language/Version**: Go 1.27 (module path `seve`)

**Primary Dependencies**: No new module requirements. PostgreSQL stays `github.com/jackc/pgx/v5` v5.12.0 inside `internal/postgres`. HTTP stays the standard library in `internal/platform` and `httpapi`.

**Storage**: PostgreSQL 16 or newer. Migration `internal/postgres/migrations/007_appointment_lines.sql` adds `appointment_lines`, backfills one line per existing appointment, and drops the single-service columns from `appointments`.

**Testing**: `go test` with table-driven tests and handwritten fakes. HTTP tests use `httptest`. Database tests use the `postgres` build tag and skip when `SEVE_DATABASE_URL` is unset. No live network in the default run.

**Target Platform**: The existing one-process server. The frontend is a separate client of `/v1/`.

**Project Type**: Web service (JSON over HTTP).

**Performance Goals**: A saved visit, including every line, is readable by the client and the business on the next request, inside the 5-second product limit. A schedule day of 200 visits still returns one visit object each. Availability for one location, up to 10 services, and one date is one response.

**Constraints**: Public paths stay under `/v1/`. A body that sends `service_id` still books that one service. Error JSON stays `{ "code", "message" }`. No new environment variable. Scheduling does not import catalog, discovery, `net/http`, or pgx. Confirming a visit remains one repository transaction. `gofmt` and `go vet` pass.

**Scale/Scope**: One to 10 lines on a visit. The same service may repeat. Day view remains 200 visits. Booking horizon, 15-minute grid, notices, and the single professional overlap rule are unchanged. Search and the public profile do not gain a package.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Gate | Result |
| --- | --- |
| I. Modular monolith. One process. Feature roots do not import transport or storage. | Pass. One `cmd/seve` process. Lines stay in `internal/scheduling`. |
| II. HTTP JSON contract first. Method, path, status, and bodies exist before implementation. | Pass. [contracts/appointments.md](contracts/appointments.md) is the delta. The served document is still `specs/001-service-booking/contracts/openapi.yaml`, updated in the same change as the API tests. |
| III. Tests before merge. Table tests for domain rules. API tests for failure statuses. No live network required. | Pass. Order, sums, the 10-line limit, staffing, and the `service_id` compatibility path are table tests and `httptest` tests. The database test is behind the `postgres` tag. |
| IV. Frameworks behind interfaces. `context.Context` on I/O. Wrapped errors. No panics to the client. | Pass. Scheduling keeps using `CatalogReader`. pgx stays in `internal/postgres`. Existing error sentinels cover the new failures. |
| V. Observable, compatible APIs. Request ID, structured log, health, `/v1/` prefix. No silent breaking change. | Pass. No field is removed or renamed. A request with `service_id` still succeeds. `lines` is additive. Health still does not call the database. The compatibility note is in the contract. |
| VI. One composition root and the named feature packages. | Pass. No capability package is added. `cmd/seve` does not gain a construction step. |
| Storage, config, clock, and error encoder live where the constitution places them. | Pass. The new SQL is in `internal/postgres/scheduling`. No new configuration. The scheduling clock is unchanged. |
| One store method for a check-then-write. | Pass. `Book` inserts the appointment, its lines, and the mail in the existing transaction. A move does not rewrite lines. The exclusion constraint still backs the race. |
| Handlers only translate. Cross-feature calls use an interface declared by the caller. | Pass. The handler reads `service_id` or `service_ids` and calls one use case. Menu reads stay on `CatalogReader`. |

### Post-design re-check

The contract, data model, and package boundaries were compared with the gates above. No gate failed. The design does not add a service, a public protocol, or a `/v2/` prefix. Previously valid `service_id` bookings remain valid. Line edits after confirmation are not a route. Complexity tracking stays empty.

## Project Structure

### Documentation (this feature)

```text
specs/003-appointment-line-items/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   └── appointments.md
└── tasks.md             # /speckit-tasks, not this command
```

### Source Code (repository root)

```text
internal/scheduling/                   # Line on Appointment; availability, book, move, and email text
internal/scheduling/httpapi/           # service_id or service_ids in; lines on every appointment JSON
internal/postgres/migrations/007_appointment_lines.sql
internal/postgres/scheduling/          # insert and load lines inside the existing appointment methods
specs/001-service-booking/contracts/openapi.yaml
```

**Structure Decision**: This feature stays inside scheduling. The domain owns the ordered lines and the summed range. The postgres adapter owns the transaction and the backfill. HTTP only translates the existing routes. Catalog, discovery, identity, and notification do not gain types. The served OpenAPI file is updated in place because `cmd/seve` already embeds it.

## Complexity Tracking

No constitution violations require justification.

## Implementation notes for the task phase

- Add `007_appointment_lines.sql`. Create `appointment_lines` with primary key `(appointment_id, position)`, `position` from 1 through 10, non-empty `service_name`, `duration_minutes` from 5 through 480, and `price_minor` of zero or greater. `appointment_id` references `appointments(id)`. Insert one row at position 1 from each existing appointment, then drop `service_id`, `service_name`, `duration_minutes`, and `price_minor` from `appointments`. Do not add a foreign key to `services`. Do not change the overlap exclusion constraint.
- `Appointment` stores the lines in confirmed order. Constructors reject an empty list, a list longer than 10, a blank name, a duration outside 5 through 480, a negative price, or a zero service id. `ends_at` is the start plus the summed durations in elapsed minutes. `Duration()` and `PriceMinor()` return those sums. The first line supplies the scalar `service_name`. There is no method that adds, removes, or reorders lines. `Move` keeps the same lines and recomputes `ends_at` from them. `LoadAppointment` still rebuilds a stored visit without repeating those checks.
- `Availability` and `Book` accept the ordered service ids. When the caller sends `service_id`, that id is the one-element list and `service_ids` is not parsed. A `service_id` that is not a UUID stays `400` `invalid_body`. When `service_id` is absent, `service_ids` is the list, and an empty list, a list longer than 10, or a value that is not a UUID is `400` `invalid_body`. Each id is loaded through `CatalogReader`. The first missing id, or an id from another business, is `ErrNotFound`. After every id resolves, a business that is not accepting, a location that is not `active`, or a service that is not `active` is `ErrNotBookable`. Availability with an omitted professional and nobody eligible returns `200` and no slots. A provided `professional_id` who cannot perform every selected service is `ErrProfessionalUnavailable`.
- A professional qualifies only when `eligible` is true for every distinct selected id at that location. `chooseOpen` still assigns the lowest id when the caller omits the professional. The fit, grid, notice, horizon, block, and overlap checks use the summed duration and the existing half-open range. A duplicate id copies that service's current name, duration, and price onto each position.
- Reschedule loads the stored service ids from the lines. The destination professional must perform every one of them. It does not read the menu service's active state. The saved duration sum is the range length even when the menu duration has changed. The line rows are not in the update statement.
- `writeBooked` inserts the lines in the same transaction as the appointment and the mail, before commit. The overlap and block checks keep using `starts_at` and `ends_at`. `SaveBooked` updates the appointment columns it already updates and does not write `appointment_lines`.
- Every appointment read, including the locked read in `DeliverReminder`, loads lines ordered by `position` inside that repository method. `DeliverReminder` loads them after `FOR UPDATE` and before the domain callback. A visit with no lines is a repository error.
- Appointment JSON adds `lines` on every response that already returns an appointment, including the schedule and the client history. Each line includes `position`, `service_id`, the copied name, duration, and price, and the derived start and end in the location zone. Scalar `service_name`, `duration_minutes`, and `price_minor` follow [contracts/appointments.md](contracts/appointments.md). One visit remains one schedule entry.
- Booking, move, cancellation, and reminder bodies share one service-block helper. It writes one `Service: {copied name}` line per line, in order. A one-line visit still matches the current `Service: Haircut` text. Subjects, reminder windows, and `start_agreed_at` stay as they are.
- Update the embedded OpenAPI descriptions and schemas for availability, create appointment, and `Appointment` so `/openapi.yaml` matches this contract. Do not add a path.
- Table tests cover order, repeated services, the 11th id when `service_id` is absent, `service_id` winning over a malformed `service_ids`, partial staffing, lowest-id assignment, a start that fits only the first service, an unchanged snapshot after a menu edit, a refused reassignment, and both email shapes. The postgres test covers the two-line insert, the overlap rollback, and a move that leaves line rows unchanged. A test over `007_appointment_lines.sql` expects the `INSERT INTO appointment_lines` … `SELECT` from `appointments` to run before the four single-service columns are dropped.
