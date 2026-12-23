CREATE TABLE time_blocks (
    id uuid PRIMARY KEY,
    business_id uuid NOT NULL,
    kind text NOT NULL,
    professional_id uuid,
    location_id uuid,
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL,
    CHECK (kind IN ('professional', 'location')),
    CHECK (starts_at < ends_at),
    CHECK (
        (kind = 'professional' AND professional_id IS NOT NULL AND location_id IS NULL)
        OR (kind = 'location' AND location_id IS NOT NULL AND professional_id IS NULL)
    )
);
