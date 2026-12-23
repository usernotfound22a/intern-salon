# Implementation Plan: Slot Waitlist

**Branch**: `004-slot-waitlist` | **Date**: 2026-11-22 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/004-slot-waitlist/spec.md`

**Note**: This template is filled in by the `/speckit-plan` command; its definition describes the execution workflow.

## Summary

A client who loses a confirmation, or loses a move, can ask to be emailed if that same start becomes bookable. The ask does not reserve the time. Cancel and a successful move already free the previous booked range; that same transaction queues one opening email for each waiting client the change makes bookable. The existing mail poller sends it. The first person to confirm still keeps the visit.

## Technical Context

**Language/Version**: Go 1.27 (module path `seve`)

**Primary Dependencies**: No new module requirements. PostgreSQL stays `github.com/jackc/pgx/v5` v5.12.0 inside `internal/postgres`. HTTP stays the standard library in `internal/platform` and `httpapi`.

**Storage**: PostgreSQL 16 or newer. Migration `internal/postgres/migrations/008_waits.sql` adds `waits` and `wait_services`. It does not alter `appointments` or the booked-range exclusion constraint.

**Testing**: `go test` with table-driven tests and handwritten fakes. HTTP tests use `httptest`. Database tests use the `postgres` build tag and skip when `SEVE_DATABASE_URL` is unset. No live network in the default run.

**Target Platform**: The existing one-process server. The frontend is a separate client of `/v1/`.

**Project Type**: Web service (JSON over HTTP).

**Performance Goals**: The opening email is queued before the cancel or move commit returns, and the existing one-second mail poller delivers it inside the one-minute product limit. Listing waits returns at most 10 rows. A release scans the active waits of one business, not every wait in the database.

**Constraints**: Public paths stay under `/v1/`. `POST /v1/appointments` and reschedule keep their success codes and `time_taken`. The `time_taken` message gains the offer to be notified. Error JSON stays `{ "code", "message" }`. No new environment variable. Scheduling does not import identity, catalog, discovery, `net/http`, or pgx. Identity does not import scheduling. Confirming a visit, cancelling it, and moving it each remain one repository transaction. `gofmt` and `go vet` pass.

**Scale/Scope**: One client has at most 10 active waits. A wait names 1 to 10 services. Every matching waiter is emailed, and none of them holds the time. Schedule, search, reminders, and appointment JSON do not gain a wait.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Gate | Result |
| --- | --- |
| I. Modular monolith. One process. Feature roots do not import transport or storage. | Pass. One `cmd/seve` process. The wait use cases stay in `internal/scheduling`. Identity declares `WaitEnder` and does not import scheduling. |
| II. HTTP JSON contract first. Method, path, status, and bodies exist before implementation. | Pass. [contracts/waits.md](contracts/waits.md) is the delta. The served document is still `specs/001-service-booking/contracts/openapi.yaml`, updated in the same change as the API tests. |
| III. Tests before merge. Table tests for domain rules. API tests for failure statuses. No live network required. | Pass. Join, the cap, own-visit, release, absorb, and expiry are table tests and `httptest` tests. The database test is behind the `postgres` tag. |
| IV. Frameworks behind interfaces. `context.Context` on I/O. Wrapped errors. No panics to the client. | Pass. The new sentinels are `ErrTimeOpen`, `ErrAlreadyBooked`, and `ErrWaitLimit`. pgx stays in `internal/postgres`. The release decider runs inside the existing transaction, as reminder delivery already does. |
| V. Observable, compatible APIs. Request ID, structured log, health, `/v1/` prefix. No silent breaking change. | Pass. Booking and reschedule keep `409` `time_taken` and the `{ "code", "message" }` body. The message text offers the wait. New routes are additive. Health still does not call the database. |
| VI. One composition root and the named feature packages. | Pass. No capability package is added. `cmd/seve` only passes the scheduling service into identity as `WaitEnder`. |
| Storage, config, clock, and error encoder live where the constitution places them. | Pass. The new SQL is in `internal/postgres/scheduling`. No new configuration. The scheduling clock is unchanged. `WaitID` is a platform identifier. |
| One store method for a check-then-write. | Pass. `SaveWait` locks the caller's active waits, rechecks occupancy, and inserts in one transaction. Cancel, move, and book apply wait effects in the transaction that already writes the appointment. |
| Handlers only translate. Cross-feature calls use an interface declared by the caller. | Pass. The wait handler decodes JSON and calls one use case. Account closure calls `WaitEnder`, which identity declares. |

### Post-design re-check

The contract, data model, and package boundaries were compared with the gates above. No gate failed. The design does not add a service, a public protocol, or a `/v2/` prefix. Previously valid booking and reschedule bodies remain valid. `time_taken` stays `409` with `code` and `message`; the message text is the offer. A wait is not an appointment and does not enter the overlap constraint. Complexity tracking stays empty.

## Project Structure

### Documentation (this feature)

```text
specs/004-slot-waitlist/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   └── waits.md
└── tasks.md             # /speckit-tasks, not this command
```

### Source Code (repository root)

```text
internal/platform/ids.go                  # WaitID
internal/scheduling/                      # join, list, leave, release, absorb, opening email
internal/scheduling/httpapi/              # POST/GET/DELETE /waits
internal/postgres/migrations/008_waits.sql
internal/postgres/scheduling/             # wait SQL inside the existing appointment transactions
internal/identity/                        # WaitEnder called after the account is closed
cmd/seve/                                 # pass scheduling into identity
specs/001-service-booking/contracts/openapi.yaml
```

**Structure Decision**: This feature stays inside scheduling. The domain owns who may wait and whose request became bookable. The postgres adapter owns the transaction, the lock, and the mail insert. HTTP only translates the three new routes. Identity learns that an account closed by calling an interface it declares. Catalog, discovery, and notification do not gain types. The served OpenAPI file is updated in place because `cmd/seve` already embeds it.

## Complexity Tracking

No constitution violations require justification.

## Implementation notes for the task phase

- Add `008_waits.sql`. Create `waits` and `wait_services` as in [data-model.md](data-model.md). `service_key` is the ordered canonical UUID strings joined by commas. The active-request unique index uses `NULLS NOT DISTINCT` so two any-professional waits for the same client, location, start, and services collide. `opening_mail_id` references `outbound_mail(id)` and is null until an opening email is queued. Do not add catalog foreign keys. Do not change `appointments_booked_no_overlap`.
- Add `WaitID` in `internal/platform` with the same generate, parse, and string behavior as `AppointmentID`. Scheduling constructs it with the injected generator. Domain code does not call `time.Now`.
- `JoinWait` reuses the booking offer checks. It saves a wait only when every qualifying professional is blocked and at least one block is another client's booked visit. The caller's own visits alone return `ErrAlreadyBooked`. A request that would book now returns `ErrTimeOpen`. Hours, grid, horizon, notice, staffing, and blocks that are not another client's visit return `ErrProfessionalUnavailable`. A missing service returns `ErrNotFound`. A business or location that is not bookable, or a withdrawn service, returns `ErrNotBookable`. `service_id` still wins over `service_ids`.
- `SaveWait` is one transaction. It locks the caller's `active` rows, returns the existing row when the request matches, returns `ErrWaitLimit` at 10, reloads booked visits, and inserts only when another client's visit still overlaps the request. The insert writes `waits`, `wait_services`, and `service_key` together. A request that the pre-check called taken and the transaction finds free returns `ErrTimeOpen` and inserts nothing.
- `ListWaits` returns the caller's `active` waits ordered by start after marking expired any start the current minimum notice would reject. `LeaveWait` sets `left` only when the caller owns that `active` row; otherwise `ErrNotFound`. `EndWaits` sets that client's `active` rows to `closed` and inserts no mail.
- `identity.Close` closes the account, then calls `WaitEnder.EndWaits`. The interface is declared in `internal/identity`. `NewService` gains that dependency as its last parameter. `cmd/seve` constructs scheduling first and passes `*scheduling.Service`. Scheduling does not import identity.
- Extend `Book`, `SaveBooked`, and `SaveStatus` with a decider that receives the before and after booked visits, the blocks, and the locked active waits. `nil` means those rows are not read and no wait is written. Cancel and a successful reschedule pass a release decider. `Book` passes an absorb decider. Complete and no-show pass `nil`. Block create and delete are unchanged.
- The repository loads that snapshot inside the open transaction, applies the appointment write, calls the decider, then writes effects before commit. It locks the candidate waits `FOR UPDATE`. An effect whose row is no longer `active` is skipped, and its email is not inserted. The decider may read the catalog through the existing reader. It must not call the scheduling repository, because the snapshot is the appointment state for this transaction.
- Release queues an opening email only when the wait was not bookable before the write, is bookable after it, `opening_mail_id` is null, the wait client is not the actor, and the account is open and has an email. A closed account or a blank email marks the wait `closed` and queues nothing. Release clears `opening_mail_id` when the wait stays `active` and is not bookable. It expires a start the notice rule rejects and marks `booked` a wait the destination visit now matches. The actor is never emailed. Absorb never queues an opening email. It marks the new visit's matching wait `booked` and clears `opening_mail_id` on a wait that lost a previously bookable opening.
- Bookable means the current menu, hours, notice, horizon, grid, blocks, and booked visits would accept a new confirmation of that wait, using the same helpers as `Book`. An any-professional wait is bookable when any one qualifying professional is free. The email still does not name that person.
- The opening body is specified in [contracts/waits.md](contracts/waits.md). Subject `A time you asked for is open`. Price is the current `price_minor` and the business currency code, not a decimal. The mail row is inserted with an empty `sent_at` so the existing poller delivers and retries it. Do not start a second poller and do not change reminder selection.
- `writeErr` maps `ErrTimeOpen` to `409` `time_open`, `ErrAlreadyBooked` to `409` `already_booked`, and `ErrWaitLimit` to `409` `wait_limit`, with the messages in the contract. `time_taken` stays `409` on booking and reschedule, and its message becomes `That time was just taken. Choose another, or ask to be notified if it frees up.` Update that example in the embedded OpenAPI document.
- Wait JSON uses the current location name, current service name, duration, and price, and `reserved: false`. `any_professional: true` omits `professional_id` and `professional_name`. A missing time zone uses UTC, the same fallback as the booking email.
- Update the embedded OpenAPI document and `openapi_test.go` with `POST /v1/waits`, `GET /v1/waits`, and `DELETE /v1/waits/{waitID}`. Do not change the appointment or reschedule response schemas.
- `MemRepository` grows the wait rows and runs the same decider so HTTP tests see the queued mail without PostgreSQL. Table tests cover another client's overlap, the caller's own visit, an open start, the eleventh wait, the duplicate ask, a partial overlap that stays silent, a longer cancellation that frees a start inside its range, named versus any professional, service order, the actor's own cancel, a move's old time, a refused move, complete and no-show, block deletion, account closure, and a second opening after someone else books the first one. The postgres test covers the one-transaction cancel plus opening mail, the booking that clears `opening_mail_id`, and a migration that does not rewrite appointments.
