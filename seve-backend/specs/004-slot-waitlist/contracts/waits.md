# Contract: Slot Waitlist

Delta on the served document [../../001-service-booking/contracts/openapi.yaml](../../001-service-booking/contracts/openapi.yaml). Paths are under `/v1/` because the mux is already versioned. Error JSON remains `{ "code", "message" }`.

`POST /v1/appointments` and `POST /v1/appointments/{appointmentID}/reschedule` keep their paths, success codes, and request bodies. `409` `time_taken` is still the whole error object. The message on both routes becomes `That time was just taken. Choose another, or ask to be notified if it frees up.` That response saves no wait. The signed-in person may then call `POST /v1/waits` with the same location, services, professional choice, and start. An owner receives the same message and can ask only for their own account, not for the visit's client.

## POST /v1/waits

Accepts the offer. The caller is the signed-in client. There is no `client_id`. An owner cannot create a wait for another account. Calling this route as the owner creates a wait only for the owner's own account.

Request body, same service parsing as `POST /v1/appointments`:

| Field | Rule |
| --- | --- |
| location_id | Required UUID |
| service_id | Optional UUID. When present, it is the one service and `service_ids` is not read |
| service_ids | Ordered UUIDs, used only when `service_id` is absent. Length 1 through 10. The same id may repeat |
| professional_id | Optional UUID. Omit it to wait for any qualifying professional |
| start | Required RFC3339 start |

A missing field, a non-UUID, an empty `service_ids` when `service_id` is absent, or more than 10 services is `400` `invalid_body`. Nothing is saved.

### Success

`201` when a new `active` wait is inserted. `200` when that same client, location, ordered services, start, and professional choice is already `active`. Both bodies are:

```json
{
  "wait": {
    "id": "00000000-0000-4000-8000-000000000010",
    "location_id": "00000000-0000-4000-8000-000000000001",
    "location_name": "Main",
    "service_ids": ["00000000-0000-4000-8000-000000000002"],
    "services": [
      {
        "position": 1,
        "service_id": "00000000-0000-4000-8000-000000000002",
        "service_name": "Haircut",
        "duration_minutes": 45,
        "price_minor": 2500
      }
    ],
    "professional_id": "00000000-0000-4000-8000-000000000003",
    "professional_name": "Sam",
    "any_professional": false,
    "start": "2026-11-23T10:00:00+05:45",
    "end": "2026-11-23T10:45:00+05:45",
    "reserved": false
  }
}
```

`services` follows the requested order. `service_name`, `duration_minutes`, and `price_minor` are the current menu values. `end` is `start` plus those durations in elapsed minutes, formatted in the location's current time zone. `reserved` is always `false`.

When `any_professional` is `true`, `professional_id` and `professional_name` are omitted. `service_ids` is the same ordered list as `services`.

Neither success creates an appointment or changes one.

### Failure

The appointment routes are not called. No visit is written.

| Condition | Status | code |
| --- | --- | --- |
| Not signed in | 401 | unauthenticated |
| Unknown location, or a service id that is missing or belongs to another business | 404 | not_found |
| Business or location not accepting bookings, or a selected service withdrawn | 409 | not_bookable |
| The start fails hours, grid, horizon, notice, staffing, or a block, and no other client's visit is what makes it fail | 409 | professional_unavailable |
| The only booked visit occupying the request belongs to the caller | 409 | already_booked |
| The request is bookable now | 409 | time_open |
| The caller already has 10 active waits | 409 | wait_limit |

Messages:

| code | message |
| --- | --- |
| already_booked | That time is on a visit you already have. |
| time_open | That time is open. Confirm it to keep it. |
| wait_limit | You already have 10 waits. |

`not_bookable`, `professional_unavailable`, `not_found`, `invalid_body`, and `unauthenticated` keep the messages already used on booking.

A failure saves nothing. A `wait_limit` failure leaves the existing 10 waits unchanged.

## GET /v1/waits

The signed-in client's `active` waits, after any of those starts that are inside the minimum notice or in the past are marked `expired`.

`200`:

```json
{ "waits": [] }
```

Each element has the `POST` wait shape. Order is by `start` ascending. At most 10 elements are `active` for one client. Another client's waits are not included. A business owner or a professional does not see waits here unless they are the waiting client.

`401` `unauthenticated` when the caller is not signed in.

## DELETE /v1/waits/{waitID}

Leaves that active wait. The caller must be the waiting client.

`204` with an empty body. A later cancel or move does not email that wait.

`404` `not_found` when the id is unknown, the wait belongs to someone else, or it is not `active`. No visit changes.

`401` `unauthenticated` when the caller is not signed in.

## Opening email

Queued in the same transaction as the cancel or successful move that makes the request bookable. The existing poller delivers `outbound_mail`. This feature adds no mail route.

- **To**: the waiting client's account email at that moment
- **Subject**: `A time you asked for is open`
- **Not sent to**: the business, the professional, the client who cancelled or moved, or a closed account

Body, in this order:

```text
A time you asked for is open. It is not reserved. Confirm it to keep it.
Location: {current location name}
Service: {current service name}
Duration: {current duration minutes} minutes
Price: {current price_minor} {business currency}
Professional: {current professional name}
Start: {start RFC3339}
End: {end RFC3339}
```

One `Service` / `Duration` / `Price` group per selected service, in wait order. `{price_minor}` is the integer minor unit, with no decimal conversion and no thousands separator. The currency is the business currency.

When the client did not name a professional, the professional line is exactly:

```text
Professional: A professional who performs every selected service
```

That line does not contain a person's name.

`Start` and `End` use the location's current time zone. A zone that cannot be loaded uses UTC. `End` is the start plus the current duration sum.

The body does not contain another client's name, a phone number, or `Changed:`.

One queued row covers that opening. A later release that still finds the request bookable does not queue a second row. After the request has been unbookable again, the next cancel or move that makes it bookable may queue one new row. If the queued row has not been accepted by SMTP, the existing poller retries that same row.

These subjects stay unchanged and are not reused for an opening: `Visit booked`, `Visit moved`, `Visit cancelled`.

## Routes this feature does not change

Appointment create and reschedule keep their paths, request bodies, and success codes. Their `time_taken` code stays `time_taken`; only that message changes, which is not a new JSON field. Cancel, complete, no-show, schedule, client history, availability, and time blocks keep their paths, success codes, and bodies. A wait does not appear on `GET /v1/schedule`. Cancel and move still free the previous booked range when they succeed, including when nobody is waiting and when several clients are waiting. A refused cancel or move still changes nothing.
