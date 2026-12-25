-- +goose Up
-- Message-ID dari setiap email yang sudah diserahkan ke server surat.
CREATE TABLE sent_emails (
    message_id text PRIMARY KEY,
    sent_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sent_emails_sent_at_idx ON sent_emails (sent_at);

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
DROP TABLE sent_emails;
