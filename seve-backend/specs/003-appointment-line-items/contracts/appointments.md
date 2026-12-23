# Contract: Appointment Line Items

This feature changes two existing `/v1/` operations and the appointment JSON they share with the schedule, the client list, and the visit emails. It adds no route and no error code. The served OpenAPI document remains [../../001-service-booking/contracts/openapi.yaml](../../001-service-booking/contracts/openapi.yaml). Implementation updates that document to match this contract in the same change as the API tests.

Paths, status codes, and the `{ "code", "message" }` error object stay as they are today. Authorization is unchanged: the client sees and changes only their visits, the owner sees the business, and a professional sees only their own visits.

## Compatibility

This stays on `/v1/`.

- A booking or availability request that includes `service_id` means that one service. `service_ids` is ignored on that request. Bodies and queries that are valid today remain valid and still book or search that one service.
- `service_ids` is read only when `service_id` is absent.
- Every appointment object gains `lines`. Existing fields stay. For a visit with one line, `service_name`, `duration_minutes`, and `price_minor` equal that line, which is their meaning today.
- For a visit with more than one line, `service_name` is the copied name of line 1, `duration_minutes` is the sum of the line durations, and `price_minor` is the sum of the line prices. `start` and `end` remain the visit start and the visit end.
- Reschedule, cancel, complete, and no-show request bodies are unchanged. A reschedule body that also contains `service_ids` or `service_id` still only moves the visit. The lines stay as stored.
- Search, the public profile, the menu, and professional routes are unchanged. They still list one service at a time and do not gain a package.

## Availability

`GET /v1/locations/{locationID}/availability`

### Query

| Parameter | Required | Rule |
| --- | --- | --- |
| `service_id` | no, when `service_ids` is present | One UUID. When present, it is the only selected service |
| `service_ids` | no, when `service_id` is present | Repeat the parameter once per service, in the order the client wants. Each value is one UUID. Used only when `service_id` is absent. Length 1 through 10. The same UUID may repeat |
| `date` | yes | Civil date in the location time zone, unchanged |
| `professional_id` | no | Unchanged. Omit to consider every assigned professional who performs every selected service |

When `service_id` is present, `service_ids` is not read. A `service_id` that is not a UUID is `400` with `code` `invalid_body`, as it is today. When `service_id` is absent, the request needs 1 to 10 `service_ids` values, each a UUID. An empty list, a longer list, or a value that is not a UUID is `400` with `code` `invalid_body`.

### Response `200`

The current availability object, plus `service_ids`.

| Field | Rule |
| --- | --- |
| `service_id` | Present. The first selected service. For a one-service request this is that service, as today |
| `service_ids` | The selected ids in order. Length 1 when `service_id` was sent |
| `slots[].start` | A start where the whole summed duration fits |
| `slots[].end` | That start plus the current sum of the selected services' durations |

Other slot fields are unchanged. The slot end uses the menu durations at request time. Confirmation copies the menu again and is the source of the saved line times.

### Errors

| Situation | Status | `code` |
| --- | --- | --- |
| Unknown location, or a selected service that is missing or belongs to another business | `404` | `not_found` |
| The business is not accepting bookings, the location is not `active`, or a selected service is withdrawn | `409` | `not_bookable` |
| `professional_id` is present and that professional does not perform every selected service | `409` | `professional_unavailable` |

Services are checked in list order. The first missing service is `404` before a later withdrawn service is considered. When `professional_id` is omitted and no assigned professional performs every selected service, the response is `200` and `slots` is empty.

## Create appointment

`POST /v1/appointments`

### Body

| Field | Required | Rule |
| --- | --- | --- |
| `location_id` | yes | Unchanged |
| `service_id` | no, when `service_ids` is present | One UUID. When present, the visit has that one service and `service_ids` is ignored |
| `service_ids` | no, when `service_id` is present | Ordered array of 1 to 10 UUIDs. Used only when `service_id` is absent. The same UUID may repeat |
| `professional_id` | no | Unchanged. Omit to assign the eligible professional with the lowest id |
| `start` | yes | Unchanged. One start for the whole visit |

```json
{
  "location_id": "00000000-0000-4000-8000-000000000001",
  "service_ids": [
    "00000000-0000-4000-8000-000000000002",
    "00000000-0000-4000-8000-000000000004"
  ],
  "professional_id": "00000000-0000-4000-8000-000000000003",
  "start": "2026-11-23T10:00:00+05:45"
}
```

A one-service client keeps sending `service_id` and omits `service_ids`.

When `service_id` is present, `service_ids` is not read, even if that array is empty, longer than 10, or not a list of UUIDs. A `service_id` that is not a UUID is `400` with `code` `invalid_body`. When `service_id` is absent, an empty `service_ids` array, a list longer than 10, or a value that is not a UUID is `400` with `code` `invalid_body`. No visit is written for a `400`.

### Response `201`

`{ "appointment": Appointment }`. The appointment includes `lines`.

Example for Haircut (45 minutes, 2500) followed by Color (90 minutes, 8000):

```json
{
  "appointment": {
    "service_name": "Haircut",
    "duration_minutes": 135,
    "price_minor": 10500,
    "currency": "USD",
    "start": "2026-11-23T10:00:00+05:45",
    "end": "2026-11-23T12:15:00+05:45",
    "lines": [
      {
        "position": 1,
        "service_id": "00000000-0000-4000-8000-000000000002",
        "service_name": "Haircut",
        "duration_minutes": 45,
        "price_minor": 2500,
        "start": "2026-11-23T10:00:00+05:45",
        "end": "2026-11-23T10:45:00+05:45"
      },
      {
        "position": 2,
        "service_id": "00000000-0000-4000-8000-000000000004",
        "service_name": "Color",
        "duration_minutes": 90,
        "price_minor": 8000,
        "start": "2026-11-23T10:45:00+05:45",
        "end": "2026-11-23T12:15:00+05:45"
      }
    ]
  }
}
```

The rest of the appointment object is unchanged, including `status` of `booked` and one `professional_id`.

### Errors

| Situation | Status | `code` |
| --- | --- | --- |
| The caller is not signed in | `401` | `unauthenticated` |
| Invalid list shape | `400` | `invalid_body` |
| Unknown location, or a selected service that is missing or belongs to another business | `404` | `not_found` |
| The business or location is not bookable, or a selected service is withdrawn | `409` | `not_bookable` |
| No qualifying professional is free for the whole range, or the chosen professional does not perform every selected service | `409` | `professional_unavailable` |
| The range overlaps a booked visit for that professional | `409` | `time_taken` |

A refused call leaves every stored visit unchanged. Two overlapping confirms still keep one visit through the existing exclusion constraint. The constraint uses the full `starts_at` to `ends_at` range.

## Appointment object

Added to every appointment JSON, including `GET /v1/appointments`, `GET /v1/appointments/{appointmentID}`, `GET /v1/schedule`, `GET /v1/clients/{accountID}`, reschedule, cancel, complete, and no-show.

`lines` is required. It is ordered by `position`. A visit booked before this feature has one line copied from the service it already stored.

| Field | Rule |
| --- | --- |
| `position` | Integer from 1, contiguous |
| `service_id` | Menu service selected at confirmation |
| `service_name` | Name copied at confirmation |
| `duration_minutes` | Duration copied at confirmation |
| `price_minor` | Price copied at confirmation |
| `start` | Derived. RFC3339 in the visit time zone |
| `end` | Derived. RFC3339 in the visit time zone. The last `end` equals the visit `end` |

Scalar `service_name`, `duration_minutes`, and `price_minor` follow the compatibility rules above. They are not a second editable snapshot.

Schedule responses still contain one visit object per appointment. They do not contain one visit object per line.

## Move, cancel, and status

Request paths and bodies are unchanged.

- A move returns the same lines, with the same copied names, durations, prices, and order. Derived line times follow the new visit start. The previous range is free.
- The owner can send a new `professional_id` only when that professional performs every stored `service_id`. A refusal is `409` `professional_unavailable` and the stored professional remains.
- A client sending `location_id` is still `409` `location_mismatch`.
- Cancel, complete, and no-show still apply to the whole visit. There is no line status.
- After the notice cutoff, a client move is still `409` `notice_passed`. A finished visit is still `409` `status_final`.

## Email

Booking, move, cancellation, and both reminders use the same service block. Subjects and the opening sentence stay the ones already defined for those messages.

After the location line, the body contains one line per visit line, in position order:

```text
Location: {location name}
Service: {copied name of line 1}
Service: {copied name of line 2}
Professional: {professional name}
Start: {visit start}
End: {visit end}
```

A one-line visit has exactly one `Service:` line. That line is the copied name, so a Haircut visit still contains `Service: Haircut`.

`Start` and `End` are the visit start and end, RFC3339 in the location time zone. A zone name that cannot be loaded uses UTC for the timestamps, including the derived times implied by the durations. The email does not list each line's clock times.

Move and cancellation keep the existing `Changed:` trailer when they have one. Reminders do not. Reminder lead times, skip rules, and the decision to send once per start and kind are unchanged. The service names in a reminder are the copied line names. The location and professional names are still the current names when the reminder is sent.
