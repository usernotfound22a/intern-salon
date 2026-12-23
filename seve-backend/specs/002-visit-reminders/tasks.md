---
description: "Task list for visit reminders"
---

# Tasks: Visit Reminders

**Input**: Design documents from `/specs/002-visit-reminders/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/reminders.md, quickstart.md

**Tests**: Required for this feature. The constitution (Principle III) and plan.md say domain tests are written first and must fail before the implementation that makes them pass. Default `go test ./...` uses handwritten fakes and must not need a database or the network. Database tests use the `postgres` build tag and skip when `SEVE_DATABASE_URL` is unset.

**Organization**: Tasks are grouped by user story so each story can be implemented and tested on its own.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: Which user story this task belongs to (US1, US2, US3)
- Setup, Foundational, and Polish tasks have no story label

## Path Conventions

- Go module `seve` at the repository root
- Composition root: `cmd/seve/`
- Reminder rules: `internal/scheduling/`
- SQL and pgx: `internal/postgres/scheduling/` and `internal/postgres/migrations/`
- Existing SMTP sender: `internal/notification/` (scheduling must not import it)
- Email contract: `specs/002-visit-reminders/contracts/reminders.md`

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Keep the existing module and package layout from plan.md

- [X] T001 Leave `go.mod` on module `seve`, Go `1.27`, and `github.com/jackc/pgx/v5` v5.12.0. Do not add a module requirement for reminders

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Remember when the current start was agreed, without exposing that fact on the HTTP API. No user story starts before this phase.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

### Tests

- [X] T002 [P] Write a failing test in `internal/scheduling/agreement_test.go` that `Book` sets the agreement time to the scheduling clock, that `Move` writes the clock only when the absolute start instant changes, and that the same start instant keeps the previous value when the professional or the location changes. A stored `NULL` agreement time stays nil through `LoadAppointment`. Fields that protect the value stay unexported
- [X] T003 [P] Add a regression assertion in `internal/scheduling/httpapi/handlers_test.go` that an appointment JSON object does not contain the key `start_agreed_at`. The booking routes and status codes stay as they are

### Implementation

- [X] T004 Add the unexported agreement time to `Appointment` in `internal/scheduling/appointment.go`. Expose it with `StartAgreedAt() *time.Time`. `LoadAppointment` in that file accepts the stored value, including nil. `Move` takes the agreement clock and sets the time only when `starts.UTC()` differs from the previous start; the same instant keeps the previous value. Update the `LoadAppointment` call in `internal/postgres/scheduling/repo.go` and `internal/postgres/scheduling/repo_test.go`
- [X] T005 [P] Add `internal/postgres/migrations/006_reminders.sql`. `appointments.start_agreed_at` is a nullable `timestamptz`. `NULL` only for rows already stored when this column is added. Create `visit_reminder` with required immutable `id`, required `appointment_id` referencing `appointments.id`, required `starts_at`, required `kind` of `day_before` or `hour_before`, required `outcome` of `sent` or `skipped`, `mail_id` required when `outcome` is `sent` and empty when `outcome` is `skipped` and referencing `outbound_mail.id`, and required `created_at`. Unique on `(appointment_id, starts_at, kind)`
- [X] T006 Persist `start_agreed_at` in `internal/postgres/scheduling/repo.go` on insert and on the booked update, and scan it back in the list query. `NULL` loads as nil. Keep the same column on the in-memory visit in `internal/scheduling/mem.go` so `Book` and `SaveBooked` round-trip it
- [X] T007 Set the agreement time from `s.clock.Now()` in `Book` in `internal/scheduling/service.go` before the repository write. Pass that clock into `Move` from `Reschedule` in `internal/scheduling/change.go`. Do not add `start_agreed_at` to the response struct in `internal/scheduling/httpapi/handlers.go`

**Checkpoint**: New and moved visits remember the agreement time. Existing rows stay `NULL`. Appointment JSON is unchanged.

---

## Phase 3: User Story 1 - Remind the client before the visit (Priority: P1) 🎯 MVP

**Goal**: A booked visit whose start was agreed in time emails the client once, one day before the start, and once, one hour before the start. Each email names the location, service, professional, start, and end.

**Independent Test**: With one booked visit agreed more than 24 hours ahead that stays booked, `DispatchReminders` at 24 hours before the start sends one day-before email, and at 60 minutes before the start sends one different hour-before email. A second dispatch sends nothing more.

### Tests for User Story 1

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T008 [P] [US1] Write failing table tests in `internal/scheduling/reminder_test.go` for the on-time contract in `specs/002-visit-reminders/contracts/reminders.md`. `day_before` is due at `starts_at - 24 hours` and open while `due <= now < starts_at - 1 hour`. `hour_before` is due at `starts_at - 1 hour` and open while `due <= now < starts_at`. On-time wording applies when `now <= due + 15 minutes`. Subjects are `Your visit is one day away` and `Your visit is one hour away`, and the first lines are `Your visit is one day away.` and `Your visit is one hour away.` The body then has `Location:`, `Service:`, `Professional:`, `Start:`, and `End:` as RFC3339 in the location zone. It has no price, phone, or second client. A zone name that cannot be loaded uses UTC. Nothing is produced while `now` is before the due time. At exactly 24 hours remaining, the day-before message is due. At exactly 60 minutes remaining, only the hour-before message is due
- [X] T009 [P] [US1] Write a failing dispatch test in `internal/scheduling/dispatch_test.go` with a fake sender and `NewMemRepository`. A visit agreed more than 24 hours ahead, still `booked`, produces one `day_before` send at its due time and one `hour_before` send at 60 minutes before the start. Each `Mail.To` is the client email. A second `DispatchReminders` does not call the sender. Two visits produce separate messages. The appointment status, start, professional, and location are unchanged. `RunReminders` is not used; the test calls `DispatchReminders`
- [X] T010 [P] [US1] Write a failing `postgres` build-tag test in `internal/postgres/scheduling/repo_test.go` that skips when `SEVE_DATABASE_URL` is unset. One locked delivery writes one `outbound_mail` row with `sent_at` set and one `visit_reminder` row with `kind` `day_before`, `outcome` `sent`, and that `mail_id`. A second call adds no row and does not send. A visit with `start_agreed_at` `NULL` and an open window is eligible. The appointment row is unchanged by the send

### Implementation for User Story 1

- [X] T011 [US1] Implement the window and on-time message functions in `internal/scheduling/reminder.go`. Declare `Sender` as `Send(ctx context.Context, mail Mail) error` in that file. `internal/scheduling` must not import `internal/notification`
- [X] T012 [US1] Add `DueCandidates(ctx, now, limit int)` and `DeliverReminder(ctx, id, kind, now, decide func(Record) (Decision, error))` to `Repository` in `internal/scheduling/service.go`, and implement them for the happy path on `MemRepository` in `internal/scheduling/mem.go`. `DispatchReminders` in `internal/scheduling/dispatch.go` reads at most 200 `(appointment, kind)` pairs ordered by `starts_at`, then calls `DeliverReminder` for each. The decide callback composes from the locked record and the scheduling clock. `RunReminders` ticks once a second, uses that clock, and does not start a second call until the current one returns. Add the sender argument to `NewService` and update the constructors in `internal/scheduling/service_test.go`, `internal/scheduling/agreement_test.go`, `internal/scheduling/httpapi/handlers_test.go`, and `internal/scheduling/httpapi/fixture_test.go`
- [X] T013 [US1] Implement `DueCandidates` and `DeliverReminder` in `internal/postgres/scheduling/repo.go`. `DeliverReminder` is one transaction: `SELECT ... FOR UPDATE`, reload the client email and current location and professional names, call `decide`, and on send insert `outbound_mail` with `created_at` and `sent_at` both set to the dispatch clock plus a `visit_reminder` row. Do not change `postgres.InsertMail` for booking mail, which must keep `sent_at` empty. A unique-key conflict writes nothing and does not send. Leave `Pending` in `internal/postgres/notification/store.go` as `WHERE sent_at IS NULL`
- [X] T014 [US1] Adapt `notification.Sender` to `scheduling.Sender` in `cmd/seve/reminder_sender.go` and start `RunReminders` from `cmd/seve/main.go` beside the mail poller. `cmd/seve/main.go` must not contain the window rule

**Checkpoint**: User Story 1 is testable with a fake sender. A visit that stays booked and was agreed in time gets the two on-time emails once each.

---

## Phase 4: User Story 2 - Keep the reminder aligned with the visit (Priority: P1)

**Goal**: A reminder is sent only for the start the client is still booked to attend. Cancelling, moving, agreeing too late, or a closed account leaves that reminder unsent. A reminder already sent is not sent again.

**Independent Test**: Cancel a booked visit that still has an unsent reminder and confirm it is not sent. Move a second visit to a new start and confirm a reminder is sent only for the new start, and only when that reminder's due time had not already passed when the new start was agreed.

### Tests for User Story 2

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T015 [P] [US2] Extend `internal/scheduling/reminder_test.go` so a non-null agreement time after a reminder's due time makes that kind ineligible, and `start_agreed_at <= due` or a nil agreement time stays eligible. A start agreed with less than 60 minutes remaining qualifies for neither kind. Eligibility does not read the cancellation notice, the minimum booking notice, location state, professional state, or time blocks
- [X] T016 [P] [US2] Extend `internal/scheduling/dispatch_test.go` for a closed account and an empty client email: outcome `skipped`, the sender is not called, and the visit is unchanged. A cancel or a new start before dispatch sends nothing for the old start. A move to a start with exactly 24 hours remaining makes `day_before` due for the new start. After `day_before` was sent, a move to a start 3 hours ahead sends only `hour_before` for the new start. Returning to a start that already has a `sent` row does not send again. A professional or location change that keeps the start uses the name on the locked record and does not create another reminder
- [X] T017 [P] [US2] Extend `internal/postgres/scheduling/repo_test.go` so a visit cancelled or moved before `DeliverReminder` writes no reminder mail for the old start. A `skipped` row has empty `mail_id` and no `outbound_mail` row. The appointment columns, including `start_agreed_at` on a same-start professional change, stay as they were

### Implementation for User Story 2

- [X] T018 [US2] Teach the decision in `internal/scheduling/reminder.go` the agreement rule from `specs/002-visit-reminders/data-model.md`: `NULL` makes every still-open reminder eligible, and a non-null value is eligible only when `start_agreed_at <= due`. Return skip when `ClientClosed` is true or the client email is empty
- [X] T019 [US2] Make `DeliverReminder` in `internal/postgres/scheduling/repo.go` and `internal/scheduling/mem.go` insert `outcome` `skipped` with empty `mail_id` and no mail when the decision skips, insert nothing when the locked visit is not `booked` for that start or the window is closed, and compose `sent` mail from the location name, professional name, and client email loaded under the lock. `DispatchReminders` in `internal/scheduling/dispatch.go` must not read notices, blocks, location state, or professional state

**Checkpoint**: User Stories 1 and 2 both hold. A moved, cancelled, late-agreed, or closed-account visit does not receive a stale reminder.

---

## Phase 5: User Story 3 - Send a late reminder while it can still help (Priority: P2)

**Goal**: A reminder missed at its due time is still sent until it expires. The wording does not claim a lead time that has passed. A failed send is tried again inside the window, and only once it succeeds.

**Independent Test**: Miss the day-before send, advance to two hours before the start, and confirm one late day-before email. Advance a second visit to 30 minutes before the start with the day-before still unsent and confirm only the hour-before email.

### Tests for User Story 3

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T020 [P] [US3] Extend `internal/scheduling/reminder_test.go` for late copy in `specs/002-visit-reminders/contracts/reminders.md`. More than 15 minutes after the day-before due time, and still before `starts_at - 1 hour`, the subject is `Your visit is coming up` and the first line is `Your visit is coming up.` More than 15 minutes after the hour-before due time, and still before `starts_at`, the subject is `Your visit is coming up soon` and the first line is `Your visit is coming up soon.` Neither subject nor body contains `one day away` or `one hour away`. Exactly 15 minutes after due stays on time. `day_before` expires once `now >= starts_at - 1 hour`. `hour_before` expires once `now >= starts_at`
- [X] T021 [P] [US3] Extend `internal/scheduling/dispatch_test.go` so a sender error leaves no `visit_reminder` row and the next `DispatchReminders` inside the window sends once. A day-before missed at its due time is still sent two hours before the start with the late subject. At 30 minutes before the start, a never-sent day-before is not sent and the hour-before is sent. At the start instant, nothing is sent

### Implementation for User Story 3

- [X] T022 [US3] Add the late subjects and first lines to `internal/scheduling/reminder.go` using the bounds from T020. Keep the shared `Location:`, `Service:`, `Professional:`, `Start:`, and `End:` lines
- [X] T023 [US3] Roll back `DeliverReminder` in `internal/postgres/scheduling/repo.go` and `internal/scheduling/mem.go` when `Sender.Send` returns an error, so no `visit_reminder` or `outbound_mail` row remains. `DueCandidates` uses the half-open windows from `specs/002-visit-reminders/data-model.md` and does not return a pair at or after its expiry

**Checkpoint**: All three stories work. A delayed reminder still arrives once, with honest wording, or not at all after it expires.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Check the whole feature against the quickstart without changing the public API

- [X] T024 Run `gofmt` on `cmd/seve/`, `internal/scheduling/`, and `internal/postgres/scheduling/`, then run `go vet ./...` from the repository root
- [X] T025 Run `go test ./...` and, when `SEVE_DATABASE_URL` is set, `go test -tags postgres ./internal/postgres/scheduling/ -count=1`, and compare the results with `specs/002-visit-reminders/quickstart.md`
- [X] T026 [P] Read `internal/postgres/notification/store.go` and `specs/001-service-booking/contracts/openapi.yaml` and confirm the poller still selects only empty `sent_at` and the OpenAPI document has no reminder route

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies
- **Foundational (Phase 2)**: Depends on Setup and blocks every user story
- **User Stories (Phase 3+)**: Depend on Foundational
- **Polish (Phase 6)**: Depends on the user stories being complete

### User Story Dependencies

- **User Story 1 (P1)**: Starts after Foundational. It does not need User Story 2 or 3
- **User Story 2 (P1)**: Starts after User Story 1. It extends `internal/scheduling/reminder.go`, `internal/scheduling/dispatch.go`, and `internal/postgres/scheduling/repo.go`
- **User Story 3 (P2)**: Starts after User Story 1. It extends those same files, so run it after User Story 2 rather than beside it

### Within Each User Story

- Tests are written and fail before implementation
- Message rules land before the repository transaction that calls them
- The in-memory repository lands before the postgres adapter
- `cmd/seve` is wired after `RunReminders` exists

### Parallel Opportunities

- T002 and T003 can run together
- T004 and T005 can run together after those tests exist
- T008, T009, and T010 can run together
- T015, T016, and T017 can run together
- T020 and T021 can run together
- T026 can run beside T024

---

## Parallel Example: User Story 1

```bash
# Tests first, in parallel:
Task: "Write failing table tests in internal/scheduling/reminder_test.go"
Task: "Write a failing dispatch test in internal/scheduling/dispatch_test.go"
Task: "Write a failing postgres test in internal/postgres/scheduling/repo_test.go"

# Then implementation, in order:
Task: "Implement window and on-time messages in internal/scheduling/reminder.go"
Task: "Implement DispatchReminders in internal/scheduling/dispatch.go"
Task: "Implement DeliverReminder in internal/postgres/scheduling/repo.go"
Task: "Start RunReminders from cmd/seve/main.go"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational
3. Complete Phase 3: User Story 1
4. **STOP and VALIDATE**: `go test ./internal/scheduling/ -count=1` shows the two on-time emails, once each

### Incremental Delivery

1. Setup and Foundational make the agreement time available and keep it off the JSON API
2. User Story 1 sends the two on-time reminders for a visit that stays booked
3. User Story 2 stops a reminder when the visit is cancelled, moved, agreed too late, or has no reachable client
4. User Story 3 sends a late reminder until it expires and retries one failed send
5. Polish runs the quickstart commands

### Parallel Team Strategy

After Foundational, one developer owns User Story 1. User Story 2 and User Story 3 wait, because they edit the same reminder and repository files.

---

## Notes

- [P] tasks use different files and do not wait on each other
- The MVP demo is User Story 1. User Story 2 is also P1 and should land before a release, because it is what keeps a cancelled or moved visit from being reminded
- Commit after each task or logical group
- `kind` is only `day_before` or `hour_before`. `outcome` is only `sent` or `skipped`
- A reminder must not update `status`, `starts_at`, `ends_at`, `location_id`, `professional_id`, `time_zone`, or `start_agreed_at`
