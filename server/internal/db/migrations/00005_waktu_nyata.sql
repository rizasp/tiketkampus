-- +goose Up
-- Setiap perubahan sisa kuota dikabarkan ke semua salinan server.
-- NOTIFY baru terkirim setelah transaksinya berhasil (commit).
-- +goose StatementBegin
CREATE FUNCTION notify_ticket_stock() RETURNS trigger AS $$
BEGIN
    PERFORM pg_notify('ticket_stock', NEW.event_id::text);
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER ticket_types_notify
    AFTER UPDATE OF sold, quota ON ticket_types
    FOR EACH ROW
    WHEN (OLD.quota - OLD.sold IS DISTINCT FROM NEW.quota - NEW.sold)
    EXECUTE FUNCTION notify_ticket_stock();

-- Satu baris per browser yang mengizinkan pengingat (Web Push).
CREATE TABLE push_subscriptions (
    endpoint   text PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    p256dh     text NOT NULL,
    auth       text NOT NULL,
    lang       text NOT NULL CHECK (lang IN ('id', 'en')),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX push_subscriptions_user_id_idx
    ON push_subscriptions (user_id);

-- Pengingat yang sudah diambil untuk dikirim: paling banyak satu per
-- pengguna per acara, berapa pun salinan server yang berjalan.
CREATE TABLE reminders (
    user_id    bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    event_id   bigint NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    claimed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, event_id)
);

-- +goose Down
DROP TABLE reminders;
DROP TABLE push_subscriptions;
DROP TRIGGER ticket_types_notify ON ticket_types;
DROP FUNCTION notify_ticket_stock();
