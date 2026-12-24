-- +goose Up
-- Satu baris untuk setiap izin yang pernah diberikan: untuk apa, dengan
-- pemberitahuan versi mana, kapan, dan kapan ditarik (Subbab 20.3).
CREATE TABLE consents (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose      text NOT NULL CHECK (purpose IN ('newsletter')),
    notice       text NOT NULL,          -- versi halaman /privasi
    granted_at   timestamptz NOT NULL DEFAULT now(),
    withdrawn_at timestamptz
);
CREATE UNIQUE INDEX consents_active_idx
    ON consents (user_id, purpose) WHERE withdrawn_at IS NULL;

-- Nomor akun yang sudah dihapus. Cadangan basis data yang dipulihkan
-- masih memuatnya, jadi penghapusannya harus diulang (docs/insiden.md).
CREATE TABLE erasures (
    user_id   bigint PRIMARY KEY,        -- sengaja tanpa REFERENCES
    erased_at timestamptz NOT NULL DEFAULT now()
);

-- Pesanan boleh kehilangan pembelinya tanpa kehilangan angkanya.
ALTER TABLE orders ALTER COLUMN user_id DROP NOT NULL,
    DROP CONSTRAINT orders_user_id_fkey,
    ADD CONSTRAINT orders_user_id_fkey FOREIGN KEY (user_id)
        REFERENCES users (id) ON DELETE SET NULL;

-- Biaya asisten hari ini tetap terhitung setelah penanyanya pergi.
ALTER TABLE assistant_answers ALTER COLUMN user_id DROP NOT NULL,
    DROP CONSTRAINT assistant_answers_user_id_fkey,
    ADD CONSTRAINT assistant_answers_user_id_fkey FOREIGN KEY (user_id)
        REFERENCES users (id) ON DELETE SET NULL;

ALTER TABLE order_requests DROP CONSTRAINT order_requests_user_id_fkey,
    ADD CONSTRAINT order_requests_user_id_fkey FOREIGN KEY (user_id)
        REFERENCES users (id) ON DELETE CASCADE;

-- +goose Down
ALTER TABLE order_requests DROP CONSTRAINT order_requests_user_id_fkey,
    ADD CONSTRAINT order_requests_user_id_fkey FOREIGN KEY (user_id)
        REFERENCES users (id);
DELETE FROM assistant_answers WHERE user_id IS NULL;
ALTER TABLE assistant_answers ALTER COLUMN user_id SET NOT NULL,
    DROP CONSTRAINT assistant_answers_user_id_fkey,
    ADD CONSTRAINT assistant_answers_user_id_fkey FOREIGN KEY (user_id)
        REFERENCES users (id) ON DELETE CASCADE;
-- orders.user_id tetap boleh NULL: pembelinya tidak dapat dikembalikan.
DROP TABLE erasures;
DROP TABLE consents;
