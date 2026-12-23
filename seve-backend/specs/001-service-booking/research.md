# Research: Service Booking

## Go 1.27

- **Decision**: Module `seve`, language version `1.27` (current stable release go1.27.4 as of 10 November 2026).
- **Rationale**: The product is one Go service. Go 1.27 is the supported stable line and includes `net/http` method patterns and `log/slog`, which the layout needs.
- **Alternatives considered**: Go 1.26 is still supported, but a new module should start on the current stable line. A second language for the API was rejected because the service is the frontend's integration surface.

## Standard-library HTTP router

- **Decision**: Route with `net/http.ServeMux`. `cmd/seve` owns the root mux. `internal/platform` mounts a mux at `/v1/` and passes that scoped mux to each feature `Register` function. Feature paths do not repeat `/v1`. `GET /health` stays on the root mux.
- **Rationale**: The frontend needs a versioned JSON HTTP API. The standard mux already matches method and path. Keeping the router in the standard library means feature roots do not import a third-party router.
- **Alternatives considered**: chi, gin, and echo add a framework dependency for patterns the standard mux already provides.

## PostgreSQL via pgx, hidden behind repositories

- **Decision**: PostgreSQL is the store. `github.com/jackc/pgx/v5` v5.12.0 is imported only from `internal/postgres/...`. Each feature declares the repository interface it calls. The pgx pool and `Pool.Begin` transactions stay inside those adapters. `github.com/jackc/pgx/v5/pgxpool` is the pool type.
- **Rationale**: Overlap checks and appointment writes must commit or roll back together. PostgreSQL exclusion constraints make the double-booking rule true even if two transactions race. pgx v5 is the maintained pure-Go driver and exposes `Begin` for that transaction.
- **Alternatives considered**: `database/sql` with `lib/pq` hides PostgreSQL range types that the exclusion constraint needs. SQLite cannot express the same exclusion constraint. A mock-generation library is not used; tests use handwritten fakes. SQL tests are behind a `postgres` build tag and skip when `SEVE_DATABASE_URL` is unset so `go test ./...` needs no database and no network.

## Opaque bearer sessions

- **Decision**: `POST /v1/sessions` returns an opaque token. The client sends `Authorization: Bearer`. The server stores only a hash of the token. Default lifetime is 14 days. Sign-out and account closure delete the session. Passwords are hashed with `golang.org/x/crypto/bcrypt` at cost 12. A password must be 8 to 72 bytes.
- **Rationale**: A separate frontend can call the API without sharing a cookie domain. Opaque server-side sessions can be revoked. bcrypt is a single, stable password API.
- **Alternatives considered**: JWT access tokens cannot be revoked on sign-out without a denylist, which is a session store anyway. Cookie sessions need CSRF protection for a browser app on another origin. argon2id is a reasonable hash, but it adds memory and iteration settings bcrypt does not need for this service.

## Mail outbox in the same transaction

- **Decision**: Password-reset and appointment messages are inserted into `outbound_mail` in the same database transaction as the account or appointment change. `cmd/seve` starts one in-process poller in `internal/notification` that sends those rows with `net/smtp` and marks them sent. Feature roots do not import the mail adapter. SMTP host, port, username, password, and from-address are required environment values.
- **Rationale**: The client must receive email after a booking change, and the booking must stay saved if delivery is slow. Writing the message in the same transaction as the visit means a crash cannot lose the email, and the booking transaction does not wait on SMTP.
- **Alternatives considered**: Sending mail inside the booking transaction holds the professional lock for a network call. Sending after commit and ignoring errors can lose the email. A separate mail service is a second deployable, which this product does not need.

## Time, slots, and overlap

- **Decision**: Each location stores an IANA time zone. Opening hours and professional hours are one local range per weekday, aligned to a 15-minute grid. Offered start times step every 15 minutes. The bookable horizon is 90 days from the location's current date. Appointment start and end are stored as `timestamptz` absolute instants, and the API returns them in the location's zone. A PostgreSQL exclusion constraint on the professional and the half-open time range applies while status is `booked`.
- **Rationale**: The spec keeps the clock time the client confirmed, allows different zones per location, and forbids two overlapping visits for one professional. Absolute instants make cross-location overlap true across zones and daylight-saving changes. A fixed grid keeps the availability response finite. Ending exactly at closing remains allowed because the range is half-open and the last start is the latest one whose duration ends at or before close.
- **Alternatives considered**: Storing local timestamps without a zone breaks overlap between locations. Offering every minute produces an unbounded list. A per-service grid is more flexible than this release needs.

## Money and identifiers

- **Decision**: Prices are non-negative integers in minor currency units plus an ISO 4217 code. The currency is chosen when the business is created and is rejected on later updates. Identifiers are UUID strings, generated through an injected generator in `internal/platform`. Typed IDs cross feature boundaries.
- **Rationale**: Integer minor units avoid binary floating point. Typed IDs stop a location id from being passed where an appointment id belongs.
- **Alternatives considered**: Decimal strings still need a scale. Bare strings for every id push mistakes into review instead of the compiler.

## Account closure

- **Decision**: Closing an account sets `closed_at`, deletes sessions, replaces the email with a unique non-routable tombstone, and clears the name and phone. Existing visits keep the closed account id and remain on the business schedule without contact details. The original email may be registered again as a new account with no link to the old visits.
- **Rationale**: The spec removes contact details and keeps the visit on the calendar. Freeing the email matches a person who registers again later. Old rows do not regain the old contact details.
- **Alternatives considered**: Keeping the email reserved forever blocks the person from returning. Deleting appointment rows destroys the business's day history.

## Frontend boundary

- **Decision**: This repository is the API only. The frontend is a separate client. Browser access from another origin is allowed through CORS origins in `SEVE_CORS_ORIGINS`. Responses are JSON objects, never storage rows. List routes that can grow (`appointments`, `clients`) accept `limit` (default 50, maximum 200). A schedule day returns that day's visits in one response.
- **Rationale**: The requested integration surface is REST. The success criterion of 200 visits in a day fits one schedule response. CORS is required for a frontend on another origin and is configuration, not a business rule.
- **Alternatives considered**: Serving HTML from this process mixes two products. GraphQL is a second public protocol. Offset pagination on a single day adds client complexity the day view does not need.

## What this release does not add

- **Decision**: No payment capture, map search, reviews, SMS, or a second deployable. No rate-limit framework in this release. Handlers still rely on database constraints and the session check.
- **Rationale**: Those items are outside the spec. Rate limiting can be added later at the platform edge without changing the JSON contracts.
- **Alternatives considered**: Adding payments or a gateway now would widen the first release past the booking loop.
