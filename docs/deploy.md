# Dari commit sampai pengguna

| Langkah | Siapa | Berkas |
| ------- | ----- | ------ |
| Pull request diuji | mesin | `.github/workflows/ci.yml` |
| Perubahan ditinjau | satu orang selain penulisnya | `.github/CODEOWNERS` |
| Image dibangun satu kali | mesin | `.github/workflows/deploy.yml` |
| Dipasang di staging, lalu diperiksa | mesin | `deploy/kirim.sh` |
| Diizinkan masuk produksi | pengelola | environment `produksi` |
| Dipasang di produksi, lalu diperiksa | mesin | `deploy/kirim.sh` |

## Rollback

1. Buka ringkasan deploy terakhir yang baik. Salin commit dan digest-nya.
2. Actions > Deploy > Run workflow, lalu isi keduanya. Pilih `semua`,
   atau satu layanan saja bila hanya itu yang bermasalah
   ([layanan.md](layanan.md)).
3. Setelah tenang, buat pull request yang membalik perubahannya
   (`git revert`). Tanpa itu, deploy berikutnya membawa masalah yang sama.

Skema basis data tidak ikut mundur. Karena itu setiap migrasi harus tetap
dapat dipakai kode versi sebelumnya (job `skema`).

## Menyiapkan server baru

1. Pasang Docker dan plugin Compose. Buat pengguna `deploy` di grup
   `docker`.
2. Salin `deploy/compose.yaml`, `Caddyfile`, `layanan.sql`, dan
   `pasang.sh` ke `/srv/tiketkampus`. Isi `.env` dari `env.contoh` dan
   `app.env` dari `app.env.contoh`, lalu `chmod 600` keduanya.
   Pasang `deploy/journald.conf` supaya log dihapus sesudah 30 hari.
3. Tulis nama image di `repositori`, mis. `ghcr.io/hmif/tiketkampus`.
4. Buat kunci SSH khusus: `ssh-keygen -t ed25519 -f kunci -N ''`. Pasang
   kunci publiknya di `~deploy/.ssh/authorized_keys` dengan awalan
   `command="/srv/tiketkampus/pasang.sh",restrict`.
5. Di GitHub, buat environment `staging` dan `produksi`. Isi rahasia
   `DEPLOY_KEY` serta variabel `DEPLOY_HOST`, `SITE_URL`, dan
   `DEPLOY_KNOWN_HOSTS` (dari `ssh-keyscan`, dicocokkan di server).
   Wajibkan persetujuan untuk `produksi`.

Aplikasi berjalan di belakang Caddy, jadi `compose.yaml` mengisi
`TIKET_BEHIND_PROXY=1`. Jangan mengisinya bila port 8080 terbuka untuk
umum: siapa pun lalu dapat mengarang alamatnya sendiri.

Aplikasi masuk ke basis data sebagai `tiket_app`, yang hanya dapat
membaca dan mengubah isi tabel. Peran itu dibuat dan diberi izin oleh
layanan `migrate`, satu-satunya yang masuk sebagai pemilik. Bila server
sudah berjalan sejak Bab 18, tambahkan `APP_DB_PASSWORD` ke `.env` dan
salin `compose.yaml` yang baru sebelum deploy berikutnya.

Anggota grup `docker` setara dengan root. Kunci itu dibatasi pada satu
perintah, dan `pasang.sh` hanya menerima nama layanan dan digest.

`pasang.sh` mencatat versi yang terpasang di `versi.yaml`. Jangan
menyuntingnya. Berkas itu membuat `docker compose logs`, `ps`, dan `up`
memakai versi yang sama dengan deploy terakhir.

## Di belakang CDN

Isi `CDN_RANGES` di `.env` dengan daftar alamat milik CDN. Caddy lalu
membaca alamat pengunjung dari CDN, dan hanya dari CDN. Tanpa itu semua
pengunjung terlihat datang dari satu alamat, dan batas percobaan login
mengunci semua orang sekaligus.

CDN hanya menyimpan yang mengizinkannya (`Cache-Control: public`). Jangan
membuat aturan "simpan semuanya" di layar CDN. Tutup port 443 server
untuk alamat di luar CDN.

## Pemantauan

Isi `GRAFANA_PASSWORD` di `.env`, tambahkan `:pantau.yaml` pada
`COMPOSE_FILE`, lalu:

    docker compose up -d

Kirim satu peringatan percobaan sebelum mempercayainya:

    docker compose exec alertmanager \
      amtool alert add Percobaan tingkat=bangunkan \
      --alertmanager.url=http://localhost:9093

Selebihnya di [pantau.md](pantau.md).

## Data di staging

Staging hanya diisi data contoh:

    docker compose run --rm -e TIKET_ENV=development migrate seed

Jangan pernah menyalin basis data
produksi ke sana: orangnya membeli tiket, bukan mengikuti percobaan.
Bila sebuah masalah hanya muncul dengan data sungguhan, cari di
produksi dengan query yang tidak menampilkan nama.

## Lebih dari satu server

Lihat [kubernetes.md](kubernetes.md).

## Membuka situs untuk umum

Kerjakan [luncur.md](luncur.md). Cadangan: [cadangan.md](cadangan.md).
Basis data sewaan: [terkelola.md](terkelola.md). Isi `TIKET_INDEX=1` di
`app.env` produksi saja; tanpanya mesin pencari diminta tidak
menampilkan apa pun.

## Domain dan sertifikat

1. Arahkan record A (dan AAAA bila server punya IPv6) ke server. Tunggu
   sampai `dig +short` dari luar menjawab alamat itu.
2. Baru jalankan Caddy. Ia meminta sertifikat begitu mulai. Bila DNS-nya
   salah, percobaan yang gagal dibatasi lima kali per jam.
3. Buka port 80 dan 443, juga di firewall penyedia. Port 80 tetap
   diperlukan untuk memperbarui sertifikat.
4. Volume `caddy` menyimpan sertifikat. `docker compose down -v`
   membuangnya, dan meminta lagi dibatasi lima kali per minggu.
