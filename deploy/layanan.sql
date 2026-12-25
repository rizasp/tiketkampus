-- Menyiapkan basis data untuk layanan pembayaran dan notifikasi. Aman
-- diulang. Kata sandinya diambil dari lingkungan psql:
--   BAYAR_DB_PASSWORD, NOTIF_DB_PASSWORD
\set ON_ERROR_STOP on
SET client_min_messages = warning;
\getenv bayar BAYAR_DB_PASSWORD
\getenv notif NOTIF_DB_PASSWORD

SELECT format('CREATE ROLE %I LOGIN', name)
FROM unnest(ARRAY['bayar', 'notif']) name
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = name) \gexec

ALTER ROLE bayar PASSWORD :'bayar';
ALTER ROLE notif PASSWORD :'notif';
-- Di basis data sewaan kita bukan superuser. Hanya anggota sebuah peran
-- yang boleh memberinya basis data.
GRANT bayar, notif TO CURRENT_USER;

-- Setiap layanan memiliki basis datanya sendiri, dan hanya itu.
SELECT format('CREATE DATABASE %I OWNER %1$I', name)
FROM unnest(ARRAY['bayar', 'notif']) name
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = name) \gexec

REVOKE CONNECT, TEMPORARY ON DATABASE bayar, notif FROM PUBLIC;
