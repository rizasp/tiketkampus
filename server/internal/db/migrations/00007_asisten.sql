-- +goose Up
CREATE EXTENSION IF NOT EXISTS vector WITH SCHEMA public;

-- Tanya-jawab yang ditulis panitia untuk acaranya. Tampil di halaman
-- acara, dan menjadi sumber jawaban asisten.
CREATE TABLE event_info (
    event_id bigint NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    position integer NOT NULL,
    question text NOT NULL CHECK (question <> ''),
    answer   text NOT NULL CHECK (answer <> ''),
    PRIMARY KEY (event_id, position)
);

-- Indeks pencarian: turunan dari events dan event_info, boleh dihapus
-- dan dihitung ulang kapan saja dengan "tiketkampus indeks".
CREATE TABLE event_passages (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    event_id  bigint NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    title     text NOT NULL,
    body      text NOT NULL,
    model     text NOT NULL,             -- pembuat embedding
    embedding public.vector(768) NOT NULL
);
CREATE INDEX event_passages_event_id_idx ON event_passages (event_id);
CREATE INDEX event_passages_embedding_idx ON event_passages
    USING hnsw (embedding public.vector_cosine_ops);

-- Satu baris per pertanyaan, disimpan 30 hari (docs/asisten.md).
CREATE TABLE assistant_answers (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id uuid NOT NULL,
    user_id         bigint NOT NULL REFERENCES users (id)
                    ON DELETE CASCADE,
    question        text NOT NULL,
    answer          text NOT NULL DEFAULT '',
    status          text NOT NULL DEFAULT 'writing'
                    CHECK (status IN ('writing', 'done', 'cut',
                                      'stopped', 'failed')),
    model           text NOT NULL,
    prompt          integer NOT NULL,    -- versi prompt sistem
    input_tokens    integer NOT NULL DEFAULT 0,
    output_tokens   integer NOT NULL DEFAULT 0,
    cost            bigint NOT NULL,     -- nanodolar
    rating          smallint CHECK (rating IN (-1, 1)),
    created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX assistant_answers_user_idx
    ON assistant_answers (user_id, created_at);
CREATE INDEX assistant_answers_conversation_idx
    ON assistant_answers (conversation_id, created_at);
CREATE INDEX assistant_answers_created_at_idx
    ON assistant_answers (created_at);

-- Acara yang sudah ada juga perlu masuk indeks.
INSERT INTO outbox (key, body)
    SELECT 'event.changed', jsonb_build_object('event_id', id)
    FROM events;

-- +goose Down
DROP TABLE assistant_answers;
DROP TABLE event_passages;
DROP TABLE event_info;
