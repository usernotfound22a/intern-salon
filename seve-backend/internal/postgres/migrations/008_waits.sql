CREATE TABLE waits (
    id uuid PRIMARY KEY,
    client_account_id uuid NOT NULL,
    business_id uuid NOT NULL,
    location_id uuid NOT NULL,
    professional_id uuid,
    starts_at timestamptz NOT NULL,
    service_key text NOT NULL,
    status text NOT NULL,
    opening_mail_id uuid REFERENCES outbound_mail (id),
    created_at timestamptz NOT NULL,
    CHECK (status IN ('active', 'left', 'booked', 'expired', 'closed'))
);

CREATE UNIQUE INDEX waits_one_active_request
    ON waits (client_account_id, location_id, starts_at, service_key, professional_id)
    NULLS NOT DISTINCT
    WHERE status = 'active';

CREATE INDEX waits_business_status_start
    ON waits (business_id, status, starts_at);

CREATE TABLE wait_services (
    wait_id uuid NOT NULL REFERENCES waits (id),
    position integer NOT NULL,
    service_id uuid NOT NULL,
    PRIMARY KEY (wait_id, position),
    CHECK (position BETWEEN 1 AND 10)
);
