# Data Model: Visit Reminders

Reminders add two stored facts to the booking model in [../001-service-booking/data-model.md](../001-service-booking/data-model.md): when the visit's current start was agreed, and the one decision made for each reminder. Identifiers are UUIDs. Instants are `timestamptz`.

## Appointment agreement time

Column added to `appointments`:

| Field | Rules |
| --- | --- |
| start_agreed_at | Nullable `timestamptz`. `NULL` only for rows already stored when this column is added. New bookings write the dispatch clock. A move writes the clock only when the absolute start instant changes. The same start instant keeps the previous value, including when the professional or the location changes. |

`NULL` makes every still-open reminder eligible. A non-null value makes a reminder eligible only when `start_agreed_at <= due`.

The column is not part of the appointment JSON.

The existing status transitions are unchanged. A reminder does not update `status`, `starts_at`, `ends_at`, `location_id`, `professional_id`, `time_zone`, or `start_agreed_at`.

## Visit reminder

One decision for one visit, one absolute start, and one kind.

| Field | Rules |
| --- | --- |
| id | Required, immutable |
| appointment_id | Required. References `appointments.id`. The visit is not deleted by this feature |
| starts_at | Required. The absolute start this decision belongs to, copied when the decision is written. It is not updated when the visit later moves |
| kind | Required. `day_before` or `hour_before` |
| outcome | Required. `sent` or `skipped` |
| mail_id | Required when `outcome` is `sent`. Empty when `outcome` is `skipped`. References `outbound_mail.id` |
| created_at | Required |

Unique on `(appointment_id, starts_at, kind)`.

A second insert for that key does not write another row and does not send another email.

### When a row is written

A row is written only inside the transaction that has locked that appointment and rechecked the rules below.

- `sent`: the client email was accepted by SMTP in that same transaction. `outbound_mail.sent_at` is the same clock time. The poller does not send that row.
- `skipped`: the account is closed, or the address loaded for the client is empty. No `outbound_mail` row is written. The visit columns stay as they were.

No row is written when the reminder is not yet due, is expired, the visit is not `booked`, the start no longer matches, the agreement time is after the due time, or SMTP does not accept the message. A failed send is tried again on a later tick while the window remains open.

### Windows

Both windows use elapsed time from `appointments.starts_at`.

| Kind | Due | Open while | Expires |
| --- | --- | --- | --- |
| `day_before` | `starts_at - 24 hours` | `due <= now < starts_at - 1 hour` | once `now >= starts_at - 1 hour` |
| `hour_before` | `starts_at - 1 hour` | `due <= now < starts_at` | once `now >= starts_at` |

On-time wording is required when `now <= due + 15 minutes`. Later wording is required when `now > due + 15 minutes` and the window is still open.

Eligibility in addition to the window:

- `appointments.status` is `booked`.
- `start_agreed_at` is `NULL`, or `start_agreed_at <= due`.
- No `visit_reminder` row exists for this appointment, this `starts_at`, and this kind.

Paused locations, retired locations, time blocks, deactivated professionals, the minimum booking notice, and the cancellation notice do not remove eligibility.

### Candidate read

The runner reads at most 200 `(appointment, kind)` pairs per call, soonest `starts_at` first. A pair is included when that kind's window is open, the agreement rule passes, and no decision row exists for that appointment, start, and kind. The read does not lock. `DeliverReminder` locks that one appointment and rechecks that kind before it writes.

## Outbound mail

Reminder mail uses the existing `outbound_mail` columns. For outcome `sent`:

| Field | Rules |
| --- | --- |
| to_address | The client account email loaded under the appointment lock. Never the business contact email. Never the professional email |
| subject, body | The message in [contracts/reminders.md](contracts/reminders.md) for this kind and this lateness |
| created_at | The dispatch clock |
| sent_at | The same clock. Set in the insert. The poller selects rows whose `sent_at` is empty, so it leaves this row alone |

Booking, move, cancellation, and password-reset mail keep an empty `sent_at` until the poller delivers them.

## Relationships

- One appointment has many reminder decisions, at most one per start instant and kind.
- A `sent` reminder has one outbound mail row.
- A `skipped` reminder has none.
- Location name and professional name are read from the current location and professional rows at send time. The service name and the time zone are the copies stored on the appointment.
