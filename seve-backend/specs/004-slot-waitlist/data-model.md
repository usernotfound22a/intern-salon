# Data Model: Slot Waitlist

A wait is a notification request. It is not a visit and it does not occupy a professional. Appointment columns, appointment lines, reminder rows, and the booked-range exclusion constraint stay as described in [../003-appointment-line-items/data-model.md](../003-appointment-line-items/data-model.md).

Identifiers are UUIDs. Instants are `timestamptz`. Service order is a child table.

## Wait

One client's ask to be emailed if one start becomes bookable. The table is `waits`.

| Field | Rules |
| --- | --- |
| id | Required. Primary key. A new id is issued for a new ask. Asking again while the same request is `active` returns the existing id |
| client_account_id | Required. The signed-in client. No other account can be named |
| business_id | Required. The business that owns the location. Release scans active waits for this business |
| location_id | Required. The location the client tried to book |
| professional_id | Empty when any qualifying professional is acceptable. Otherwise the professional the client named. Empty and a named id are different requests |
| starts_at | Required. The start instant, normalized to the location's time zone the same way a booking start is normalized |
| service_key | Required. The ordered service ids, canonical UUID text, joined by commas. Not returned in JSON. It exists so the active request can be unique |
| status | Required. `active`, `left`, `booked`, `expired`, or `closed` |
| opening_mail_id | Empty, or the `outbound_mail` row queued for the current opening. Empty means the next qualifying release may queue a new email |
| created_at | Required. The clock time the row was inserted |

Unique among `active` rows: `client_account_id`, `location_id`, `starts_at`, `service_key`, `professional_id`, with empty `professional_id` counting as one value. PostgreSQL 16 `NULLS NOT DISTINCT` is the constraint. A `left`, `booked`, `expired`, or `closed` row does not occupy that key.

An index on `(business_id, status, starts_at)` supports the release scan. There is no foreign key to catalog tables and no foreign key that would delete a wait when an account is closed. `opening_mail_id` references `outbound_mail(id)`.

A client has at most 10 rows in `active`. The count and the insert happen in one transaction after the client's active rows are locked.

### Status

```text
active -> left      the client leaves
active -> booked    the client confirms that same request
active -> expired   the start is inside the minimum booking notice, or in the past
active -> closed    the account is closed, or the account has already been closed when a release runs
```

There is no transition back to `active`. A later ask inserts a new row.

`booked` means the saved visit matched the wait. It does not mean the wait reserved the visit. The appointment row is the visit.

A matching confirmation has the same client, location, ordered service ids, and start instant. A named wait also requires that professional. An any-professional wait matches whichever qualifying professional was assigned.

## Wait service

One selected menu service, in the order the client sent. The table is `wait_services`.

| Field | Rules |
| --- | --- |
| wait_id | Required. References `waits.id` |
| position | Required integer, 1 through 10. Together with `wait_id` it is the primary key. Positions are contiguous from 1 |
| service_id | Required. Not a foreign key. Withdrawing the menu service does not delete the row |

The same `service_id` may occupy more than one position. Names, durations, and prices are not stored. Readers load the current menu row. A wait has at least 1 and at most 10 services. `service_key` is written in the same insert as these rows and must list the same ids in the same order.

## What "bookable" uses

A wait is bookable when a new confirmation of its location, ordered services, start, and professional choice would succeed under the current booking rules:

- The business is accepting bookings, the location is `active`, and every selected service is `active`.
- The whole current duration fits the location's hours and the professional's hours at that location.
- The start is on the 15-minute grid, inside the 90-day horizon, and outside the minimum booking notice.
- The range does not overlap a booked visit or a block for that professional, and does not overlap a closure of that location.
- A named professional is `active`, assigned to the location, performs every distinct selected service, and is free for the whole range.
- An any-professional wait is bookable when at least one such professional is free for the whole range.

The duration, price, and name used for that decision are the current menu values. The range is half-open. Elapsed minutes are the same `start` plus duration sum used for a visit. A withdrawn service, a paused or retired location, a professional who no longer performs a selected service, or a block that still covers the start leaves the wait `active` and sends nothing.

The release comparison is that predicate on the booked visits and blocks immediately before the appointment write, then the same predicate after the write. An opening email is queued only for the false-to-true change.

## Release and booking effects

These effects are applied in the same transaction as the appointment change, after that change and before commit. Candidate waits are locked with `FOR UPDATE`. A wait that is no longer `active` when its effect is written is skipped, including its email.

| Change | Wait effect |
| --- | --- |
| Cancel, any successful kind | Queue one opening email for each other client's wait that becomes bookable. Skip the client who cancelled. Expire waits inside the notice. Close waits whose account is already closed. Clear `opening_mail_id` when a wait stays active and is not bookable |
| Successful move | Same as cancel for the previous range and the new range. The client who moved is not emailed. A wait that the destination visit now matches is marked `booked` |
| Successful new visit | Never queue an opening email. Mark a matching wait `booked`. Clear `opening_mail_id` on a wait that was bookable before the insert and is not bookable after it |
| Refused cancel or refused move | No wait write and no mail |
| Complete, no-show, block create, block delete | No wait write and no opening mail |

The actor skip does not set `opening_mail_id`. A later release by someone else can still be the first email.

Queueing an email sets `opening_mail_id` to that mail row. A later release that still finds the request bookable sends nothing. A release that finds it unbookable clears `opening_mail_id` and sends nothing. The next false-to-true release may queue one new email.

The opening mail uses the account email joined at send time. A blank email or a closed account queues nothing and the wait is marked `closed`.

## Account closure

`EndWaits` sets every `active` wait for that client to `closed`. It inserts no mail. It is a separate commit after the account row is closed. The release rule above is the guard when that update has not happened yet.

## Expiry

A start is expired when the booking notice rule would reject it: `starts_at` is before the clock plus the business's current minimum notice. Listing the caller's waits performs that update for the rows it is about to hide, then returns only `active` rows. Release performs it for the business it is scanning. No other job writes `expired`.

## Relationships

- One wait has one to ten wait services, ordered by `position`.
- A wait remembers menu services by id. Display name, duration, and price come from the menu at read time and at send time.
- A wait does not reference an appointment. A later visit does not store a wait id.
- One opening email references one `outbound_mail` row through `opening_mail_id`.
- Appointment overlap remains a property of booked appointments only.

## Read shape

`GET /v1/waits` returns the caller's `active` waits after expiry is applied, ordered by `starts_at`. Each item includes the current location name, the current service name, duration, and price in order, the start and the derived end in the location's current time zone, the named professional's current name when the wait has one, and `reserved: false`.

A zone name that cannot be loaded uses UTC for those two timestamps, the same fallback the booking email uses.

The schedule, appointment reads, and client history do not join `waits`.
