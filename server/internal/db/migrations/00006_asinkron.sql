-- +goose Up
-- Pesanan pending memegang kursi hanya sampai batas waktunya.
ALTER TABLE orders
    ADD COLUMN expires_at timestamptz NOT NULL
        DEFAULT now() + interval '30 minutes',
    ADD COLUMN extensions integer NOT NULL DEFAULT 0
        CHECK (extensions BETWEEN 0 AND 10);
CREATE INDEX orders_expires_at_idx ON orders (expires_at)
    WHERE status = 'pending';

-- Mulai sekarang e-tiket terbit setelah lunas, bukan saat dipesan.
DELETE FROM tickets USING orders
    WHERE orders.id = tickets.order_id AND orders.status = 'pending';

-- Satu baris per kabar pembayaran; id berasal dari gerbang pembayaran.
CREATE TABLE payments (
    id          text PRIMARY KEY,
    order_id    bigint NOT NULL REFERENCES orders (id),
    amount      integer NOT NULL CHECK (amount > 0),
    status      text NOT NULL CHECK (status IN ('accepted', 'refund')),
    received_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX payments_order_id_idx ON payments (order_id);

-- Pesan yang menunggu diserahkan ke broker (Subbab 15.7).
CREATE TABLE outbox (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    message_id uuid NOT NULL DEFAULT gen_random_uuid(),
    key        text NOT NULL,
    body       jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    sent_at    timestamptz
);
CREATE INDEX outbox_unsent_idx ON outbox (id) WHERE sent_at IS NULL;
CREATE INDEX outbox_sent_at_idx ON outbox (sent_at);

-- Email yang sudah diserahkan ke server surat (Subbab 15.6).
CREATE TABLE sent_emails (
    message_id text PRIMARY KEY,
    sent_at    timestamptz NOT NULL DEFAULT now()
);

-- Penjualan yang diantrekan: setiap baris satu orang di antrean.
ALTER TABLE ticket_types ADD COLUMN queued boolean NOT NULL DEFAULT false;
CREATE TABLE order_requests (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    seq             bigint GENERATED ALWAYS AS IDENTITY,
    user_id         bigint NOT NULL REFERENCES users (id),
    ticket_type_id  bigint NOT NULL REFERENCES ticket_types (id),
    quantity        integer NOT NULL,
    idempotency_key text NOT NULL,
    state           text NOT NULL DEFAULT 'queued'
                    CHECK (state IN ('queued', 'succeeded', 'failed')),
    problem         text NOT NULL DEFAULT '',
    order_id        bigint REFERENCES orders (id),
    created_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, idempotency_key)
);
CREATE INDEX order_requests_waiting_idx
    ON order_requests (ticket_type_id, seq) WHERE state = 'queued';

-- +goose Down
DROP TABLE order_requests;
ALTER TABLE ticket_types DROP COLUMN queued;
DROP TABLE sent_emails;
DROP TABLE outbox;
DROP TABLE payments;
DROP INDEX orders_expires_at_idx;
ALTER TABLE orders DROP COLUMN extensions, DROP COLUMN expires_at;
