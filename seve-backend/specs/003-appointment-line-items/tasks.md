---
description: "Task list for appointment line items"
---

# Tasks: Appointment Line Items

**Input**: Design documents from `/specs/003-appointment-line-items/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/appointments.md, quickstart.md

**Tests**: Required for this feature. The constitution (Principle III) and plan.md say domain tests and API tests are written first and must fail before the implementation that makes them pass. Default `go test ./...` uses handwritten fakes and must not need a database or the network. Database tests use the `postgres` build tag and skip when `SEVE_DATABASE_URL` is unset.

**Organization**: Tasks are grouped by user story so each story can be implemented and tested on its own.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: Which user story this task belongs to (US1, US2, US3)
- Setup, Foundational, and Polish tasks have no story label

## Path Conventions

- Go module `seve` at the repository root
- Domain rules: `internal/scheduling/`
- JSON handlers: `internal/scheduling/httpapi/`
- SQL and pgx: `internal/postgres/scheduling/` and `internal/postgres/migrations/`
- Served contract: `specs/001-service-booking/contracts/openapi.yaml`
- Feature contract: `specs/003-appointment-line-items/contracts/appointments.md`
- Catalog and discovery stay unchanged

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Keep the existing module and package layout from plan.md

- [X] T001 Leave `go.mod` on module `seve`, Go `1.27`, and `github.com/jackc/pgx/v5` v5.12.0. Do not add a module requirement, a feature package, an environment variable, or an error code

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Store an ordered list of copied services on one visit, and keep a one-service booking as one line. No user story starts before this phase.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

### Tests

- [X] T002 [P] Write failing constructor tests in `internal/scheduling/appointment_test.go`. `NewAppointment` accepts 1 through 10 lines and rejects an empty list, an 11th line, a blank `service_name`, a `duration_minutes` outside 5 through 480, a negative `price_minor`, and a zero service id. `ends_at` is the start plus the sum of the durations in elapsed minutes. The range stays half-open. `Duration()` and `PriceMinor()` return those sums. The scalar service name is line 1. The same service id may occupy more than one position, and both durations and prices count. `Move` keeps the same lines and recomputes `ends_at` from them. There is no method that adds, removes, or reorders lines. `LoadAppointment` rebuilds a stored order, including a duration outside 5 through 480, without repeating those checks. Line fields and appointment line storage stay unexported. `Lines()` returns a copy
- [X] T003 [P] Write a failing test in `internal/postgres/scheduling/migration_007_test.go` that reads `internal/postgres/migrations/007_appointment_lines.sql`. The script creates `appointment_lines` with primary key `(appointment_id, position)`, `position` from 1 through 10, required non-empty `service_name`, `duration_minutes` from 5 through 480, and `price_minor` of zero or greater. `appointment_id` references `appointments(id)`. `service_id` is required and is not a foreign key. The script inserts one position-1 row from each existing `appointments` row before it drops `service_id`, `service_name`, `duration_minutes`, and `price_minor`. It does not change the booked overlap exclusion constraint
- [X] T004 [P] Write a failing `postgres` build-tag test in `internal/postgres/scheduling/repo_test.go` that skips when `SEVE_DATABASE_URL` is unset. `Book` of one visit with two lines writes one `appointments` row and two `appointment_lines` rows in that order, and writes no `service_id`, `service_name`, `duration_minutes`, or `price_minor` column on `appointments`. An overlapping second `Book` for the same professional writes neither an appointment nor lines. `SaveBooked` changes the visit range and does not update line rows. A read of an appointment with no lines returns an error. `DeliverReminder` loads the lines after the appointment lock and before the decide callback

### Implementation

- [X] T005 Add unexported `Line` values to `Appointment` in `internal/scheduling/appointment.go`, with the rules from T002. `NewLine` returns an error for a blank name, a duration outside 5 through 480, a negative price, or a zero service id. Update `NewAppointment` and `LoadAppointment` and their call sites in `internal/scheduling/service.go`, `internal/scheduling/dispatch_test.go`, `internal/scheduling/reminder_test.go`, `internal/scheduling/agreement_test.go`, `internal/postgres/scheduling/repo.go`, and `internal/postgres/scheduling/repo_test.go`. `Book` in `internal/scheduling/service.go` still accepts one service id and stores it as one line. `internal/scheduling/mem.go` keeps storing the `Record` and needs no second line table
- [X] T006 [P] Add `internal/postgres/migrations/007_appointment_lines.sql` with the table, checks, backfill, and column drops asserted by T003
- [X] T007 Persist every line in the existing `Book` transaction in `internal/postgres/scheduling/repo.go`, ordered by `position` starting at 1. Load lines in the same repository method as every appointment read, including `DeliverReminder` after `FOR UPDATE OF a` and before `decide`. `SaveBooked` does not write `appointment_lines`. An appointment with no lines is a repository error. Keep the overlap and block checks on `starts_at` and `ends_at`

**Checkpoint**: A one-service visit is one line. Existing booking tests still pass. The single-service columns are gone from new writes.

---

## Phase 3: User Story 1 - Book a sequence of services (Priority: P1) 🎯 MVP

**Goal**: A signed-in client confirms Haircut then Color as one visit, with one professional and one continuous range. Each line keeps the name, duration, and price from confirmation.

**Independent Test**: With one bookable location, two services, and one professional who performs both, a client confirms Haircut then Color and both parties see one visit with those two lines, one professional, and an end equal to the start plus both durations.

### Tests for User Story 1

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T008 [P] [US1] Write failing tests in `internal/scheduling/service_test.go` for `specs/003-appointment-line-items/contracts/appointments.md`. Haircut then Color books one visit: line 1 is Haircut, line 2 is Color, the duration and price are the sums, and Color starts when Haircut ends. Color then Haircut is stored in that order. The same service id twice counts duration and price twice. A professional who performs only one of the two services returns `ErrProfessionalUnavailable`. When the caller omits the professional, the eligible professional with the lowest id who is free for the whole summed range is assigned. A start that fits only the first duration is withheld. A later menu change to name, duration, or price leaves the stored lines unchanged. The booking mail subject stays `Visit booked` and the body contains `Service: Haircut` and then `Service: Color` before `Professional:`. The first missing service id returns `ErrNotFound` before a later withdrawn service is considered. A withdrawn service, a location that is not `active`, or a business that is not accepting bookings returns `ErrNotBookable`. Availability with an omitted professional and nobody eligible returns no slots. A provided professional who cannot perform every selected service returns `ErrProfessionalUnavailable`
- [X] T009 [P] [US1] Write failing HTTP tests in `internal/scheduling/httpapi/handlers_test.go`. `POST /v1/appointments` with `service_ids` and no `service_id` returns `201` and `lines` in that order, with scalar `service_name` equal to line 1, `duration_minutes` the sum, and `price_minor` the sum. A body that includes a valid `service_id` books that one service and does not read `service_ids`, even when that array is longer than 10 or is not an array of UUIDs. When `service_id` is absent, an empty `service_ids`, an 11th id, or a non-UUID is `400` with `code` `invalid_body` and writes no visit. `GET /v1/locations/{locationID}/availability` repeats `service_ids` in order; `service_id` in the response is the first id; each slot end is the start plus the current summed duration. A present query `service_id` is the only selected service and a bad `service_ids` query is ignored. An omitted professional with nobody eligible is `200` and `slots` is empty. A `professional_id` who cannot perform every service is `409` with `code` `professional_unavailable`
- [X] T010 [P] [US1] Extend `specs/001-service-booking/contracts/openapi_test.go` so the served document describes optional `service_ids` on create and availability, required `lines` on `Appointment`, and no new path. A one-service `service_id` request remains documented as valid

### Implementation for User Story 1

- [X] T011 [US1] Change `Availability` and `Book` in `internal/scheduling/service.go` to accept ordered service ids. A professional qualifies only when `eligible` in `internal/scheduling/timeutil.go` is true for every distinct id. Fit, grid, notice, horizon, block, and overlap checks use the summed duration and the existing half-open range. `chooseOpen` still assigns the lowest id when the professional is omitted. A duplicate id copies that service's current name, duration, and price onto each position. Add `serviceLines` in `internal/scheduling/message.go` and use it from `message` so each copied name is one `Service:` line, in order. A one-line visit still produces exactly `Service: Haircut`. Update the one-service call sites in `internal/scheduling/service_test.go`, `internal/scheduling/agreement_test.go`, `internal/scheduling/schedule_test.go`, `internal/scheduling/change_test.go`, `internal/scheduling/block_test.go`, and `internal/scheduling/clients_test.go` to pass a one-element list
- [X] T012 [US1] Teach `availability` and `createAppointment` in `internal/scheduling/httpapi/handlers.go` the `service_id` and `service_ids` rules from T009. Decode with `json.RawMessage` or an equivalent so an invalid `service_ids` is not parsed when `service_id` is present. Add `lines` to `appointmentJSON` and fill every existing appointment response from `fromRecord`, including derived line start and end in the location time zone. The last line end equals the visit end. Scalar `service_name`, `duration_minutes`, and `price_minor` follow the compatibility rules in `specs/003-appointment-line-items/contracts/appointments.md`. Do not add a route or an error code
- [X] T013 [P] [US1] Update `specs/001-service-booking/contracts/openapi.yaml` so availability, create appointment, and `Appointment` match `specs/003-appointment-line-items/contracts/appointments.md`. Do not add a path. Keep `service_id` valid for a one-service request

**Checkpoint**: User Story 1 works alone. A sequence is one visit, and a `service_id` booking is still one line with the same scalar values as today.

---

## Phase 4: User Story 2 - Change the whole visit (Priority: P2)

**Goal**: A move or cancellation changes the one reservation. The lines stay in the confirmed order, and the freed or newly reserved time is the whole summed range.

**Independent Test**: Starting from an upcoming Haircut then Color visit outside the notice window, the client moves it to another open start and then cancels it. The lines stay in order until cancellation, and the professional's previous range becomes free.

### Tests for User Story 2

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T014 [P] [US2] Write failing tests in `internal/scheduling/change_test.go`. A client move keeps both lines, their order, and their copied name, duration, and price. The new end uses that stored sum even after the menu duration changes. The previous range is free. A client `location_id` returns `ErrLocationMismatch`. After the notice cutoff, a client move returns `ErrNoticePassed` and the original range stays. An owner can move the visit to a professional who performs every stored service id, including when that menu service was renamed or withdrawn. An owner move to a professional who performs only one stored service returns `ErrProfessionalUnavailable` and the original professional stays. Cancel, complete, and no-show apply once to the whole visit and do not write lines. A finished visit returns `ErrStatusFinal`
- [X] T015 [P] [US2] Write failing HTTP tests in `internal/scheduling/httpapi/change_test.go`. `POST /v1/appointments/{appointmentID}/reschedule` with an extra `service_ids` still only moves the visit and returns the original lines. A refused professional change is `409` with `code` `professional_unavailable`. The move mail contains every `Service:` line in order and the subject stays `Visit moved`. Cancel mail uses the same service lines and the subject stays `Visit cancelled`

### Implementation for User Story 2

- [X] T016 [US2] Change `Reschedule` in `internal/scheduling/change.go` to require the destination professional to perform every distinct service id stored on the lines. Do not read the menu service's `active` or `withdrawn` state. The range length is the stored duration sum. Leave the reschedule decoder in `internal/scheduling/httpapi/change.go` limited to `start`, `professional_id`, and `location_id` so `service_ids` is ignored. `Move` already keeps lines; do not add a line-edit method

**Checkpoint**: User Stories 1 and 2 both hold. A sequenced visit moves and cancels as one block, and its lines stay fixed.

---

## Phase 5: User Story 3 - Read the sequence (Priority: P2)

**Goal**: The day, the client history, and the reminder name every service in order. A visit appears once. Search and the public profile still list services one by one.

**Independent Test**: With one booked Haircut then Color visit, the owner's day shows one entry naming both services in that order, the client's visit list shows both lines and the total price, and a due reminder names both services.

### Tests for User Story 3

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T017 [P] [US3] Extend `internal/scheduling/reminder_test.go`. A two-line visit produces `Service: Haircut` and then `Service: Color` before `Professional:`. A one-line visit still has exactly one `Service: Haircut` line. Subjects, first lines, windows, and the UTC fallback stay as in `specs/002-visit-reminders/contracts/reminders.md`. `Start` and `End` are the visit start and end. Sending the reminder does not change lines, status, start, professional, or location
- [X] T018 [P] [US3] Extend `internal/scheduling/schedule_test.go` and `internal/scheduling/httpapi/schedule_test.go` so a day with a Haircut then Color visit returns one visit, with both lines in order, not one visit per line. A location filter and a professional's own day still return only those visits, each with its lines
- [X] T019 [P] [US3] Extend `internal/scheduling/clients_test.go` and `internal/scheduling/httpapi/clients_test.go` so the client's visits and the owner's client view show the lines in order, each derived start and end, the total duration, the total price, the professional, and the visit start and end
- [X] T020 [P] [US3] Extend `internal/discovery/httpapi/handlers_test.go` so a public profile still lists Haircut as its own service and the search and profile JSON do not contain `lines` or a combined package

### Implementation for User Story 3

- [X] T021 [US3] Use `serviceLines` from `internal/scheduling/message.go` in `reminderMessage` in `internal/scheduling/reminder.go`. Do not change reminder windows, agreement time, recipients, or skip rules. Leave `internal/scheduling/httpapi/schedule.go` and `internal/scheduling/httpapi/clients.go` returning one appointment object per visit through `fromRecord`. Do not import scheduling from `internal/discovery`

**Checkpoint**: All three stories work. A reader can name every service on one visit, and a one-service reminder still reads as that one service.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Check the whole feature against the quickstart

- [X] T022 Run `gofmt` on `internal/scheduling/`, `internal/scheduling/httpapi/`, and `internal/postgres/scheduling/`, then run `go vet ./...` from the repository root
- [X] T023 Run `go test ./internal/scheduling/ ./internal/scheduling/httpapi/ ./internal/postgres/scheduling/ -count=1` and `go test ./...` from the repository root. When `SEVE_DATABASE_URL` is set, also run `go test -tags postgres ./internal/postgres/scheduling/ -count=1`. Compare the results with `specs/003-appointment-line-items/quickstart.md`
- [X] T024 [P] Confirm `internal/catalog/` and `internal/discovery/` have no appointment-line types, and that `specs/001-service-booking/contracts/openapi.yaml` adds no path

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies
- **Foundational (Phase 2)**: Depends on Setup and blocks every user story
- **User Stories (Phase 3+)**: Depend on Foundational
- **Polish (Phase 6)**: Depends on the user stories being complete

### User Story Dependencies

- **User Story 1 (P1)**: Starts after Foundational. It does not need User Story 2 or 3
- **User Story 2 (P2)**: Starts after User Story 1, because it moves a visit that already has stored lines. It edits `internal/scheduling/change.go` and `internal/scheduling/httpapi/change_test.go`
- **User Story 3 (P2)**: Starts after User Story 1, because the reminder uses `serviceLines` from `internal/scheduling/message.go`. It can run beside User Story 2

### Within Each User Story

- Tests are written and fail before implementation
- The line model and migration land before multi-service booking
- `Book` and `Availability` land before the HTTP decoder
- The shared service-line email text lands before the reminder uses it

### Parallel Opportunities

- T002, T003, and T004 can run together
- T005 and T006 can run together after those tests exist
- T008, T009, and T010 can run together
- T011 and T013 can run together
- T014 and T015 can run together
- T017, T018, T019, and T020 can run together
- After User Story 1, User Story 2 and User Story 3 can run together

---

## Parallel Example: User Story 1

```bash
# Tests first, in parallel:
Task: "Write failing booking tests in internal/scheduling/service_test.go"
Task: "Write failing HTTP tests in internal/scheduling/httpapi/handlers_test.go"
Task: "Extend specs/001-service-booking/contracts/openapi_test.go"

# Then implementation:
Task: "Accept ordered service ids in internal/scheduling/service.go"
Task: "Update specs/001-service-booking/contracts/openapi.yaml"
Task: "Decode service_id or service_ids in internal/scheduling/httpapi/handlers.go"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational
3. Complete Phase 3: User Story 1
4. **STOP and VALIDATE**: `go test ./internal/scheduling/ ./internal/scheduling/httpapi/ -count=1` shows Haircut then Color as one visit, and a `service_id` booking as one line

### Incremental Delivery

1. Setup and Foundational store every visit as ordered lines and backfill existing rows
2. User Story 1 books a sequence and keeps the old one-service request
3. User Story 2 moves and cancels that sequence as one block
4. User Story 3 shows the sequence on the day, in client history, and in reminders
5. Polish runs the quickstart commands

### Parallel Team Strategy

After Foundational, one developer owns User Story 1. After that story, one developer can own User Story 2 while another owns User Story 3.

---

## Notes

- [P] tasks use different files and do not wait on each other
- The MVP demo is User Story 1. A `service_id` request must keep booking that one service, including when `service_ids` is also present
- Commit after each task or logical group
- `position` is 1 through 10 and contiguous. `duration_minutes` is 5 through 480. `price_minor` is zero or greater
- Lines are inserted with the appointment and are not updated by a move, a cancellation, a completion, a no-show, or a reminder

## Phase 7: Convergence

- [X] T025 Reject an availability query when `service_id` is present but not a UUID, including an empty value, with `400` `invalid_body`, and do not read `service_ids` per plan: availability query (partial)
