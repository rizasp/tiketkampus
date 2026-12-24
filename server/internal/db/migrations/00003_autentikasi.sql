-- +goose Up
-- NULL untuk pembeli tamu dari Bab 8 yang belum pernah mendaftar.
ALTER TABLE users ADD COLUMN password_hash text;

-- Token sesi tidak disimpan apa adanya, hanya SHA-256-nya: bocornya
-- isi tabel ini tidak memberi penyerang token yang dapat dipakai.
CREATE TABLE sessions (
    token_hash   bytea PRIMARY KEY,
    user_id      bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL
);
CREATE INDEX sessions_user_id_idx ON sessions (user_id);
CREATE INDEX sessions_expires_at_idx ON sessions (expires_at);

-- Kunci objek poster di object storage, mis. events/2/poster-XXXX.png
ALTER TABLE events ADD COLUMN poster_key text;

-- +goose Down
ALTER TABLE events DROP COLUMN poster_key;
DROP TABLE sessions;
ALTER TABLE users DROP COLUMN password_hash;
