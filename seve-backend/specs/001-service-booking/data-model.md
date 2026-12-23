# Data Model: Service Booking

Identifiers are UUIDs. Money is `price_minor` (integer, zero or greater) plus a three-letter currency code. Instants are `timestamptz`. Local hours use a weekday name and `HH:MM` on a 15-minute grid. Weekday names are `monday` through `sunday`.

## Account

A person who can sign in.

| Field | Rules |
| --- | --- |
| id | Required, immutable |
| name | Required while the account is open. Cleared on closure |
| email | Required, unique, stored lowercase. Replaced by a unique tombstone on closure |
| password_hash | bcrypt, never returned. The accepted password is 8 to 72 bytes |
| phone | Optional. Cleared on closure |
| closed_at | Empty while the account can sign in |

**Relationships**: An open account may own one business. An account may match zero or one professional per business by email. An account may have many sessions and many appointments as the client.

**Closure**: Set `closed_at`, delete sessions, tombstone the email, clear name and phone. Visits that point at the account stay.

## Session

| Field | Rules |
| --- | --- |
| id | Required |
| account_id | Required |
| token_hash | Hash of the bearer token. The raw token is returned once |
| expires_at | Default 14 days from issue |
| created_at | Required |

Sign-out deletes the row. An expired or missing token is unauthenticated.

## Password reset

| Field | Rules |
| --- | --- |
| token_hash | Required |
| account_id | Required, account must be open |
| expires_at | One hour from issue |
| used_at | Empty until the new password is saved |

A second successful confirm with the same token fails. Requesting a reset does not reveal whether the email exists.

## Business

| Field | Rules |
| --- | --- |
| id | Required, immutable |
| owner_account_id | Required, unique. One business per account |
| name | Required |
| description | Optional |
| contact_email | Required |
| currency | Required ISO 4217 code, immutable |
| cancellation_notice_minutes | Default 1440. Zero or greater, at most 43200 |
| minimum_notice_minutes | Default 15. Zero or greater, at most 10080 |
| accepting | Default true. False withholds every location from new bookings and does not change location state. A location paused on its own stays paused after the business resumes |

## Location

| Field | Rules |
| --- | --- |
| id | Required |
| business_id | Required |
| name | Required, unique within the business |
| address | Required |
| city | Required |
| time_zone | Required IANA name |
| phone | Required |
| state | `active`, `paused`, or `retired` |

**Hours**: At most one row per location and weekday. `opens` is before `closes`. A missing weekday is closed. A business with no `active` location accepts no new bookings.

**Retire**: State becomes `retired`. Existing visits remain. Search, profile, and new bookings exclude it.

## Service

One menu row for the business.

| Field | Rules |
| --- | --- |
| id | Required |
| business_id | Required |
| name | Required |
| description | Optional |
| duration_minutes | Integer from 5 through 480 |
| price_minor | Integer, zero or greater, in the business currency |
| state | `active` or `withdrawn` |

Withdrawn services are not offered for new bookings. Appointment rows keep the name, duration, and price copied at confirmation.

## Professional

| Field | Rules |
| --- | --- |
| id | Required |
| business_id | Required |
| name | Required |
| email | Optional, unique within the business when present, stored lowercase |
| state | `active` or `inactive` |

**Services**: Rows linking the professional to services of the same business.

**Assignments**: Rows linking the professional to locations of the same business. Each assignment has its own weekly hours, one range per weekday. The professional is offered only at assigned locations, and only during those hours.

Deactivating the professional, or removing an assignment, leaves future visits in place and stops new bookings of that person at the affected location. Sign-in works when an open account uses the same email. Until then the owner manages the schedule.

## Time block

A period beyond weekly hours when new bookings are withheld. Existing visits stay.

| Field | Rules |
| --- | --- |
| id | Required |
| business_id | Required |
| kind | `professional` or `location` |
| professional_id | Required when kind is `professional`, otherwise empty |
| location_id | Required when kind is `location`, otherwise empty |
| starts_at, ends_at | `starts_at` before `ends_at` |

A professional block withholds that person at every location. A location block withholds only that location. Overlapping blocks combine.

## Appointment

| Field | Rules |
| --- | --- |
| id | Required |
| business_id, location_id, professional_id | Required, and they must belong together at confirmation |
| client_account_id | Required |
| service_name, duration_minutes, price_minor, currency | Copied at confirmation. Later menu edits do not change them |
| starts_at, ends_at | Absolute instants. `ends_at` is `starts_at` plus the copied duration. Half-open: end equal to closing is valid |
| time_zone | Location IANA zone at confirmation |
| status | See transitions |

While status is `booked`, no two rows for the same professional may have overlapping `[starts_at, ends_at)` ranges, at any location. The confirm, reschedule, and reassign writes check this and insert or update in one transaction. The database exclusion constraint is the backstop.

A visit is offered only when all of the following hold:

- The business is accepting and the location is `active`.
- The service is `active` and the professional is `active`, assigned to that location, and performs that service.
- The whole visit sits inside the location's hours and that professional's hours at that location.
- The start is at least the minimum notice ahead, at most 90 days ahead, and on a 15-minute step from the later of the two opening times.
- The range does not overlap a booked visit or a block for that professional, and does not overlap a block for that location.

When the client omits the professional and more than one professional qualifies, the appointment is assigned to the lowest professional id.

### Status transitions

```text
booked
  -> cancelled_on_time       client cancels at or before the notice cutoff
  -> late_cancellation       client cancels after the cutoff and before the start
  -> cancelled_by_business   owner cancels before the start
  -> completed               owner or assigned professional, at or after the start
  -> no_show                 owner or assigned professional, at or after the start
```

`cancelled_on_time`, `late_cancellation`, `cancelled_by_business`, `completed`, and `no_show` do not change again. Completion and no-show before the start are refused. A client reschedule stays at the same location and is refused after the cutoff. An owner may move a booked visit to another time, to another eligible professional at that location, or to another active location where that professional is assigned and free.

## Client record

Not a stored aggregate. It is the distinct set of `client_account_id` values that have an appointment at one business, joined to the account. A closed account contributes the visits and no name, email, or phone. An account with no visit at this business is absent, including when they have visits elsewhere.

## Outbound mail

| Field | Rules |
| --- | --- |
| id | Required |
| to_address, subject, body | Required |
| created_at | Required |
| sent_at | Empty until the poller delivers the message |

Written in the same transaction as the appointment change or the password-reset token. The poller sends and sets `sent_at`.

## Bookable location

A location appears in search and has a public profile only when it is `active`, its business is accepting, and at least one `active` service has an `active` professional assigned there whose hours can contain that service on some open day. Paused, retired, and not-yet-bookable locations are omitted.
