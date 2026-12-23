# Implementation Plan: Service Booking

**Branch**: `001-service-booking` | **Date**: 2026-11-20 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/001-service-booking/spec.md`

**Note**: This template is filled in by the `/speckit-plan` command; its definition describes the execution workflow.

## Summary

Clients and salon owners need one booking loop: publish a multi-location business, find a bookable site, and confirm a visit that cannot double-book a professional. The technical approach is a single Go 1.27 service. A separate frontend integrates through the versioned JSON API in [contracts/openapi.yaml](contracts/openapi.yaml). Domain rules stay in feature packages. PostgreSQL enforces the overlap rule in the same transaction as the write. Mail is queued in that transaction and sent by an in-process poller.

## Technical Context

**Language/Version**: Go 1.27 (module path `seve`)

**Primary Dependencies**: Standard library `net/http`, `log/slog`, and `net/smtp`. PostgreSQL driver `github.com/jackc/pgx/v5` v5.12.0, imported only under `internal/postgres`. Password hashing via `golang.org/x/crypto/bcrypt`.

**Storage**: PostgreSQL 16 or newer. Schema and SQL live in `internal/postgres/<feature>`.

**Testing**: `go test` with table-driven tests and handwritten fakes. HTTP tests use `httptest`. Database tests use the `postgres` build tag and skip when `SEVE_DATABASE_URL` is unset.

**Target Platform**: One Linux (or local) server process. The frontend is a separate client.

**Project Type**: Web service (JSON over HTTP).

**Performance Goals**: A saved appointment is readable by the client and the business on the next request, inside the 5-second product limit. A schedule day of 200 visits across 20 professionals returns in one response. Availability for one location, one service, and one date is one response.

**Constraints**: Public paths start at `/v1/` except `GET /health`. Error JSON is `{ "code", "message" }`. Feature roots do not import HTTP, pgx, or each other. Confirming a time is one repository transaction. Tests in the default run need no live network. `gofmt` and `go vet` pass.

**Scale/Scope**: One owner per business, many locations, one shared menu, professionals assigned per location. Day view up to 200 visits and 20 professionals. Booking horizon 90 days. Slot step 15 minutes. List endpoints default to 50 rows and cap at 200. Password length is 8 to 72 bytes. Cancellation notice is at most 43200 minutes. Minimum booking notice is at most 10080 minutes. Those limits are the same rules as FR-001, FR-015, and FR-020.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Gate | Result |
| --- | --- |
| I. Modular monolith. One process. Feature roots do not import transport or storage. | Pass. One `cmd/seve` process. Packages match the constitution layout. |
| II. HTTP JSON contract first. Method, path, status, and bodies exist before implementation. | Pass. [contracts/openapi.yaml](contracts/openapi.yaml) is that contract. |
| III. Tests before merge. Table tests for domain rules, API tests for failure statuses, no live network required. | Pass. Default `go test ./...` uses fakes and `httptest`. |
| IV. Frameworks behind interfaces. `context.Context` on I/O. Wrapped errors. No panics to the client. | Pass. Router and logger are the standard library in `internal/platform`. pgx stays in `internal/postgres`. The edge recovers a panic into the standard error JSON. |
| V. Observable, compatible APIs. Request ID, structured log, unauthenticated health, `/v1/` prefix. | Pass. Health does not call the database. This is the first public version, so there is no migration note. |
| VI. One composition root and the named feature packages. | Pass. No capability package is added beyond `identity`, `catalog`, `scheduling`, `discovery`, and `notification`. |
| Storage, config, clock, and error encoder live where the constitution places them. | Pass. Repositories are declared by the calling feature. `internal/platform` loads env, the clock, the `/v1/` mux, and the error encoder. |
| One store method for a check-then-write, including the free-time confirm. | Pass. Book, reschedule, and reassign are single repository methods. An exclusion constraint backs the race. |
| Handlers only translate. Cross-feature calls use an interface declared by the caller. | Pass. Scheduling defines the catalog read it needs. `cmd/seve` passes the postgres adapter. |

### Post-design re-check

The OpenAPI contract, data model, and package boundaries were compared with the gates above. No gate failed. The design does not add a frontend process, a second datastore, or a public protocol besides JSON over HTTP. Complexity tracking stays empty.

## Project Structure

### Documentation (this feature)

```text
specs/001-service-booking/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   └── openapi.yaml
└── tasks.md             # /speckit-tasks, not this command
```

### Source Code (repository root)

```text
cmd/seve/                              # composition root only
internal/platform/                     # config, mux, /v1 prefix, request ID, slog, clock, error JSON, CORS
internal/identity/                     # accounts, sessions, password reset
internal/identity/httpapi/
internal/catalog/                      # business, locations, services, professionals, hours
internal/catalog/httpapi/
internal/scheduling/                   # availability, appointments, blocks, visit status, client list
internal/scheduling/httpapi/
internal/discovery/                    # search and public profile
internal/discovery/httpapi/
internal/notification/                 # outbound-mail poller and SMTP sender
internal/postgres/identity/
internal/postgres/catalog/
internal/postgres/scheduling/
internal/postgres/discovery/
internal/postgres/notification/
```

**Structure Decision**: This is one Go module, `seve`, laid out as the constitution requires. Each feature root owns its use cases and repository interfaces. `httpapi.Register` attaches routes to the `/v1/` mux it is given. SQL and pgx types stay under `internal/postgres`. The frontend is not a directory in this repository. It calls the contract.

## Complexity Tracking

No constitution violations require justification.

## Implementation notes for the task phase

- Create `go.mod` at `seve` and `go 1.27` before application code.
- Required environment, loaded once in `internal/platform`: `SEVE_HTTP_ADDR`, `SEVE_DATABASE_URL`, `SEVE_CORS_ORIGINS`, `SEVE_SMTP_HOST`, `SEVE_SMTP_PORT`, `SEVE_SMTP_USERNAME`, `SEVE_SMTP_PASSWORD`, `SEVE_SMTP_FROM`. A missing value exits before traffic. Session lifetime defaults to 336 hours. Reset tokens last one hour. Those two durations are platform config passed into identity.
- `internal/platform` holds typed IDs and money. Notice windows, availability, and visit status stay in `scheduling` and `catalog`.
- Catalog is the source of services, locations, and assignments. Scheduling asks for that data through an interface in `internal/scheduling`. Discovery has its own read interface and does not import catalog.
- Appointment confirm copies service name, duration, price, and currency. The repository transaction locks the professional's booked range, inserts the row, and inserts `outbound_mail`. The exclusion constraint is `professional_id` equality plus a half-open `tstzrange` overlap, limited to status `booked`.
- The notification poller is started from `cmd/seve`. It does not import a feature root.
- Authorization: the client sees and changes only their appointments. The owner sees their business. A professional session is an account whose email matches the professional, and it sees only that professional's visits and blocks. Resources outside that scope return `404` with `code` `not_found`.
- Work proceeds in the constitution order: contract tests fail first, then the smallest implementation, then a check that request logs, request IDs, and `/health` still hold.
