# Aksesibilitas TiketKampus

Sasaran: WCAG 2.2 tingkat AA. Audit pertama pada langkah 8 (Bab 13).

## Cakupan audit

Alur dari halaman acara sampai pembatalan: `/`, `/events/{id}`, dan
semua rute di `/app/`. Bahasa Indonesia dan Inggris.

| Alat | Yang diperiksa |
| --- | --- |
| axe-core 4.14.1, Chrome 159 | 8 halaman, lebar 1000 dan 320 px |
| Keyboard saja | seluruh alur |
| Orca 46.1 dan Chrome 159 | seluruh alur |
| Zoom 400% (320 x 256 px) dan jarak teks 1.4.12 | 8 halaman |

Belum diperiksa: NVDA, JAWS, VoiceOver, TalkBack, Firefox, Safari, dan
pengujian bersama pengguna penyandang disabilitas.

## Temuan

| No. | Hambatan | Kriteria | Perbaikan |
| --- | --- | --- | --- |
| 1 | Judul halaman baru tidak dibacakan | 2.4.3 | `PageTitle` |
| 2 | Fokus hilang setelah menghapus tiket | 2.4.3 | `CartPage` |
| 3 | Total baru dan penghapusan tidak dikabarkan | 4.1.3 | `announce` |
| 4 | Fokus hilang saat tombol menunggu | 2.4.3 | `BusyButton` |
| 5 | Masuk tanpa isi: hening | 3.3.1 | `LoginPage` |
| 6 | Isian wajib tidak ditandai | 3.3.2 | `LoginPage` |
| 7 | Tombol batal semua pesanan bernama sama | 2.4.6 | `TicketsPage` |
| 8 | Fokus hilang setelah pembatalan | 2.4.3 | `TicketsPage` |
| 9 | Pembatalan yang berhasil tidak dikabarkan | 4.1.3 | `announce` |
| 10 | Pilihan tiket yang habis lenyap diam-diam | 4.1.3 | `EventPage` |
| 11 | Pertanyaan di dialog tidak dibacakan | 4.1.2 | `TicketsPage` |

## Batas waktu

Sesi berakhir setelah 24 jam tanpa kegiatan. Itu lebih dari 20 jam,
sehingga memenuhi 2.2.1.

Pesanan yang belum dibayar berakhir setelah 30 menit. Dua menit
sebelumnya sebuah dialog muncul di halaman mana pun, dengan tombol
"Tambah 10 menit" yang mendapat fokus. Perpanjangan paling banyak sepuluh
kali, dan batas barunya diumumkan kepada pembaca layar. Dialog tidak
terlihat ketika pengguna berada di halaman gerbang pembayaran.

## Yang masih kurang

- Deskripsi poster belum dapat ditulis panitia; `alt`-nya hanya judul.
- Pesan isian bawaan browser mengikuti bahasa browser, bukan bahasa
  yang dipilih di aplikasi.

## Melaporkan hambatan

Tulis ke aksesibilitas@tiket.kampus.example. Dijawab dalam lima hari
kerja. Sertakan halaman, langkah, dan alat bantu yang dipakai.
