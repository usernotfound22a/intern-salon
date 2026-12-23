CREATE TABLE businesses (
    id uuid PRIMARY KEY,
    owner_account_id uuid NOT NULL UNIQUE,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    contact_email text NOT NULL,
    currency text NOT NULL,
    accepting boolean NOT NULL DEFAULT true,
    cancellation_notice_minutes integer NOT NULL,
    minimum_notice_minutes integer NOT NULL
);

CREATE TABLE locations (
    id uuid PRIMARY KEY,
    business_id uuid NOT NULL REFERENCES businesses (id),
    name text NOT NULL,
    address text NOT NULL,
    city text NOT NULL,
    time_zone text NOT NULL,
    phone text NOT NULL,
    state text NOT NULL
);

CREATE UNIQUE INDEX locations_business_name_lower ON locations (business_id, lower(name));

CREATE TABLE location_hours (
    location_id uuid NOT NULL REFERENCES locations (id),
    weekday text NOT NULL,
    opens text NOT NULL,
    closes text NOT NULL,
    PRIMARY KEY (location_id, weekday)
);

CREATE TABLE services (
    id uuid PRIMARY KEY,
    business_id uuid NOT NULL REFERENCES businesses (id),
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    duration_minutes integer NOT NULL,
    price_minor bigint NOT NULL,
    currency text NOT NULL,
    state text NOT NULL
);

CREATE TABLE professionals (
    id uuid PRIMARY KEY,
    business_id uuid NOT NULL REFERENCES businesses (id),
    name text NOT NULL,
    email text,
    state text NOT NULL
);

CREATE UNIQUE INDEX professionals_business_email ON professionals (business_id, email) WHERE email IS NOT NULL AND email <> '';

CREATE TABLE professional_services (
    professional_id uuid NOT NULL REFERENCES professionals (id),
    service_id uuid NOT NULL REFERENCES services (id),
    PRIMARY KEY (professional_id, service_id)
);

CREATE TABLE professional_assignments (
    professional_id uuid NOT NULL REFERENCES professionals (id),
    location_id uuid NOT NULL REFERENCES locations (id),
    PRIMARY KEY (professional_id, location_id)
);

CREATE TABLE assignment_hours (
    professional_id uuid NOT NULL,
    location_id uuid NOT NULL,
    weekday text NOT NULL,
    opens text NOT NULL,
    closes text NOT NULL,
    PRIMARY KEY (professional_id, location_id, weekday),
    FOREIGN KEY (professional_id, location_id) REFERENCES professional_assignments (professional_id, location_id)
);
