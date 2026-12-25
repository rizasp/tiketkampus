# Cadangan basis data

Yang dicadangkan: ketiga basis data (`tiketkampus`, `bayar`, `notif`),
sekaligus, pada satu titik waktu yang sama.

| Janji | Angka | Dari mana |
| --- | --- | --- |
| Paling banyak hilang (RPO) | 1 menit | `archive_timeout=60` |
| Kembali berjalan (RTO) | 1 jam | menyewa server baru, lalu `pulih.sh` |
| Disimpan | 35 hari | `deploy/db/pgbackrest.conf` |

## Memasang

1. Buat bucket di penyedia atau setidaknya di akun **lain** daripada
   servernya. Kuncinya hanya untuk bucket itu.
2. Isi `CADANGAN_*` di `.env`. `CADANGAN_SANDI` mengenkripsi cadangan:
   `openssl rand -hex 32`. Simpan salinannya di brankas kata sandi
   pengurus. Tanpa kata sandi ini cadangan tidak dapat dibaca siapa pun,
   termasuk kita.
3. Salin `deploy/db/`, `cadangan.yaml`, `cadangan.sh`, dan `pulih.sh` ke
   server, lalu `chmod +x cadangan.sh pulih.sh`. Tambahkan
   `:cadangan.yaml` pada `COMPOSE_FILE`.
4. `docker compose build db && docker compose up -d --wait db`
5. `./cadangan.sh siapkan`, lalu `./pulih.sh latihan`.
6. `crontab -e` sebagai `deploy`:

       15 2 * * * /srv/tiketkampus/cadangan.sh
       45 3 1 * * /srv/tiketkampus/pulih.sh latihan

7. Pastikan `tiket_backup_age_seconds` ada di Prometheus.

## Latihan, setiap bulan

`pulih.sh latihan` memulihkan cadangan terbaru ke container yang dibuang
sesudahnya, memeriksa setiap indeks, menghitung isinya, dan mencocokkan
uang dengan pesanan. Dua kali setahun, lakukan yang sungguhan: di server
kosong, oleh orang yang belum pernah melakukannya, hanya dengan halaman
ini. Catat berapa lama.

## Bila data rusak atau terhapus

1. Hentikan penyebabnya. Catat waktunya: `docker compose logs app`.
2. `./pulih.sh sungguhan '2026-12-25 10:14:00+07'`, satu menit sebelum
   kerusakan. Semua yang terjadi sesudahnya ikut hilang, juga pembayaran:
   cocokkan dengan laporan gerbang pembayaran.
3. Bila hanya beberapa baris yang rusak, jangan mundur. Jalankan
   `latihan` dengan waktu yang sama, lalu salin barisnya.

## Bila servernya hilang

1. Siapkan server baru ([deploy.md](deploy.md)). `.env` ada di brankas.
2. `docker compose build db && ./pulih.sh sungguhan`
3. Arahkan DNS ke alamat baru.

## Yang tidak ikut dicadangkan

- RabbitMQ: pekerjaan yang belum diantar masih ada di `outbox` ketiga
  basis data, dan dikirim ulang.
- Redis: hanya salinan sementara.
- Poster: nyalakan *versioning* di bucket-nya.
- Sertifikat HTTPS: Caddy memintanya lagi.
- `.env` dan `app.env`: di brankas kata sandi, bukan di sini.
