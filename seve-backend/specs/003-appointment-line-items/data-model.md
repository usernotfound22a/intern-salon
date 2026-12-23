# Data Model: Appointment Line Items

Line items extend the appointment in [../001-service-booking/data-model.md](../001-service-booking/data-model.md). Reminder decisions and `start_agreed_at` stay as described in [../002-visit-reminders/data-model.md](../002-visit-reminders/data-model.md). Identifiers are UUIDs. Money is an integer minor amount of zero or more. Instants are `timestamptz`.

## Appointment

The visit remains one row. These columns stay: `id`, `business_id`, `location_id`, `professional_id`, `client_account_id`, `currency`, `starts_at`, `ends_at`, `time_zone`, `status`, `start_agreed_at`.

These columns are removed after each existing row has been copied into one line: `service_id`, `service_name`, `duration_minutes`, `price_minor`.

`ends_at` is the start plus the sum of the line durations, in elapsed minutes. The range stays half-open. The exclusion constraint on overlapping booked ranges for one professional stays on this table and is not changed.

Status transitions are unchanged:

```text
booked
  -> cancelled_on_time
  -> late_cancellation
  -> cancelled_by_business
  -> completed
  -> no_show
```

A move may change `location_id`, `professional_id`, `starts_at`, `ends_at`, `time_zone`, and `start_agreed_at`. It does not change currency, client, status, or lines. `ends_at` on a move uses the durations already stored on the lines. `start_agreed_at` still changes only when the absolute start instant changes.

There is still one status for the visit. Completing a visit or marking it as a no-show does not write the lines.

## Appointment line

One copied service on one visit. The table is `appointment_lines`.

| Field | Rules |
| --- | --- |
| appointment_id | Required. References `appointments.id`. Together with `position` it is the primary key |
| position | Required integer, 1 through 10. Positions on one visit are contiguous from 1. Lower position runs first |
| service_id | Required. The menu service the client selected. Not a foreign key. Withdrawing the menu row does not remove the line |
| service_name | Required non-empty text. Copied at confirmation. A later rename of the menu service does not change it |
| duration_minutes | Required integer, 5 through 480. Copied at confirmation |
| price_minor | Required integer, zero or greater. Copied at confirmation. The visit currency on `appointments` applies to every line |

A visit has at least 1 and at most 10 lines. The same `service_id` may occupy more than one position. The duration and price of each position both count.

Lines are inserted in the same transaction as the new appointment and are not updated afterward. There is no client or owner operation that inserts, deletes, or reorders them later.

The total duration is the sum of `duration_minutes`. The total price is the sum of `price_minor`. Line instants are not columns. Position 1 starts at `appointments.starts_at`. Each later line starts when the previous line's duration ends. The last line ends at `appointments.ends_at`.

### Booking checks

All of the following happen before the insert, and the insert itself rechecks that the professional's booked range and blocked time are still free:

- The list has 1 to 10 services. The request shape is invalid when it does not.
- When the request includes `service_id`, that single id is the whole list.
- Each id resolves to a service of the location's business. The first missing id, or an id from another business, fails the booking.
- The business is accepting bookings, the location is `active`, and every selected service is `active`.
- The professional is `active`, assigned to the location, and performs every distinct selected service id. When the caller does not choose a professional, the eligible professional with the lowest id who is free for the whole range is stored.
- The summed duration fits the location's hours and that professional's hours at that location. The start keeps the existing notice, horizon, grid, block, and overlap rules.

A menu edit after the insert does not update any line.

### Move checks

The stored lines stay as they are. A new professional is saved only when that person is `active`, assigned to the destination location, and performs every distinct `service_id` on the lines. The current `active` or `withdrawn` state of those menu services is not read. The range uses the stored sum of durations and the existing free-time checks, ignoring this visit's current booked range.

## Relationships

- One appointment has one to ten lines, ordered by `position`.
- A line remembers one menu service by id and keeps the copied name, duration, and price.
- One professional and one location remain on the appointment, not on the line.
- Reminder rows still belong to the appointment and the absolute start. They do not belong to a line.
- Search and the public profile still read the menu. They do not read `appointment_lines`.

## Read shape

Every repository read that returns an appointment also returns its lines, ordered by `position`. A list of visits loads the lines in that same repository method. The reminder transaction loads the lines after it locks the appointment and before it composes the email. An appointment row without a line is a storage error.
