-- +goose Up
-- Setiap pemindaian yang diterima di pintu, termasuk yang ternyata
-- kembar: dua pintu tanpa sinyal tidak dapat saling mencegah, tetapi
-- jejaknya harus ada (Subbab 26.7). ID-nya dibuat ponsel petugas, jadi
-- kiriman yang diulang tidak tercatat dua kali.
CREATE TABLE check_ins (
    id         uuid PRIMARY KEY,
    seq        bigint GENERATED ALWAYS AS IDENTITY, -- urutan tiba
    ticket_id  bigint NOT NULL REFERENCES tickets ON DELETE CASCADE,
    gate       text NOT NULL,          -- nama pintu dari petugas
    user_id    bigint REFERENCES users ON DELETE SET NULL,
    scanned_at timestamptz NOT NULL    -- menurut jam ponsel
);
CREATE INDEX check_ins_ticket ON check_ins (ticket_id, seq);

-- +goose Down
DROP TABLE check_ins;
