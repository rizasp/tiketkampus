-- +goose Up
-- Jumlah kunjungan per hari, halaman, dan asal (Subbab 25.7). Tidak ada
-- kolom untuk pengunjungnya, jadi tidak ada data pribadi di sini.
CREATE TABLE visits (
    day    date NOT NULL,
    page   text NOT NULL,
    source text NOT NULL,
    views  integer NOT NULL,
    PRIMARY KEY (day, page, source)
);

-- Diisi cadangan.sh sesudah setiap cadangan yang berhasil, supaya
-- cadangan yang berhenti diam-diam dapat ketahuan (Subbab 25.2).
CREATE TABLE backups (
    finished_at timestamptz PRIMARY KEY DEFAULT now(),
    kind        text NOT NULL       -- 'cadangan' atau 'latihan'
);

-- +goose Down
DROP TABLE backups;
DROP TABLE visits;
