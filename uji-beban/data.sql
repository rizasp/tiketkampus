-- Data untuk uji beban: dua tahun riwayat dan 10.000 pembeli. Jalankan
-- sesudah "tiketkampus seed", sebagai pemilik basis data. Lihat BACA.md.
DO $$ BEGIN
    IF EXISTS (SELECT FROM users WHERE email NOT LIKE '%.example') THEN
        RAISE EXCEPTION 'ada pengguna sungguhan di basis data ini';
    END IF;
END $$;

-- Kata sandinya sama dengan Rina: rina-suka-konser-kampus.
INSERT INTO users (email, name, password_hash)
    SELECT 'pembeli' || n || '@mhs.example', 'Pembeli ' || n,
        (SELECT password_hash FROM users WHERE email = 'rina@mhs.example')
    FROM generate_series(1, 10000) n;

INSERT INTO events (organizer_id, title, venue, starts_at, description,
        category)
    SELECT 1 + n % 2, 'Acara lama ' || n, 'Aula Timur',
        now() - n * interval '6 hours',
        repeat('Keterangan acara yang sudah lewat. ', 10), 'Seminar'
    FROM generate_series(1, 3000) n;
INSERT INTO ticket_types (event_id, name, price, quota, sold)
    SELECT id, 'Umum', 50000, 200, 100 FROM events
    WHERE title LIKE 'Acara lama %';

INSERT INTO orders (user_id, ticket_type_id, quantity, unit_price, status,
        created_at)
    SELECT 5 + n % 10000, t.id, 1, 50000, 'paid',
        now() - n * interval '200 seconds'
    FROM generate_series(1, 300000) n
    JOIN (SELECT id, row_number() OVER (ORDER BY id) AS r
        FROM ticket_types WHERE event_id > 7) t ON t.r = 1 + n % 3000;
INSERT INTO tickets (order_id, code)
    SELECT id, 'TK-LAMA' || id FROM orders WHERE status = 'paid';

-- Yang sudah masuk sebelum penjualan dibuka: tokennya "uji-<nomor>".
INSERT INTO sessions (token_hash, user_id, expires_at)
    SELECT sha256(('uji-' || n)::bytea), u.id, now() + interval '6 days'
    FROM generate_series(1, 10000) n
    JOIN users u ON u.email = 'pembeli' || n || '@mhs.example';

CREATE EXTENSION IF NOT EXISTS pg_stat_statements;
VACUUM (ANALYZE);
