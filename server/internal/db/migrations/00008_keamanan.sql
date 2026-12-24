-- +goose Up
-- Browser yang pernah berhasil masuk (Subbab 19.7). Seperti sesi, hanya
-- hash tokennya yang disimpan.
CREATE TABLE devices (
    device_hash bytea PRIMARY KEY,
    user_id     bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at  timestamptz NOT NULL
);
CREATE INDEX devices_user_id_idx ON devices (user_id);

-- +goose Down
DROP TABLE devices;
