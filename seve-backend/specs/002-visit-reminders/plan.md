# Implementation Plan: Visit Reminders

**Branch**: `002-visit-reminders` | **Date**: 2026-11-21 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/002-visit-reminders/spec.md`

**Note**: This template is filled in by the `/speckit-plan` command; its definition describes the execution workflow.

## Summary

A booked visit already has a start, and the client already receives email when that visit is booked, moved, or cancelled. This feature adds two more emails: one 24 elapsed hours before the start, and one 60 elapsed minutes before the start. Scheduling decides which visits qualify. The existing SMTP sender delivers the reminder while the appointment row is locked, and the same transaction records the message in `outbound_mail` with `sent_at` set. The mail poller continues to send booking, move, cancellation, and password-reset mail.

## Technical Context

**Language/Version**: Go 1.27 (module path `seve`)

**Primary Dependencies**: No new module requirements. SMTP stays `net/smtp` inside `internal/notification`. PostgreSQL stays `github.com/jackc/pgx/v5` v5.12.0 inside `internal/postgres`.

**Storage**: PostgreSQL 16 or newer. Migration `internal/postgres/migrations/006_reminders.sql` adds `appointments.start_agreed_at` and `visit_reminder`.

**Testing**: `go test` with table-driven tests and handwritten fakes. The sender is a fake. Database tests use the `postgres` build tag and skip when `SEVE_DATABASE_URL` is unset. No new HTTP routes, so no new API status tests.

**Target Platform**: The existing one-process server. The frontend is unchanged.

**Project Type**: Web service. This feature adds background delivery, not a new request path.

**Performance Goals**: When SMTP accepts the message, a due reminder for a day of 200 booked visits is handed off within 15 minutes of its due time. One dispatch reads at most 200 candidate pairs of visit and kind, soonest start first.

**Constraints**: No new environment variable. No new `/v1/` route and no new JSON field. `start_agreed_at` stays out of appointment responses. Scheduling does not import `internal/notification`, `net/http`, or pgx. The reminder clock is the injected scheduling clock. `gofmt` and `go vet` pass. Default tests need no database and no network.

**Scale/Scope**: Two fixed leads, 24 hours and 60 minutes, plus a 15-minute on-time wording bound. One email to the client for each lead and start. Day view volume remains 200 visits. Owners and professionals do not receive a reminder email.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Gate | Result |
| --- | --- |
| I. Modular monolith. One process. Feature roots do not import transport or storage. | Pass. One `cmd/seve` process. Reminders stay in `internal/scheduling`. |
| II. HTTP JSON contract first. Method, path, status, and bodies exist before implementation. | Pass. No client-callable behavior is added. The client-visible contract is [contracts/reminders.md](contracts/reminders.md). The booking OpenAPI document is unchanged. |
| III. Tests before merge. Table tests for domain rules. No live network required for the default run. | Pass. Window, wording, skip, and one-send rules are table tests with a fake sender. The database test is behind the `postgres` tag. |
| IV. Frameworks behind interfaces. `context.Context` on I/O. Wrapped errors. No panics to the client. | Pass. Scheduling declares the sender it calls. `cmd/seve` passes the existing SMTP sender. pgx stays in `internal/postgres`. |
| V. Observable, compatible APIs. Request ID, structured log, health, `/v1/` prefix. No silent breaking change. | Pass. Existing routes, status codes, and JSON fields stay. Health still does not call the database. |
| VI. One composition root and the named feature packages. | Pass. No capability package is added. `cmd/seve` only constructs the runner and starts it. |
| Storage, config, clock, and error encoder live where the constitution places them. | Pass. The new SQL is in `internal/postgres/scheduling`. No new configuration. The scheduling clock decides due times. |
| One store method for a check-then-write. | Pass. Each reminder locks the appointment, rechecks the rules, sends, and writes the mail and decision rows in one repository method. |
| Handlers only translate. Cross-feature calls use an interface declared by the caller. | Pass. Handlers do not grow a route. The sender interface is declared in `internal/scheduling`. |

### Post-design re-check

The email contract, data model, and package boundaries were compared with the gates above. No gate failed. The design does not add a service, a public JSON field, or a second mail table. The poller remains the sender for mail queued by a user action. Complexity tracking stays empty.

## Project Structure

### Documentation (this feature)

```text
specs/002-visit-reminders/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   └── reminders.md
└── tasks.md             # /speckit-tasks, not this command
```

### Source Code (repository root)

```text
cmd/seve/                              # start the reminder runner beside the mail poller
internal/scheduling/                   # windows, wording, DispatchReminders, agreement time on book and move
internal/scheduling/httpapi/           # unchanged routes; response must omit start_agreed_at
internal/notification/                 # existing SMTP sender and poller, unchanged selection of unsent mail
internal/postgres/migrations/006_reminders.sql
internal/postgres/scheduling/          # start_agreed_at, candidate read, DeliverReminder
```

**Structure Decision**: This feature stays inside the booking module. Scheduling owns the use case and the sender interface. The postgres adapter owns the transaction. `cmd/seve` adapts the notification sender and starts `RunReminders`. The public contract is the email document, not a new OpenAPI path.

## Complexity Tracking

No constitution violations require justification.

## Implementation notes for the task phase

- Add `006_reminders.sql` with `appointments.start_agreed_at timestamptz NULL` and `visit_reminder` as specified in [data-model.md](data-model.md). Unique key is `(appointment_id, starts_at, kind)`. `kind` is `day_before` or `hour_before`. `outcome` is `sent` or `skipped`. `mail_id` is required for `sent` and empty for `skipped`.
- `Appointment` remembers the agreement time. `Book` sets it to the scheduling clock. `Move` sets it to the clock only when the new absolute start differs. The repository writes that value on insert and on a booked update. The HTTP body builder does not gain a field.
- Pure functions in `internal/scheduling` decide the open window, eligibility, and the subject and body from [contracts/reminders.md](contracts/reminders.md). Due offsets are `24 * time.Hour` and `time.Hour`. The on-time bound is `15 * time.Minute`. Location and professional names come from the locked record. The service name and zone come from the appointment. Timestamp lines match the booking email, including the UTC fallback when the zone name cannot be loaded.
- `DispatchReminders(ctx)` reads at most 200 `(appointment, kind)` candidates ordered by `starts_at`. For each, `DeliverReminder` is one transaction: `SELECT ... FOR UPDATE`, reload the client address and names, call the domain decision for that kind, and either roll back, insert a `skipped` row, or send and insert `outbound_mail` plus a `sent` row. The appointment update statement is not part of this method.
- The sender call sits inside that transaction, in a callback supplied by the service, so a cancel or move that already committed is visible and a send that commits has already been accepted by SMTP. SMTP failure rolls the decision back. A unique-key conflict sends nothing.
- `RunReminders` ticks once a second, uses the scheduling clock for decisions, and waits for the current dispatch to finish before the next. Tests call `DispatchReminders` directly.
- `cmd/seve` starts the runner with `go` the same way it starts the poller. It does not contain the window rule.
- Candidate SQL and the locked recheck both require `status = 'booked'`, an open window, `start_agreed_at IS NULL OR start_agreed_at <= due`, and no decision row for that appointment, start, and kind. They do not read notices, blocks, location state, or professional state.
- A closed account or an empty client email inserts `skipped` and does not call the sender.
- Table tests cover both windows, both wording bands, the exact 15-minute and 60-minute boundaries, a legacy `NULL` agreement time, a return to a start that was already sent, a failed send followed by a success, and a closed account. The postgres test covers one sent row, no second row, and no reminder write when the visit was cancelled or moved first.
