ALTER TABLE appointments ADD COLUMN start_agreed_at timestamptz;

CREATE TABLE visit_reminder (
    id uuid PRIMARY KEY,
    appointment_id uuid NOT NULL REFERENCES appointments (id),
    starts_at timestamptz NOT NULL,
    kind text NOT NULL,
    outcome text NOT NULL,
    mail_id uuid REFERENCES outbound_mail (id),
    created_at timestamptz NOT NULL,
    CHECK (kind IN ('day_before', 'hour_before')),
    CHECK (outcome IN ('sent', 'skipped')),
    CHECK (
        (outcome = 'sent' AND mail_id IS NOT NULL)
        OR (outcome = 'skipped' AND mail_id IS NULL)
    ),
    UNIQUE (appointment_id, starts_at, kind)
);
