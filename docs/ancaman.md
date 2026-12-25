# Model ancaman TiketKampus

Ditulis pada langkah 14 (Bab 19). Perbarui setiap kali ada batas
kepercayaan baru: layanan luar baru, peran baru, atau jenis masukan baru.

## Yang dilindungi

| Aset | Yang paling penting | Akibat bila gagal |
| ---- | ------------------- | ----------------- |
| Kuota tiket | integritas, ketersediaan | orang yang berhak tidak kebagian |
| Pesanan dan e-tiket | kerahasiaan, integritas | tiket dipakai orang lain |
| Akun dan sesi | kerahasiaan | semua yang di atas |
| Halaman acara | integritas | pengunjung diarahkan ke penipu |

## Batas kepercayaan

1. Browser ke server: semua isinya dapat dikarang.
2. Gerbang pembayaran ke server: hanya tanda tangan yang dipercaya.
3. Server ke layanan push: alamatnya datang dari pengguna.
4. Server ke basis data: pertahanan terakhir bila kode kita keliru.
5. CDN ke server: alamat pengunjung hanya dipercaya dari CDN.
6. Ponsel petugas ke server: keputusannya diperiksa ulang.
7. Layanan ke layanan: token, dan basis data yang terpisah.
8. Paket pihak ketiga ke hasil build: berjalan dengan hak kita.

## Ancaman (STRIDE)

| No | Jenis | Ancaman | Penanganan | Bukti |
| -- | ----- | ------- | ---------- | ----- |
| 1 | S | Menebak kata sandi | batas per akun, IP, perangkat | `TestKnownDevice` |
| 2 | S | Kabar pembayaran palsu | HMAC, dicatat | `TestWebhook` di `cmd/pembayaran` |
| 3 | T | Skrip di deskripsi acara | escaping, CSP | `keamanan.spec.ts` |
| 4 | T | SQL yang tersuntik | parameter, `tiket_app` | `TestAppRole` |
| 5 | R | "Bukan saya yang masuk" | log keamanan | `TestSecurityLog` |
| 6 | I | Membaca pesanan orang lain | kepemilikan di query | `TestAccess` |
| 7 | I | Server menghubungi jaringan dalam | `outbound` | `TestClient` |
| 8 | D | Satu akun menahan semua tiket | empat per orang | `TestPersonLimit` |
| 9 | D | Mengunci akun orang lain | cookie perangkat | `TestKnownDevice` |
| 10 | D | Pendaftaran massal | batas per IP | `serang.mjs` no. 9 |
| 11 | E | Peserta memakai fitur panitia | peran, matriks akses | `TestAccess` |
| 12 | E | Paket npm disusupi | tunda 7 hari, tanpa skrip | `.npmrc` |
| 13 | I | Email pembeli di log | `MaskAttr` | `TestMaskAttr` |
| 14 | I | Data yang dihapus tertinggal | satu inventaris | `TestErase` |
| 15 | T | Akun dihapus lewat sesi terbuka | kata sandi lagi | `TestPrivacyRights` |
| 16 | I | Halaman pribadi tersimpan di CDN | tanpa cookie, `public` eksplisit | `TestPublicPagesIgnoreSession` |
| 17 | S | Alamat IP dikarang lewat header | `trusted_proxies` | `deploy/Caddyfile` |
| 18 | S | Menebak kata sandi banyak akun | peringatan otomatis | `aturan_test.yml` |
| 19 | E | Satu layanan diambil alih, lalu membaca data layanan lain | peran basis data sendiri, rahasia sendiri | `serang.mjs` no. 13 |
| 20 | I | Pintu antarlayanan terbuka ke internet | port sendiri, token | `TestContent`, `serang.mjs` no. 14 |
| 21 | S | E-tiket buatan sendiri | Ed25519; ponsel hanya memegang kunci publik | `TestCheck`, `TestEveryCharacter` |
| 22 | S | Satu e-tiket untuk dua orang | dicatat per pintu, dicocokkan di server | `TestTwoDoors` |
| 23 | T | Petugas mengubah programnya | server menjalankan aturan yang sama lagi | `TestRecord` |

## Diterima untuk sementara

- Satu orang dengan banyak email tetap dapat menahan banyak tiket. Email
  belum diverifikasi.
- Perangkat baru di jaringan yang sedang dipakai menyerang tidak dapat
  masuk sampai satu jam.
- Belum ada autentikasi dua faktor untuk panitia dan admin.
- Belum ada tombol "keluar dari semua perangkat".
- Salinan e-tiket yang dipakai bersamaan di dua pintu tanpa sinyal
  sama-sama diterima. Ketahuannya sesudah salah satunya terhubung.
- Yang menguasai server juga menguasai kunci tempat cadangan, dan dapat
  menghapusnya. Nyalakan *object lock* bila penyedianya punya.
