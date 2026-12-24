-- +goose Up
-- Posisi trace request yang melahirkan pesan ini (traceparent W3C), agar
-- pekerjaan worker tersambung ke kliknya (Subbab 22.7).
ALTER TABLE outbox ADD COLUMN trace text;

-- +goose Down
ALTER TABLE outbox DROP COLUMN trace;
