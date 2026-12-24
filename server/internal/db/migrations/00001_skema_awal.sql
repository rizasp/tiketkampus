-- +goose Up
CREATE TABLE users (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email      text NOT NULL UNIQUE CHECK (email = lower(email)),
    name       text NOT NULL CHECK (name <> ''),
    role       text NOT NULL DEFAULT 'attendee'
               CHECK (role IN ('attendee', 'organizer', 'admin')),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE events (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    organizer_id bigint NOT NULL REFERENCES users (id),
    title        text NOT NULL CHECK (title <> ''),
    venue        text NOT NULL,
    starts_at    timestamptz NOT NULL,
    description  text NOT NULL DEFAULT '',
    category     text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE ticket_types (
    id       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    event_id bigint NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    name     text NOT NULL,
    price    integer NOT NULL CHECK (price >= 0),     -- rupiah
    quota    integer NOT NULL CHECK (quota > 0),
    sold     integer NOT NULL DEFAULT 0,
    CHECK (sold BETWEEN 0 AND quota),
    UNIQUE (event_id, name)
);

CREATE TABLE orders (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id        bigint NOT NULL REFERENCES users (id),
    ticket_type_id bigint NOT NULL REFERENCES ticket_types (id),
    quantity       integer NOT NULL CHECK (quantity BETWEEN 1 AND 4),
    unit_price     integer NOT NULL CHECK (unit_price >= 0),
    status         text NOT NULL DEFAULT 'pending'
                   CHECK (status IN ('pending', 'paid', 'cancelled',
                                     'expired')),
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE tickets (
    id       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id bigint NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    code     text NOT NULL UNIQUE
);

-- +goose Down
DROP TABLE tickets;
DROP TABLE orders;
DROP TABLE ticket_types;
DROP TABLE events;
DROP TABLE users;
