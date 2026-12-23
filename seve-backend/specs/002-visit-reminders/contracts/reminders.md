# Contract: Visit Reminder Email

This feature adds no HTTP route, status code, or JSON field. The appointment responses defined in [../../001-service-booking/contracts/openapi.yaml](../../001-service-booking/contracts/openapi.yaml) stay as they are. `start_agreed_at` is stored and is not returned.

The client-visible behavior is one email per reminder. The recipient is the email on the client's account at send time.

## Shared body

After the first line, every reminder body uses these lines, in this order, with the same labels as the booking email:

```text
Location: {location name}
Service: {service name}
Professional: {professional name}
Start: {start}
End: {end}
```

`{start}` and `{end}` are RFC3339 in the visit's location time zone. The service name is the name copied onto the visit. The location name and the professional name are the current names when the message is sent. The body contains no other client, no price, and no phone number.

A zone name that cannot be loaded uses UTC for those two timestamps, the same fallback the booking email uses.

## Day-before, on time

Used when the send clock is at or before 15 minutes after `starts_at - 24 hours`.

- **Subject**: `Your visit is one day away`
- **First line**: `Your visit is one day away.`

## Hour-before, on time

Used when the send clock is at or before 15 minutes after `starts_at - 1 hour`.

- **Subject**: `Your visit is one hour away`
- **First line**: `Your visit is one hour away.`

## Day-before, late

Used when the send clock is more than 15 minutes after the day-before due time and still before `starts_at - 1 hour`.

- **Subject**: `Your visit is coming up`
- **First line**: `Your visit is coming up.`

The subject and body do not contain `one day away` or `one hour away`.

## Hour-before, late

Used when the send clock is more than 15 minutes after the hour-before due time and still before `starts_at`.

- **Subject**: `Your visit is coming up soon`
- **First line**: `Your visit is coming up soon.`

The subject and body do not contain `one day away` or `one hour away`.

## Messages this contract does not replace

These subjects stay the ones already sent when the visit changes:

- `Visit booked`
- `Visit moved`
- `Visit cancelled`

A reminder is an additional email. A skipped reminder sends nothing.
