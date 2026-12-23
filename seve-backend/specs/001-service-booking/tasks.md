---
description: "Task list for the service booking API"
---

# Tasks: Service Booking

**Input**: Design documents from `/specs/001-service-booking/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/openapi.yaml, quickstart.md

**Tests**: Required for this feature. The constitution (Principle III) and plan.md say domain tests and API tests are written first and must fail before the implementation that makes them pass. Default `go test ./...` uses handwritten fakes and must not need a database or the network.

**Organization**: Tasks are grouped by user story so each story can be implemented and tested on its own.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: Which user story this task belongs to (US1–US7)
- Setup, Foundational, and Polish tasks have no story label

## Path Conventions

- Go module `seve` at the repository root
- Composition root: `cmd/seve/`
- Feature packages: `internal/<feature>/` and `internal/<feature>/httpapi/`
- SQL and pgx: `internal/postgres/<feature>/` and `internal/postgres/migrations/`
- Contract: `specs/001-service-booking/contracts/openapi.yaml`

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Create the module and the package layout from plan.md

- [X] T001 Create the directories `cmd/seve/`, `internal/platform/`, `internal/identity/httpapi/`, `internal/catalog/httpapi/`, `internal/scheduling/httpapi/`, `internal/discovery/httpapi/`, `internal/notification/`, `internal/postgres/identity/`, `internal/postgres/catalog/`, `internal/postgres/scheduling/`, `internal/postgres/discovery/`, `internal/postgres/notification/`, and `internal/postgres/migrations/`
- [X] T002 Create `go.mod` with module path `seve`, Go `1.27`, `github.com/jackc/pgx/v5` v5.12.0, and `golang.org/x/crypto`
- [X] T003 [P] Add a root `.gitignore` that ignores built binaries, `coverage.out`, and `.env`

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Process edge, database runner, mail delivery, and accounts. No user story starts before this phase.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

### Tests

- [X] T004 [P] Write a failing table test in `internal/platform/config_test.go` that a missing `SEVE_HTTP_ADDR`, `SEVE_DATABASE_URL`, `SEVE_CORS_ORIGINS`, `SEVE_SMTP_HOST`, `SEVE_SMTP_PORT`, `SEVE_SMTP_USERNAME`, `SEVE_SMTP_PASSWORD`, or `SEVE_SMTP_FROM` returns an error before traffic starts, that session lifetime defaults to 336 hours, and that reset lifetime defaults to 1 hour
- [X] T005 [P] Write a failing `httptest` in `internal/platform/server_test.go` that `GET /health` returns `200` and `{"status":"ok"}` without a database call, that a missing `X-Request-ID` is generated and echoed, that a supplied `X-Request-ID` is echoed, that the log line includes `request_id`, `method`, `path`, `status`, and duration, and that a panic becomes `{"code","message"}` logged with that request id
- [X] T006 [P] Write failing table tests in `internal/identity/service_test.go` for register, duplicate email, sign-in, sign-out, password update, and reset. A password must be 8 to 72 bytes. `email` is stored lowercase. A second confirm of a used or expired reset token fails. Requesting a reset does not reveal whether the email exists
- [X] T007 [P] Write failing API tests in `internal/identity/httpapi/handlers_test.go` for `POST /accounts`, `POST /sessions`, `DELETE /session`, `GET /session`, `PATCH /account`, `POST /password-resets`, and `POST /password-resets/confirm`, including `409` `email_taken` and `401` `invalid_credentials`

### Implementation

- [X] T008 Implement environment loading in `internal/platform/config.go` for the variables and defaults asserted in `internal/platform/config_test.go`. Feature packages must not call `os.Getenv`
- [X] T009 [P] Implement `Clock` in `internal/platform/clock.go` so later domain code takes the clock instead of calling `time.Now` when a test needs a fixed value
- [X] T010 [P] Implement a UUID generator and typed IDs `AccountID`, `BusinessID`, `LocationID`, `ServiceID`, `ProfessionalID`, `AppointmentID`, and `TimeBlockID` in `internal/platform/ids.go`, and `Money` as a non-negative minor-unit amount plus a three-letter currency in `internal/platform/money.go`
- [X] T011 [P] Implement the shared `{"code","message"}` error encoder in `internal/platform/errors.go`
- [X] T012 Implement `internal/platform/server.go` with JSON `log/slog`, request-id middleware, panic recovery, CORS from `SEVE_CORS_ORIGINS`, `GET /health` on the root mux, and a mux scoped to `/v1/` that feature `Register` functions receive
- [X] T013 Implement `cmd/seve/main.go` as the only composition root: load config, construct the server, and exit before listen when required configuration is missing. Do not put a booking rule in this file
- [X] T014 Implement the pgx pool opener and ordered embedded SQL runner in `internal/postgres/db.go` and `internal/postgres/migrate.go`, recording applied files in `schema_migrations`
- [X] T015 Add `internal/postgres/migrations/001_outbound_mail.sql` with `outbound_mail` columns `id`, `to_address`, `subject`, `body`, `created_at`, and nullable `sent_at`
- [X] T016 Implement the SMTP sender in `internal/notification/sender.go` and the poller in `internal/notification/poller.go` that sets `sent_at`. Start the poller from `cmd/seve/main.go`. `internal/notification` must not import a feature root
- [X] T017 Implement `Account` in `internal/identity/account.go`. `name` is required while the account is open. `email` is required, unique, and stored lowercase. `phone` is optional. `password_hash` is bcrypt at cost 12 and is never returned. `closed_at` is empty while the account can sign in. Constructors return errors and fields stay unexported
- [X] T018 Implement `Register`, `SignIn`, `SignOut`, `Current`, `Update`, `RequestReset`, and `ConfirmReset` on the identity service in `internal/identity/service.go`. `NewService` receives the repository, clock, id generator, and mail enqueue. `ConfirmReset` deletes older sessions for that account. The reset token expires one hour from issue
- [X] T019 Implement the identity repository in `internal/postgres/identity/repo.go` and `internal/postgres/migrations/002_identity.sql`. Saving a reset token and its `outbound_mail` row happens in one transaction
- [X] T020 Map the identity routes in `internal/identity/httpapi/handlers.go` with one `Register` function, and call it from `cmd/seve/main.go`. Handlers decode JSON, call one use case, and encode with `internal/platform/errors.go`
- [X] T021 Add a `postgres` build-tag test in `internal/postgres/identity/repo_test.go` that skips when `SEVE_DATABASE_URL` is unset

**Checkpoint**: Health, accounts, sessions, and password reset work. User stories can start.

---

## Phase 3: User Story 1 - Book a visit (Priority: P1) 🎯 MVP

**Goal**: A signed-in client confirms one visit at one location, or is told to pick another time. The client and the business can both read that visit.

**Independent Test**: With a fake catalog that already has a location, a service, and a professional, a client confirms a visit and both parties read the same appointment. A second confirm of that time keeps exactly one appointment.

### Tests for User Story 1

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T022 [P] [US1] Write failing table tests in `internal/scheduling/service_test.go` for `Book` and availability. The saved visit copies service name, duration, price, and currency. Omitting the professional assigns the qualifying professional with the lowest id: active, performs the service, assigned to that location, and free for the whole visit. A refused Book leaves every previously saved appointment unchanged, and the returned error states the reason. Two confirms of the same time keep one appointment, including when the visits are at different locations. A start is withheld when it is in the past, sooner than the minimum notice, outside the 90-day horizon, off the 15-minute grid, or would end after close. A visit that ends exactly at close is allowed. The business must be accepting and the location `active`
- [X] T023 [P] [US1] Write failing API tests in `internal/scheduling/httpapi/handlers_test.go` for `GET /locations/{locationID}/availability`, `POST /appointments`, `GET /appointments`, and `GET /appointments/{appointmentID}`. Cover `201`, `401` `unauthenticated`, `404` `not_found`, `409` `time_taken`, `409` `not_bookable`, and `409` `professional_unavailable`. Each failure returns a `message` that states the reason for its `code` and leaves saved appointments unchanged
- [X] T074 [US1] Extend `internal/scheduling/service_test.go` so the appointment returned by Book is the appointment returned by the following read, with the copied price, duration, professional, and location. This is the check for SC-005: both parties can see the saved visit on the next read, inside the 5-second outcome

### Implementation for User Story 1

- [X] T024 [P] [US1] Create `Appointment` in `internal/scheduling/appointment.go`. Required fields are business, location, professional, and client ids, copied `service_name`, `duration_minutes`, `price_minor`, and `currency`, `starts_at`, `ends_at`, `time_zone`, and status `booked`. `ends_at` is `starts_at` plus the copied duration. The range is half-open. Constructors return errors and fields stay unexported
- [X] T025 [P] [US1] Declare `CatalogReader` in `internal/scheduling/catalog.go` for location zone and hours, service snapshot, professional assignment and hours, the business accepting flag, and notice minutes. `internal/scheduling` must not import `internal/catalog`
- [X] T026 [US1] Implement availability and `Book` in `internal/scheduling/service.go`. Offer a start only when the whole visit fits the location hours and that professional's hours at that location, the professional is `active` and performs the service, and the start steps every 15 minutes. When the professional is omitted and several qualify, assign the lowest professional id. `Book` calls one repository method that checks the free range, inserts the appointment, and inserts `outbound_mail` in one transaction. The queued message is addressed to the client's email and states the location, service, professional, and the visit's start and end in that location's time zone. A move or cancellation also states what changed. The appointment remains saved if delivery happens later
- [X] T027 [US1] Implement that repository method in `internal/postgres/scheduling/repo.go` and `internal/postgres/migrations/003_appointments.sql`. Add an exclusion constraint on `professional_id` with `=` and on a half-open `tstzrange(starts_at, ends_at, '[)')` with `&&`, limited to `status = 'booked'`, using `btree_gist`
- [X] T028 [US1] Implement the availability and appointment handlers in `internal/scheduling/httpapi/handlers.go` and register them from `cmd/seve/main.go`. `GET /appointments` accepts `scope` `upcoming` or `past`, `limit` default 50 maximum 200, and `offset` default 0. Pass a `CatalogReader` from the composition root
- [X] T029 [US1] Add a `postgres` build-tag overlap test in `internal/postgres/scheduling/repo_test.go` that skips when `SEVE_DATABASE_URL` is unset

**Checkpoint**: User Story 1 is testable with a fake catalog. A published business is not required yet.

---

## Phase 4: User Story 2 - Publish a bookable business (Priority: P1)

**Goal**: An owner creates one business, its locations, one shared menu, and professionals assigned to locations with their own hours.

**Independent Test**: A new owner creates a business with one location, adds one service and one professional whose hours fit that service, and a client can see at least one open time at that location.

### Tests for User Story 2

- [X] T030 [P] [US2] Write failing table tests in `internal/catalog/service_test.go`. One owner has one business. A second create is refused. `currency` is an ISO 4217 code and cannot change. `cancellation_notice_minutes` defaults to 1440, is zero or greater, and is at most 43200. `minimum_notice_minutes` defaults to 15, is zero or greater, and is at most 10080. A location has one continuous hour range per weekday, `opens` before `closes`, on a 15-minute grid, and an IANA `time_zone`. `duration_minutes` is an integer from 5 through 480. `price_minor` is an integer, zero or greater. A withdrawn service, an inactive professional, or a professional not assigned to the location is not offered there. A business with no `active` location accepts no new bookings. Setting the business to not accepting withholds every location from new bookings and does not change location state. A location that was already paused stays paused after the business resumes
- [X] T031 [P] [US2] Write failing API tests in `internal/catalog/httpapi/handlers_test.go` for `POST /business`, `GET /business`, `PATCH /business`, `GET /locations`, `POST /locations`, `GET /locations/{locationID}`, `PATCH /locations/{locationID}`, `GET /services`, `POST /services`, `GET /services/{serviceID}`, `PATCH /services/{serviceID}`, `GET /professionals`, `POST /professionals`, `GET /professionals/{professionalID}`, and `PATCH /professionals/{professionalID}`. Cover `409` `business_exists`, `400` `currency_fixed`, and `404` `not_found` for another owner's ids

### Implementation for User Story 2

- [X] T032 [P] [US2] Create `Business` and `Location` in `internal/catalog/business.go` and `internal/catalog/location.go`. Location `state` is `active`, `paused`, or `retired`. `name` is unique within the business. `phone`, `address`, and `city` are required. Hours allow at most one row per location and weekday
- [X] T033 [P] [US2] Create `MenuItem` in `internal/catalog/menuitem.go`. `state` is `active` or `withdrawn`. `duration_minutes` is an integer from 5 through 480. `price_minor` is an integer, zero or greater, in the business currency. The JSON name remains `service`. `MenuItem` is the Go type for the spec's Service, so the use-case type can stay `catalog.Service`
- [X] T034 [P] [US2] Create `Professional` and assignment types in `internal/catalog/professional.go`. `email` is optional, unique within the business when present, and stored lowercase. `state` is `active` or `inactive`. Each assignment belongs to one location of the same business and has its own weekly hours, one range per weekday
- [X] T035 [US2] Implement create and update use cases on `catalog.Service` in `internal/catalog/service.go` for the business, locations, menu items, and professionals. Retiring a location or deactivating a professional leaves existing visits untouched. Setting `accepting` false withholds every location and does not change location state. A location already paused stays paused when `accepting` becomes true again
- [X] T036 [US2] Implement `internal/postgres/catalog/repo.go` and `internal/postgres/migrations/004_catalog.sql`. `owner_account_id` is unique. Service links and assignments stay inside the same business
- [X] T037 [US2] Implement `internal/catalog/httpapi/handlers.go` with one `Register` function and call it from `cmd/seve/main.go`. `PATCH` leaves omitted fields unchanged. Sending `currency` returns `400` `currency_fixed`
- [X] T038 [US2] Satisfy `scheduling.CatalogReader` from `internal/postgres/catalog/reader.go` without an import from `internal/scheduling` to `internal/catalog`, and pass that reader from `cmd/seve/main.go` so a published location can return open times
- [X] T039 [US2] Add a `postgres` build-tag test in `internal/postgres/catalog/repo_test.go` that skips when `SEVE_DATABASE_URL` is unset

**Checkpoint**: User Stories 1 and 2 work together. An owner can publish, and a client can book that location.

---

## Phase 5: User Story 3 - Change or cancel a visit (Priority: P2)

**Goal**: A client or the owner updates an upcoming visit, and the previous time becomes free.

**Independent Test**: From one upcoming appointment outside the notice window, the client moves it and cancels it, and the business sees the same result.

### Tests for User Story 3

- [X] T040 [P] [US3] Write failing table tests in `internal/scheduling/change_test.go`. A client move stays at the same location and is refused after the cutoff. Cancel at or before the cutoff records `cancelled_on_time`. Cancel after the cutoff and before the start records `late_cancellation`. An owner cancel records `cancelled_by_business`. An owner may move the visit to another time, another free professional assigned to that location who performs the service, or another active location where that professional works and is free. `cancelled_on_time`, `late_cancellation`, `cancelled_by_business`, `completed`, and `no_show` do not change again. A refused move or cancel leaves the appointment as it was, and the returned error states the reason
- [X] T041 [P] [US3] Write failing API tests in `internal/scheduling/httpapi/change_test.go` for `POST /appointments/{appointmentID}/reschedule` and `POST /appointments/{appointmentID}/cancel`, including `409` `notice_passed`, `409` `status_final`, `409` `location_mismatch`, and `409` `time_taken`. Each failure returns a `message` that states the reason for its `code` and leaves the saved appointment unchanged

### Implementation for User Story 3

- [X] T042 [US3] Add cancel methods on `Appointment` in `internal/scheduling/appointment.go`. A method returns an error for a status other than `booked`. Handlers must not assign the status field
- [X] T043 [US3] Add `Reschedule` and `Cancel` in `internal/scheduling/service.go`. Each calls one repository method that updates the visit and inserts `outbound_mail` in one transaction. The queued message is addressed to the client's email and states the location, service, professional, and the visit's start and end in that location's time zone. A move or cancellation also states what changed. The appointment remains saved if delivery happens later. A client `location_id` that differs from the saved location is `location_mismatch`
- [X] T044 [US3] Extend `internal/postgres/scheduling/repo.go` so a reschedule keeps the `booked` exclusion constraint and a cancel removes the visit from that constraint by leaving `booked`
- [X] T045 [US3] Add reschedule and cancel handlers in `internal/scheduling/httpapi/change.go` and register those routes from `internal/scheduling/httpapi/handlers.go`

**Checkpoint**: Upcoming visits can be moved or cancelled under the notice rules.

---

## Phase 6: User Story 4 - Run the day's schedule (Priority: P2)

**Goal**: The owner sees a day's visits, a professional sees only their own, and a started visit can be marked completed or a no-show.

**Independent Test**: With several appointments on one day, the owner reads the full day, and the assigned professional marks their own past-due visit completed or as a no-show.

### Tests for User Story 4

- [X] T046 [P] [US4] Write failing table tests in `internal/scheduling/schedule_test.go`. The owner can read one location or the whole business. A professional whose account email matches the professional email sees only their visits, with location on each visit. `completed` and `no_show` are allowed only when the status is `booked` and the clock is at or after `starts_at`. An earlier attempt returns `not_started`
- [X] T075 [US4] Extend `internal/scheduling/schedule_test.go` so one date with 200 visits across 20 professionals returns every visit in one schedule result, each with location, service, and professional. This is the check for SC-007
- [X] T047 [P] [US4] Write failing API tests in `internal/scheduling/httpapi/schedule_test.go` for `GET /schedule`, `POST /appointments/{appointmentID}/complete`, and `POST /appointments/{appointmentID}/no-show`, including `409` `not_started` and `404` `not_found` for another professional's visit

### Implementation for User Story 4

- [X] T048 [US4] Add `Complete` and `NoShow` methods on `Appointment` in `internal/scheduling/appointment.go`. Both require status `booked` and a clock at or after `starts_at`
- [X] T049 [US4] Add `Schedule`, `Complete`, and `NoShow` in `internal/scheduling/service.go`. Recognize a professional session by an open account email equal to the professional email
- [X] T050 [US4] Add the civil-date schedule query to `internal/postgres/scheduling/repo.go`, filtered by business and optionally by location or professional, using the location time zone for the date boundary
- [X] T051 [US4] Add schedule, complete, and no-show handlers in `internal/scheduling/httpapi/schedule.go` and register them from `internal/scheduling/httpapi/handlers.go`. `date` is required. The owner may omit `location_id`

**Checkpoint**: The day view and end-of-visit statuses work for the owner and the assigned professional.

---

## Phase 7: User Story 5 - Find a business (Priority: P2)

**Goal**: A client searches by business name, service name, or city and opens a public profile that shows only that location's offer.

**Independent Test**: With two bookable locations in different cities, a search by service and city returns only the matching location, and its profile shows services and professionals without other clients' details.

### Tests for User Story 5

- [X] T052 [P] [US5] Write failing table tests in `internal/discovery/service_test.go`. Results match business name, service name, or city. Paused, retired, and not-yet-bookable locations are omitted. Two locations of one business can both appear. A bookable location is `active`, its business is accepting, and at least one `active` service has an `active` professional assigned there whose hours can contain that service. The profile includes description, address, hours, those services, and those professionals, and it includes no client names or emails
- [X] T053 [P] [US5] Write failing API tests in `internal/discovery/httpapi/handlers_test.go` for `GET /search` and `GET /locations/{locationID}/profile`. Empty `q` and empty `city` return `400` `invalid_body`. A non-bookable location returns `404` `not_found`

### Implementation for User Story 5

- [X] T054 [P] [US5] Define the search hit and public profile values in `internal/discovery/profile.go`. Public professional fields are `id` and `name` only
- [X] T055 [US5] Implement search and profile reads on `discovery.Service` in `internal/discovery/service.go` through a `SearchStore` interface declared in `internal/discovery`. Do not import `internal/catalog`
- [X] T056 [US5] Implement `SearchStore` in `internal/postgres/discovery/store.go` with SQL over the catalog tables. Do not import `internal/catalog` or `internal/scheduling`
- [X] T057 [US5] Implement `internal/discovery/httpapi/handlers.go` and call `Register` from `cmd/seve/main.go`

**Checkpoint**: Search and the public profile return only bookable locations.

---

## Phase 8: User Story 6 - Close time that must not be booked (Priority: P3)

**Goal**: An owner or a professional blocks time so new bookings are not offered, while an existing visit inside the block stays on the schedule.

**Independent Test**: Blocking a free afternoon removes that afternoon from new bookings. An appointment already inside a new block stays scheduled.

### Tests for User Story 6

- [X] T058 [P] [US6] Write failing table tests in `internal/scheduling/block_test.go`. A professional block withholds that person at every location. A location block withholds only that location. Overlapping blocks combine. An existing booked visit inside a new block stays `booked`. `starts_at` is before `ends_at`. Kind `professional` requires `professional_id` and an empty `location_id`. Kind `location` requires `location_id` and an empty `professional_id`. A refused block leaves existing blocks and appointments as they were, and the returned error states the reason
- [X] T059 [P] [US6] Write failing API tests in `internal/scheduling/httpapi/blocks_test.go` for `GET /time-blocks`, `POST /time-blocks`, and `DELETE /time-blocks/{timeBlockID}`. A professional session is the email match from T049 and can create and list only their own professional blocks. A refused block returns a `message` that states the reason for its `code` and leaves saved blocks and appointments unchanged. This story starts after T049

### Implementation for User Story 6

- [X] T060 [P] [US6] Create `TimeBlock` in `internal/scheduling/block.go` with kind `professional` or `location` and the field rules from the failing test
- [X] T061 [US6] Add create, list, and delete block use cases in `internal/scheduling/service.go`, and exclude those ranges from availability in the same file. A professional caller is an open account whose email equals the professional email, the same match as T049, and can block only their own time
- [X] T062 [US6] Persist blocks in `internal/postgres/scheduling/blocks.go` and `internal/postgres/migrations/005_time_blocks.sql`
- [X] T063 [US6] Add block handlers in `internal/scheduling/httpapi/blocks.go` and register them from `internal/scheduling/httpapi/handlers.go`. `from` and `to` are required on the list route

**Checkpoint**: New bookings honor professional blocks and one-location closures. Existing visits remain.

---

## Phase 9: User Story 7 - Look up a client (Priority: P3)

**Goal**: An owner reviews the people who have booked with this business, and a person can close their account without erasing the visit history.

**Independent Test**: A client with visits at two businesses appears, with only this business's visits, when this owner looks them up. After the client closes the account, those visits remain without name, email, and phone, and the person cannot sign in.

### Tests for User Story 7

- [X] T064 [P] [US7] Write failing table tests in `internal/scheduling/clients_test.go`. The client list is the distinct `client_account_id` values that have an appointment at this business. A person with no visit at this business is absent, including when they have visits elsewhere. A closed account contributes the visits and no name, email, or phone
- [X] T065 [P] [US7] Write failing table tests in `internal/identity/close_test.go`. Close sets `closed_at`, deletes sessions, replaces `email` with a unique non-routable tombstone, and clears `name` and `phone`. The original email can be registered again as a new account with no link to the old visits
- [X] T066 [P] [US7] Write failing API tests in `internal/scheduling/httpapi/clients_test.go` for `GET /clients` and `GET /clients/{accountID}`, and in `internal/identity/httpapi/close_test.go` for `DELETE /account` returning `204`

### Implementation for User Story 7

- [X] T067 [US7] Add `Close` to the identity service in `internal/identity/service.go` and the `DELETE /account` handler in `internal/identity/httpapi/close.go`
- [X] T068 [US7] Add client list and detail use cases in `internal/scheduling/clients.go`. Optional `q` matches name or email. `limit` defaults to 50 and is at most 200. `offset` defaults to 0. Closed accounts set `closed` true and leave contact fields null
- [X] T069 [US7] Implement those queries in `internal/postgres/scheduling/clients.go` and the handlers in `internal/scheduling/httpapi/clients.go`, registered from `internal/scheduling/httpapi/handlers.go`

**Checkpoint**: Owners can read their own client history, and closing an account removes contact details from that history.

---

## Phase 10: Polish & Cross-Cutting Concerns

**Purpose**: Confirm the whole service still matches the constitution and the quickstart

- [X] T070 [P] Run `gofmt` and `go vet` on `cmd/` and `internal/` and fix every failure
- [X] T071 Run `go test ./...` from the repository root and confirm it passes with no database and no network
- [X] T072 Walk through `specs/001-service-booking/quickstart.md` with PostgreSQL and an SMTP catcher, including `409` `time_taken` and `409` `location_mismatch`
- [X] T073 [P] Read `cmd/seve/main.go` and confirm it only loads config, constructs adapters and services, registers routes, and starts the poller and the process

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies
- **Foundational (Phase 2)**: Depends on Setup. Blocks every user story
- **User Stories (Phase 3+)**: Depend on Foundational. Story-specific dependencies are below
- **Polish (Phase 10)**: Depends on the stories selected for the release

### User Story Dependencies

- **User Story 1 (P1)**: After Foundational. No other story. Uses a fake `CatalogReader` until User Story 2
- **User Story 2 (P1)**: After Foundational. Independently testable. T038 connects it to User Story 1 so published data becomes bookable
- **User Story 3 (P2)**: After User Story 1, because it changes a booked appointment
- **User Story 4 (P2)**: After User Story 1, because the day view reads appointments. Professional email matching uses catalog data from User Story 2 when exercised through the real server
- **User Story 5 (P2)**: Domain and HTTP tests after Foundational. `internal/postgres/discovery/store.go` reads the catalog tables from User Story 2
- **User Story 6 (P3)**: After User Story 1, because availability must start excluding blocks, and after T049, because a professional block uses that same email match
- **User Story 7 (P3)**: After User Story 1, because a client record is derived from appointments. Account closure also extends Foundational identity

### Within Each User Story

- Failing tests come before the implementation they describe
- Domain types come before the service methods that use them
- Service methods come before HTTP handlers
- A repository method that checks and writes does both in one transaction

### Parallel Opportunities

- `[P]` applies only inside one subsection, after every task above that subsection is done.
- Tests in one story stay ahead of that story's implementation. A `[P]` implementation task does not start beside the test it is meant to fail.
- T009, T010, and T011 can run together after T004 and T005.
- T024 and T025 can run together after T022 and T023.
- T032, T033, and T034 can run together after T030 and T031.
- T021 follows T019. T029 follows T027. T039 follows T036.

---

## Parallel Example: User Story 1

```bash
# After T022 and T023 have been written and have failed:
Task: "Create Appointment in internal/scheduling/appointment.go"
Task: "Declare CatalogReader in internal/scheduling/catalog.go"
```

---

## Implementation Strategy

### MVP First (User Story 1)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational
3. Complete Phase 3: User Story 1
4. Stop and run `go test ./...` for the booking rules against the fake catalog

A demo where an owner publishes a real location and a client books it also needs Phase 4: User Story 2.

### Incremental Delivery

1. Setup and Foundational, then accounts and health
2. User Story 1, then booking rules pass on a fake catalog
3. User Story 2, then the publish-and-book quickstart path works
4. User Story 3, then clients and owners can change a visit
5. User Story 4, then the day view and visit outcomes work
6. User Story 5, then search and the public profile work
7. User Story 6 after User Story 4, then blocks. User Story 7, then client history and account closure

### Parallel Team Strategy

After Foundational:

- Developer A: User Story 1, then User Story 3
- Developer B: User Story 2, then the `CatalogReader` wiring in T038
- Developer C: User Story 5 domain and HTTP tests, then the store after User Story 2's migration

The scheduling owner finishes User Story 4 through T049, then User Story 6, then User Story 7, so those stories do not edit `internal/scheduling/service.go` at the same time.

---

## Notes

- `[P]` tasks use different files and do not depend on an unfinished task
- `[USn]` maps the task to one user story
- Confirm a new test fails before writing the production code that makes it pass
- `cmd/seve/main.go` is edited by one story at a time
- Commit after each task or a failing-test plus implementation pair

## Phase 11: Convergence

- [ ] T076 Review `docker-compose.yml` and either keep it as the local PostgreSQL 16 and SMTP dependency used to run the quickstart, or remove it per plan: project structure (unrequested)
