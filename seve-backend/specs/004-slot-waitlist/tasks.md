---
description: "Task list for the slot waitlist"
---

# Tasks: Slot Waitlist

**Input**: Design documents from `/specs/004-slot-waitlist/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/waits.md, quickstart.md

**Tests**: Required for this feature. The constitution (Principle III) and plan.md say domain tests and API tests are written first and must fail before the implementation that makes them pass. Default `go test ./...` uses handwritten fakes and must not need a database or the network. Database tests use the `postgres` build tag and skip when `SEVE_DATABASE_URL` is unset.

**Organization**: Tasks are grouped by user story so each story can be implemented and tested on its own.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: Which user story this task belongs to (US1, US2, US3, US4)
- Setup, Foundational, and Polish tasks have no story label

## Path Conventions

- Go module `seve` at the repository root
- Domain rules: `internal/scheduling/`
- JSON handlers: `internal/scheduling/httpapi/`
- SQL and pgx: `internal/postgres/scheduling/` and `internal/postgres/migrations/`
- Account closure hook: `internal/identity/` and `cmd/seve/main.go`
- Served contract: `specs/001-service-booking/contracts/openapi.yaml`
- Feature contract: `specs/004-slot-waitlist/contracts/waits.md`
- Catalog, discovery, and the mail poller stay unchanged

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Keep the existing module and package layout from plan.md

- [X] T001 Leave `go.mod` on module `seve`, Go `1.27`, and `github.com/jackc/pgx/v5` v5.12.0. Do not add a module requirement, a feature package, an environment variable, or a second mail poller

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: A wait can be identified, stored, and distinguished from a visit. No user story starts before this phase.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

### Tests

- [X] T002 [P] Write a failing test in `internal/platform/ids_test.go`. `NewWaitID` returns a non-zero id from the injected generator. `ParseWaitID` accepts the canonical `String` form and rejects a blank string, a short string, and a non-hex string. `String` is 36 characters with hyphens. `IsZero` is true only for the zero id. The type is `[16]byte`, matching `AppointmentID`
- [X] T003 [P] Write a failing test in `internal/postgres/scheduling/migration_008_test.go` that reads `internal/postgres/migrations/008_waits.sql`. The script creates `waits` with required `id` primary key, `client_account_id`, `business_id`, `location_id`, `starts_at`, `service_key`, `status`, and `created_at`. `professional_id` and `opening_mail_id` may be null. `status` allows only `active`, `left`, `booked`, `expired`, and `closed`. A unique index on `(client_account_id, location_id, starts_at, service_key, professional_id)` uses `NULLS NOT DISTINCT` and applies only `WHERE status = 'active'`. An index exists on `(business_id, status, starts_at)`. `opening_mail_id` references `outbound_mail(id)`. There is no foreign key to a catalog table and none that deletes a wait when an account is closed. The script creates `wait_services` with primary key `(wait_id, position)`, `position` from 1 through 10, required `service_id`, and `wait_id` referencing `waits(id)`. `service_id` is not a foreign key. The script does not alter `appointments` and does not mention `appointments_booked_no_overlap`
- [X] T004 [P] Write failing constructor tests in `internal/scheduling/wait_test.go`. `NewWait` accepts 1 through 10 service ids and rejects an empty list and an 11th id. The same service id may occupy more than one position. `service_key` is those ids in order, canonical UUID text, joined by commas, and is not exported for JSON. An empty professional and a named professional are different requests. `starts_at` is stored as given. Initial status is `active`. `opening_mail_id` starts empty. `created_at` is the injected clock time, not `time.Now`. `Leave`, `MarkBooked`, `Expire`, and `Close` succeed only from `active` and set `left`, `booked`, `expired`, and `closed`. None of them returns to `active`. A second transition returns an error and keeps the first terminal status. Fields that protect those rules stay unexported

### Implementation

- [X] T005 Add `WaitID` in `internal/platform/ids.go` with `NewWaitID`, `ParseWaitID`, `String`, and `IsZero`, using the same UUID bytes, version bits, and canonical text as `AppointmentID`
- [X] T006 [P] Add `internal/postgres/migrations/008_waits.sql` with the tables, checks, unique index, lookup index, and `outbound_mail` reference asserted by T003. Do not rewrite `appointments`
- [X] T007 [P] Add `Wait` in `internal/scheduling/wait.go` with the rules from T004. Add `ErrTimeOpen`, `ErrAlreadyBooked`, and `ErrWaitLimit` in `internal/scheduling/errors.go`. Error strings are lowercase and have no trailing punctuation. Do not call `time.Now`

**Checkpoint**: A wait value can be built and the migration file matches the data model. Appointment booking still behaves as it does today.

---

## Phase 3: User Story 1 - Ask to be told when a taken time frees (Priority: P1) 🎯 MVP

**Goal**: A signed-in client who loses a confirmation can ask to be notified for that location, ordered services, start, and professional choice. Asking creates no visit and reserves nothing.

**Independent Test**: With one bookable location and one professional who is already booked for the whole visit the client wants, the client confirms that start, gets no visit, asks to be notified, and is waiting only for that location, those services in that order, that start, and that professional.

### Tests for User Story 1

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T008 [P] [US1] Write failing tests in `internal/scheduling/wait_test.go` for `JoinWait`. Another client's booked visit makes `JoinWait` save one `active` wait for that client, location, ordered service ids, start, and named professional, and it does not change the occupying visit. Omitting the professional when every qualifying professional is taken stores an empty professional. The same active request returns the existing id and does not insert a second row. A request that `Book` would accept returns `ErrTimeOpen` and inserts nothing. A start occupied only by the caller's own visit returns `ErrAlreadyBooked` and inserts nothing. A missing service returns `ErrNotFound`. A withdrawn service, a location that is not `active`, or a business that is not accepting bookings returns `ErrNotBookable`. Hours, the 15-minute grid, the 90-day horizon, the minimum notice, a block, or a professional who cannot perform every selected service returns `ErrProfessionalUnavailable` and inserts nothing. The eleventh distinct `active` wait returns `ErrWaitLimit` and leaves the first ten. `service_id` is the whole list when it is present, and `service_ids` is ignored. Haircut then Color is a different wait from Color then Haircut. The same service id twice is a different wait from that service once. Two clients confirming one remaining start still keep exactly one visit. No mail is queued because the client asked
- [X] T009 [P] [US1] Write failing HTTP tests in `internal/scheduling/httpapi/waits_test.go`. `POST /v1/appointments` for a taken start stays `409` with `code` `time_taken` and message `That time was just taken. Choose another, or ask to be notified if it frees up.` It writes no visit and no wait. `POST /v1/waits` with that same `location_id`, `service_id`, `professional_id`, and `start` returns `201`, `reserved` false, the current service name, duration, and `price_minor`, and no appointment. A second identical call returns `200` and the same wait id. Omitting `professional_id` returns `any_professional` true and omits `professional_id` and `professional_name`. An open start is `409` `time_open` with message `That time is open. Confirm it to keep it.` The caller's own visit alone is `409` `already_booked` with message `That time is on a visit you already have.` The eleventh active wait is `409` `wait_limit` with message `You already have 10 waits.` A missing field, a non-UUID, an empty `service_ids` when `service_id` is absent, or an 11th service is `400` `invalid_body` and writes nothing. When `service_id` is present, a bad `service_ids` is ignored. An unknown location or a service from another business is `404` `not_found`. No signed-in caller is `401` `unauthenticated`. `GET /v1/schedule` for the owner does not include the wait. Joining queues no email to the business or the professional

### Implementation for User Story 1

- [X] T010 [US1] Implement `JoinWait` in `internal/scheduling/wait.go` and `SaveWait` on `internal/scheduling/mem.go`. `SaveWait` is one critical section: lock the caller's `active` rows, return the existing row when `client_account_id`, `location_id`, `starts_at`, `service_key`, and `professional_id` match, return `ErrWaitLimit` when 10 `active` rows exist, and insert `waits` plus `wait_services` only when another client's booked visit still overlaps the request. A request that the pre-check called taken and the locked visits show is free returns `ErrTimeOpen` and inserts nothing. `service_key` is written in the same insert as the positions. Normalize `starts_at` into the location time zone the same way `Book` does. Reuse the booking offer checks. Do not create an appointment. Do not import `net/http` or pgx
- [X] T011 [US1] Add `SaveWait` to `internal/postgres/scheduling/wait.go` with the same lock, duplicate, cap, occupancy recheck, and insert in one transaction. `SELECT ... FOR UPDATE` the caller's `active` waits before the count and the insert. Keep `var _ scheduling.Repository` compiling
- [X] T012 [US1] Register `POST /waits` in `internal/scheduling/httpapi/handlers.go` and decode it in `internal/scheduling/httpapi/waits.go` with the same `service_id` / `service_ids` rules as `createAppointment`. There is no `client_id`. Map `ErrTimeOpen`, `ErrAlreadyBooked`, and `ErrWaitLimit` in `writeErr` to `409` `time_open`, `already_booked`, and `wait_limit` with the messages in T009. Change the `time_taken` message to `That time was just taken. Choose another, or ask to be notified if it frees up.` Return `201` for a new wait and `200` for the existing active wait. The JSON includes current `location_name`, ordered `services`, `service_ids`, `start`, `end` from the current duration sum in the location time zone, and `reserved` false. `any_professional` true omits `professional_id` and `professional_name`. A zone that cannot be loaded uses UTC. The handler calls only `JoinWait`

**Checkpoint**: User Story 1 works alone. A lost confirmation can become one wait, and the occupied visit is unchanged.

---

## Phase 4: User Story 2 - Hear when a cancellation or a move frees that time (Priority: P1)

**Goal**: A waiting client receives one email when a cancellation or a successful move makes that start bookable. The email does not reserve the time. The first person to confirm keeps the visit.

**Independent Test**: With one client waiting for a start that is fully covered by another client's visit, cancel that visit and confirm the waiting client receives one email, the time is still open, and a different client can confirm it first.

### Tests for User Story 2

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T013 [P] [US2] Write failing tests in `internal/scheduling/release_test.go`. Cancelling another client's visit that makes a named wait bookable queues one mail with subject `A time you asked for is open` and first line `A time you asked for is open. It is not reserved. Confirm it to keep it.` The body then has `Location:`, one `Service:` / `Duration: {n} minutes` / `Price: {price_minor} {currency}` group per selected service in order, `Professional: {current name}`, and RFC3339 `Start` and `End` in the location time zone. The price is the current minor integer with no decimal point and no thousands separator. The body does not contain another client's name, a phone number, or `Changed:`. An any-professional wait uses exactly `Professional: A professional who performs every selected service` and does not contain a person's name. The business and the professional are not recipients. The cancelling client receives `Visit cancelled` and no opening subject. A refused cancel or refused move writes no opening mail and leaves the visit unchanged. A partial overlap or a block that still covers the start sends nothing and leaves the wait `active`. A longer cancellation sends mail only when the whole current waited duration fits. A second evaluation while the start stays bookable does not queue a second opening mail. After someone else books that start, `opening_mail_id` is cleared and no opening mail is queued. The next cancellation may queue one new opening mail. `Book` by the waiting client for that location, ordered services, and start marks the wait `booked`, sends `Visit booked`, and does not send the opening subject. A named wait stays `active` when that client books a different professional. Complete, no-show, and block deletion queue no opening mail. A successful move queues an opening mail for a wait the previous range makes bookable and none for the destination. The mover is not emailed about the time they left. A closed account or a blank email marks the wait `closed` and queues nothing. A start the minimum notice would reject is marked `expired` and is not emailed. A wait that is no longer `active` when the effect is written gets no mail
- [X] T014 [P] [US2] Write a failing `postgres` build-tag test in `internal/postgres/scheduling/repo_test.go` that skips when `SEVE_DATABASE_URL` is unset. One cancellation that makes one active wait bookable updates the appointment, inserts the cancellation mail, inserts one opening mail with an empty `sent_at`, and sets that wait's `opening_mail_id` in one transaction. A failed decide rolls the appointment status, both mails, and the wait change back. A successful `Book` that covers the waited start clears `opening_mail_id` and inserts no opening mail. Two overlapping confirms still leave one appointment and no wait row

### Implementation for User Story 2

- [X] T015 [US2] Add a release decider and an absorb decider in `internal/scheduling/release.go`. Extend `Book`, `SaveBooked`, and `SaveStatus` on the `Repository` interface in `internal/scheduling/service.go` with a decider. `nil` reads no waits and writes no wait effects. `Cancel` and a successful `Reschedule` in `internal/scheduling/change.go` pass the release decider. `Book` passes the absorb decider. `Complete` and `NoShow` pass `nil`. `CreateBlock` and `DeleteBlock` stay unchanged. Update every existing call site, including `internal/scheduling/mem.go` and the tests, so a nil decider keeps today's behavior. The decider receives the before and after booked visits, the blocks, and the locked active waits. It may read the catalog through the existing reader and must not call the scheduling repository. Release queues a mail only for a false-to-true bookable change, a null `opening_mail_id`, a client who is not the actor, and an open account with an email. Absorb never queues an opening mail. Bookable uses the same helpers as `Book` and the current menu duration. Compose the opening body from T013 in `internal/scheduling/message.go` without changing `Visit booked`, `Visit moved`, or `Visit cancelled`
- [X] T016 [US2] Apply those effects inside the open transaction in `internal/postgres/scheduling/repo.go` and `internal/scheduling/mem.go` after the appointment write and before commit. Lock the business's active waits with `FOR UPDATE` in postgres. Skip an effect whose row is no longer `active`, and do not insert its mail. Set `opening_mail_id` only when the mail row is inserted. Clear it when the wait stays `active` and is not bookable. Insert opening mail with an empty `sent_at` through the existing `outbound_mail` insert. Do not change reminder selection or `internal/notification`

**Checkpoint**: User Stories 1 and 2 both hold. A freed start emails each waiting client once, and anyone can still confirm it first.

---

## Phase 5: User Story 3 - Stop waiting when the notice can no longer help (Priority: P2)

**Goal**: A client can see each active wait and leave it. A wait ends when the start is inside the minimum notice, when it is in the past, or when the account closes. Leaving or ending a wait does not change a visit.

**Independent Test**: With one active wait, the client leaves it, the covering visit is then cancelled, and the client receives no opening email.

### Tests for User Story 3

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T017 [P] [US3] Write failing tests in `internal/scheduling/wait_test.go` and `internal/scheduling/httpapi/waits_test.go`. `GET /v1/waits` returns `200` and the caller's `active` waits ordered by `start`, each with the location, the services in order, the current name, duration, and `price_minor`, the named professional or `any_professional` true, and `reserved` false. Another client's waits are absent. A start before the clock plus the business minimum notice is omitted and stored as `expired`. Minimum notice zero keeps a start equal to the clock and expires a start before the clock. `DELETE /v1/waits/{waitID}` by the owner of an `active` wait returns `204` and an empty body. A later cancel or move sends that client no opening mail. An unknown id, another client's id, or a wait that is not `active` is `404` `not_found`. No signed-in caller is `401` `unauthenticated`. Joining, leaving, or expiring a wait leaves every saved visit's status, professional, location, and time unchanged. An opening mail already queued stays queued after leave, expiry, or account closure, and no second opening mail is sent
- [X] T018 [P] [US3] Extend `internal/identity/close_test.go` so `Close` still tombstones the account and then calls `WaitEnder.EndWaits` with that account id. A fake ender records the id. Update `NewService` call sites in `internal/identity/service_test.go` and `internal/identity/httpapi/handlers_test.go` so they pass a fake. In `internal/scheduling/wait_test.go`, `EndWaits` marks that client's `active` waits `closed`, inserts no mail, and leaves visits on the schedule

### Implementation for User Story 3

- [X] T019 [US3] Implement `ListWaits` and `LeaveWait` in `internal/scheduling/wait.go`, `internal/scheduling/mem.go`, and `internal/postgres/scheduling/wait.go`. Listing marks expired rows in one update before it returns the remaining `active` rows. Leaving sets `left` only for the caller's `active` row. Register `GET /waits` and `DELETE /waits/{waitID}` in `internal/scheduling/httpapi/handlers.go`. The handlers call one use case each and return the JSON from `specs/004-slot-waitlist/contracts/waits.md`
- [X] T020 [US3] Declare `WaitEnder` in `internal/identity/service.go` with `EndWaits(ctx, accountID) error`. Add it as the last parameter of `NewService`. `Close` closes the account, then calls `EndWaits`, and wraps that error with `%w`. Implement `EndWaits` on `scheduling.Service` so it sets that client's `active` waits to `closed` and inserts no mail. In `cmd/seve/main.go`, construct scheduling before identity and pass `*scheduling.Service` as the ender. Scheduling must not import identity

**Checkpoint**: User Stories 1 through 3 hold. A client who leaves, whose start can no longer be booked, or whose account is closed receives no later opening email.

---

## Phase 6: User Story 4 - Ask after a move loses the time (Priority: P2)

**Goal**: A client whose move loses the destination can ask to be notified about that destination. The visit they already have stays where it is. The owner cannot wait on the client's behalf.

**Independent Test**: With one upcoming visit and a destination that is already taken, the client tries to move, keeps the original visit, asks to be notified about the destination, and is waiting only for that destination.

### Tests for User Story 4

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T021 [P] [US4] Write failing tests in `internal/scheduling/httpapi/change_test.go` and `internal/scheduling/change_test.go`. A client move onto a taken destination returns `409` `time_taken` with message `That time was just taken. Choose another, or ask to be notified if it frees up.` and leaves the original visit reserved. `POST /v1/waits` for that destination returns `201`, writes no second visit, and does not move the original. A later cancellation that makes the destination bookable queues one opening mail, and the original visit stays until the client moves it. A move refused for notice, hours, or a professional who cannot perform the services does not offer a wait: the code is not `time_taken`, no wait is saved, and the original visit stays. An owner move onto a taken time stays unchanged and the request has no field that names the visit's client. `POST /v1/waits` by the owner, with no `client_id` accepted, waits for the owner's account only

### Implementation for User Story 4

- [X] T022 [US4] Keep the reschedule decoder in `internal/scheduling/httpapi/change.go` limited to `start`, `professional_id`, and `location_id`. Do not add `client_id` to `POST /waits` in `internal/scheduling/httpapi/waits.go`. A refused move must not call the release decider. A successful move already calls it from T015. If T021 fails because a refused destination still moves the visit or creates a wait for the visit's client, fix that path only

**Checkpoint**: All four stories hold. A lost move can become a wait for the destination without moving the current visit.

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Check the whole feature against the quickstart and the package boundaries

- [X] T023 Run `gofmt` on `internal/platform/`, `internal/scheduling/`, `internal/scheduling/httpapi/`, `internal/postgres/scheduling/`, `internal/identity/`, and `cmd/seve/`, then run `go vet ./...` from the repository root
- [X] T024 Run `go test ./internal/scheduling/ ./internal/scheduling/httpapi/ ./internal/identity/ ./internal/platform/ -count=1` and `go test ./...` from the repository root. When `SEVE_DATABASE_URL` is set, also run `go test -tags postgres ./internal/postgres/scheduling/ -count=1`. Compare the results with `specs/004-slot-waitlist/quickstart.md`
- [X] T025 [P] Update `specs/001-service-booking/contracts/openapi.yaml` and `specs/001-service-booking/contracts/openapi_test.go` so the served document lists `POST /v1/waits`, `GET /v1/waits`, and `DELETE /v1/waits/{waitID}`, the `time_taken` example uses the new message, and appointment create and reschedule gain no response field. Confirm `internal/catalog/`, `internal/discovery/`, and `internal/notification/` have no wait types

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies
- **Foundational (Phase 2)**: Depends on Setup and blocks every user story
- **User Stories (Phase 3+)**: Depend on Foundational
- **Polish (Phase 7)**: Depends on the user stories being complete

### User Story Dependencies

- **User Story 1 (P1)**: Starts after Foundational. It does not need User Story 2, 3, or 4
- **User Story 2 (P1)**: Starts after User Story 1, because the email needs a saved wait. It edits `internal/scheduling/service.go`, `internal/scheduling/change.go`, `internal/scheduling/mem.go`, and `internal/postgres/scheduling/repo.go`
- **User Story 3 (P2)**: Starts after User Story 2, because leaving is proven by a later cancellation sending no mail. It edits `internal/scheduling/wait.go`, `internal/identity/service.go`, and `cmd/seve/main.go`
- **User Story 4 (P2)**: Starts after User Story 2, because a freed destination uses the release decider. It can run beside User Story 3

### Within Each User Story

- Tests are written and fail before implementation
- `JoinWait` lands before the HTTP decoder
- The release decider lands before the postgres transaction applies its effects
- `ListWaits` and `LeaveWait` land before `WaitEnder` is wired

### Parallel Opportunities

- T002, T003, and T004 can run together
- T005, T006, and T007 can run together after those tests exist
- T008 and T009 can run together
- T013 and T014 can run together
- T017 and T018 can run together
- After User Story 2, User Story 3 and User Story 4 can run together

---

## Parallel Example: User Story 1

```bash
# Tests first, in parallel:
Task: "Write failing JoinWait tests in internal/scheduling/wait_test.go"
Task: "Write failing HTTP tests in internal/scheduling/httpapi/waits_test.go"

# Then implementation:
Task: "Save the wait in internal/scheduling/wait.go and internal/scheduling/mem.go"
Task: "Insert the wait in internal/postgres/scheduling/wait.go"
Task: "Decode POST /waits in internal/scheduling/httpapi/waits.go"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational
3. Complete Phase 3: User Story 1
4. **STOP and VALIDATE**: `go test ./internal/scheduling/ ./internal/scheduling/httpapi/ -count=1` shows a taken confirmation creates no visit, and `POST /v1/waits` saves one unreserved wait

### Incremental Delivery

1. Setup and Foundational add the wait value and `008_waits.sql` without changing a booked visit
2. User Story 1 lets the client ask after `time_taken`
3. User Story 2 emails that client when a cancel or a successful move frees the start
4. User Story 3 lets the client see and leave a wait, and ends it on notice or account closure
5. User Story 4 lets a lost move ask about the destination without moving the current visit
6. Polish runs the quickstart commands

### Parallel Team Strategy

After Foundational, one developer owns User Story 1. After User Story 2, one developer can own User Story 3 while another owns User Story 4.

---

## Notes

- [P] tasks use different files and do not wait on each other
- The first demo that matches the spec is User Story 1 plus User Story 2. User Story 1 alone saves the ask and does not yet send the opening email
- Commit after each task or logical group
- A wait is not an appointment. It must not enter `appointments_booked_no_overlap`
- `service_key` is the ordered canonical service ids joined by commas. Positions are 1 through 10 and contiguous
- The active unique key treats an empty `professional_id` as one value through `NULLS NOT DISTINCT`
- Opening mail is queued in the cancel or move transaction with an empty `sent_at`. The existing poller delivers and retries that same row
- Scheduling does not import identity. Identity declares `WaitEnder` and `cmd/seve` passes the scheduling service

---

## Phase 8: Convergence

- [X] T026 Return `ErrTimeTaken` from `Reschedule` in `internal/scheduling/change.go` only when the destination passes the hours, 15-minute grid, 90-day horizon, actor notice, and block checks already applied by `startAllowed`, and another booked visit still overlaps it. A destination outside hours, off the grid, past the horizon, inside that notice, or covered by a block must stay `ErrProfessionalUnavailable` even when a visit also overlaps, and `JoinWait` must save nothing. Write the failing test first in `internal/scheduling/change_test.go`: a client who may still move, a destination that does not fit the location close and overlaps another client's booked visit, expects `ErrProfessionalUnavailable`, and leaves the original visit unchanged per US4/AC4 and FR-019 (contradicts)
