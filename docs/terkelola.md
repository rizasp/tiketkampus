# Basis data dan broker sewaan

`deploy/terkelola.yaml` memindahkan PostgreSQL dan RabbitMQ keluar dari
server. Aplikasinya tidak berubah. Hitung dulu biayanya
(Subbab 25.1).

1. Sewa PostgreSQL 18 dan RabbitMQ di wilayah yang sama dengan server.
   Tutup keduanya dari internet: hanya server kita yang boleh masuk.
2. Sebagai pengguna admin dari penyedia:

       CREATE ROLE tiket LOGIN CREATEDB CREATEROLE PASSWORD '...';
       GRANT tiket TO CURRENT_USER;
       CREATE DATABASE tiketkampus OWNER tiket;
       \c tiketkampus
       CREATE EXTENSION vector;

3. Di `.env`: `COMPOSE_FILE=compose.yaml:versi.yaml:terkelola.yaml`,
   `DB_HOST`, dan `AMQP_URL=amqps://...`.
4. Pindahkan datanya, satu basis data demi satu, dengan situs ditutup:
   `pg_dump -Fc` lalu `pg_restore --no-owner`.

## Yang harus diperiksa

- `DB_HOST` adalah alamat langsung. Pooler mode transaksi tidak
  meneruskan `LISTEN`, dan angka stok berhenti bergerak tanpa kesalahan.
- Koneksi memakai `verify-full`. Bila penyedia memakai CA sendiri, pasang
  berkas CA-nya dan isi `DB_TLS=sslmode=verify-full&sslrootcert=/ca.pem`.
- `max_connections` milik paket terkecil sering hanya puluhan. Kita
  memakai paling banyak 4 per program, kecuali diatur `pool_max_conns`.
- Cadangan otomatis menyala, lamanya 35 hari atau kurang, dan pemulihan
  ke waktu tertentu sudah **pernah dicoba**. `cadangan.sh` tidak dipakai;
  penyedia yang mengerjakannya, tetapi latihannya tetap milik kita.
- Wilayahnya dicatat di `data-pribadi.md`. Di luar Indonesia berarti ada
  pemindahan data pribadi (Subbab 20.7).
