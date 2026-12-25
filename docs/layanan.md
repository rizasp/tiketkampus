# Tiga layanan

| | Aplikasi utama | Pembayaran | Notifikasi |
| --- | --- | --- | --- |
| Program | `cmd/tiketkampus` (server dan worker) | `cmd/pembayaran` | `cmd/notifikasi` |
| Setelan | `TIKET_*` | `BAYAR_*` | `NOTIF_*` |
| Basis data | `tiketkampus` | `bayar` | `notif` |
| Rahasia miliknya sendiri | S3, LLM, kunci e-tiket | rahasia gerbang pembayaran | SMTP, kunci VAPID |
| Dari internet | semuanya, kecuali satu alamat | `POST /api/v1/payments/webhook` | tidak ada |
| Memutuskan | pesanan, kursi, tiket, menerima atau menolak uang | kapan uang diminta dan dikembalikan | tidak ada |

Repositori, pipeline, dan image-nya tetap satu. Yang terpisah: data,
rahasia, proses, dan versi yang sedang berjalan.

## Pesan

| Pesan | Dari | Untuk (antrean) | Isi |
| --- | --- | --- | --- |
| `payment.received` | pembayaran | aplikasi utama (`pembayaran`) | uang masuk, diterima atau ditolak? |
| `payment.decided` | aplikasi utama | pembayaran (`putusan`) | jawabannya |
| `order.paid` | aplikasi utama | notifikasi (`etiket`) | nomor pesanan |
| `reminder.due` | aplikasi utama | notifikasi (`pengingat`) | acara dan browser |
| `newsletter.due` | aplikasi utama | notifikasi (`kabar`) | nomor persetujuan |
| `subscription.gone` | notifikasi | aplikasi utama (`langganan`) | browser yang mencabut izin |

Nama dan alamat email tidak pernah masuk broker. Notifikasi menanyakan
isi surat di port 8081 aplikasi utama, tepat sebelum mengirimnya.

## Mengubah kontrak

Contoh setiap pesan dan jawaban ada di `server/kontrak/`. Test kedua
belah pihak membacanya.

1. **Menambah**: tambahkan field di contoh dan di pengirim. Penerima lama
   melewatinya.
2. **Mengganti atau menghapus**: kirim yang lama dan yang baru
   bersamaan; pindahkan semua penerima; baru hapus yang lama. Tiga kali
   deploy, bukan satu.

Selama satu deploy pun dua versi berjalan bersamaan, dan pesan lama
masih ada di antrean. Jadi aturan ini berlaku walaupun repositorinya
satu.

## Menjalankannya di komputer sendiri

    cd server && docker compose --profile penuh up

Buka http://localhost:8080. Gerbang tiruan ada di port 8090, surat di
port 8025. Bila basis datanya dibuat sebelum Bab 24, siapkan dulu yang
baru:

    docker compose exec -T -e BAYAR_DB_PASSWORD=bayar \
      -e NOTIF_DB_PASSWORD=notif db \
      psql -U tiket tiketkampus < ../deploy/layanan.sql

## Memindahkan server yang sudah berjalan (sekali saja)

1. Isi `.env` dan `app.env` dari contohnya. `TIKET_PAYMENT_SECRET`
   menjadi `BAYAR_GATE_SECRET`; `TIKET_PAYMENT_URL` menjadi
   `BAYAR_GATE_URL` tanpa `/bayar`; `TIKET_SMTP_*` dan kunci rahasia
   VAPID menjadi `NOTIF_*`.
2. Salin `compose.yaml`, `layanan.sql`, `pasang.sh`, dan `Caddyfile`.
   Jalankan deploy: `pasang.sh semua sha256:...`.
3. Muat Caddyfile yang baru: `docker compose exec proxy caddy reload
   --config /etc/caddy/Caddyfile`. Kabar pembayaran kini masuk ke
   layanan baru. Kabar yang datang di antara langkah 2 dan 3 dijawab
   404, dan gerbang mengirimnya lagi beberapa menit kemudian.
4. Uang yang tertahan sejak versi lama: `SELECT * FROM payments WHERE
   status = 'refund'` di basis data `tiketkampus`. Layanan baru tidak
   menyentuhnya, supaya uang yang sudah dikembalikan dengan tangan tidak
   kembali dua kali.

Tabel `sent_emails` di basis data `tiketkampus` kosong sendiri dalam 30
hari. Hapus dengan migrasi sesudah itu, bukan sekarang: kode versi
sebelumnya masih memakainya bila kita rollback.

Rollback ke versi sebelum Bab 24 memerlukan Caddyfile dan `compose.yaml`
yang lama juga. Sesudah layanan pembayaran menerima kabar pertamanya,
lebih baik memperbaiki ke depan.

## Yang perlu diketahui

- Sesudah dinyalakan pertama kali, sebuah pesan menunggu di outbox sampai
  penerimanya pernah menyala satu kali dan membuat antreannya.
- Aplikasi utama mati: uang tetap diterima dan pesanannya tetap menjadi
  lunas lewat worker, tetapi e-tiketnya menunggu percobaan berikutnya
  (paling cepat 30 detik).
- Semua layanan masih memakai satu akun RabbitMQ. Layanan yang diambil
  alih penyerang dapat mengirim pesan atas nama layanan lain.
