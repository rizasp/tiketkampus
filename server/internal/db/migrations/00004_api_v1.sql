-- +goose Up
-- Versi baris untuk ETag dan If-Match (Subbab 10.6). Setiap
-- perubahan acara menaikkan version sebanyak satu.
ALTER TABLE events ADD COLUMN version integer NOT NULL DEFAULT 1;

-- Paging keyset mengurutkan acara menurut (starts_at, id); indeks
-- dua kolom ini menggantikan indeks starts_at dari migrasi 00002.
CREATE INDEX events_starts_at_id_idx ON events (starts_at, id);
DROP INDEX events_starts_at_idx;

-- Idempotency-Key untuk POST /api/v1/orders. Kunci hanya unik per
-- pengguna; request_hash mendeteksi kunci yang dipakai ulang untuk
-- isi request yang berbeda.
ALTER TABLE orders
    ADD COLUMN idempotency_key text
        CHECK (length(idempotency_key) BETWEEN 1 AND 255),
    ADD COLUMN request_hash bytea,
    ADD CONSTRAINT orders_idempotency_key_unique
        UNIQUE (user_id, idempotency_key);

-- +goose Down
ALTER TABLE orders DROP CONSTRAINT orders_idempotency_key_unique,
    DROP COLUMN request_hash, DROP COLUMN idempotency_key;
CREATE INDEX events_starts_at_idx ON events (starts_at);
DROP INDEX events_starts_at_id_idx;
ALTER TABLE events DROP COLUMN version;
