-- +goose Up
-- Satu baris per kabar pembayaran; id berasal dari gerbang pembayaran.
-- Nomor pesanan hanya angka di sini: pesanannya milik layanan lain, jadi
-- tidak ada REFERENCES.
CREATE TABLE payments (
    id          text PRIMARY KEY,
    order_id    bigint NOT NULL,
    amount      integer NOT NULL CHECK (amount > 0),
    status      text NOT NULL DEFAULT 'received'
                CHECK (status IN ('received', 'accepted', 'refused',
                                  'refunded')),
    received_at timestamptz NOT NULL DEFAULT now(),
    asked_at    timestamptz NOT NULL DEFAULT now(),
    decided_at  timestamptz,
    refunded_at timestamptz
);
CREATE INDEX payments_undecided_idx ON payments (asked_at)
    WHERE status = 'received';

CREATE TABLE outbox (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    message_id uuid NOT NULL DEFAULT gen_random_uuid(),
    key        text NOT NULL,
    body       jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    sent_at    timestamptz,
    trace      text
);
CREATE INDEX outbox_unsent_idx ON outbox (id) WHERE sent_at IS NULL;
CREATE INDEX outbox_sent_at_idx ON outbox (sent_at);

-- +goose Down
DROP TABLE outbox;
DROP TABLE payments;
