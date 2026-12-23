CREATE TABLE appointment_lines (
    appointment_id uuid NOT NULL REFERENCES appointments (id),
    position smallint NOT NULL,
    service_id uuid NOT NULL,
    service_name text NOT NULL,
    duration_minutes integer NOT NULL,
    price_minor bigint NOT NULL,
    PRIMARY KEY (appointment_id, position),
    CONSTRAINT appointment_lines_position_range CHECK (position BETWEEN 1 AND 10),
    CONSTRAINT appointment_lines_name_present CHECK (service_name <> ''),
    CONSTRAINT appointment_lines_duration_range CHECK (duration_minutes BETWEEN 5 AND 480),
    CONSTRAINT appointment_lines_price_nonnegative CHECK (price_minor >= 0)
);

INSERT INTO appointment_lines (appointment_id, position, service_id, service_name, duration_minutes, price_minor)
SELECT id, 1, service_id, service_name, duration_minutes, price_minor
FROM appointments;

ALTER TABLE appointments
    DROP COLUMN service_id,
    DROP COLUMN service_name,
    DROP COLUMN duration_minutes,
    DROP COLUMN price_minor;
