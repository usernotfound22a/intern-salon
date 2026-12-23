CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE TABLE appointments (
    id uuid PRIMARY KEY,
    business_id uuid NOT NULL,
    location_id uuid NOT NULL,
    professional_id uuid NOT NULL,
    client_account_id uuid NOT NULL,
    service_id uuid NOT NULL,
    service_name text NOT NULL,
    duration_minutes integer NOT NULL,
    price_minor bigint NOT NULL,
    currency text NOT NULL,
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL,
    time_zone text NOT NULL,
    status text NOT NULL,
    CONSTRAINT appointments_booked_no_overlap EXCLUDE USING gist (
        professional_id WITH =,
        tstzrange(starts_at, ends_at, '[)') WITH &&
    ) WHERE (status = 'booked')
);
