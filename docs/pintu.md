# Pintu masuk

Petugas membuka halaman acara, lalu "Buka pintu masuk". Ponselnya
memeriksa keaslian e-tiket sendiri, juga tanpa sinyal.

## Kunci

    docker compose run --rm --no-deps app kunci     # sekali saja
    PASS_KEY=...                                    # di .env

- Kuncinya hanya ada di server dan di brankas. Ponsel petugas memegang
  pasangannya, yang hanya dapat memeriksa.
- Mengganti kunci: tulis yang baru di depan, `PASS_KEY=baru,lama`. PDF
  yang sudah terkirim tetap berlaku sampai yang lama dihapus.
- Kunci bocor: ganti tanpa menyertakan yang lama, pasang ulang, lalu
  minta semua petugas membuka halaman pintu sekali lagi. PDF lama tidak
  terbaca lagi; QR di "Tiket saya" sudah berganti dengan sendirinya.

## Sebelum acara

- [ ] Setiap petugas membuka halaman pintu di ponselnya, selagi ada
      jaringan, sampai tertulis "dapat dibuka tanpa jaringan".
- [ ] Nama pintunya diisi, berbeda untuk setiap pintu.
- [ ] Nyalakan mode pesawat, muat ulang halamannya, dan pindai satu
      e-tiket percobaan. Pakai ponsel dan lampu yang akan dipakai nanti.
- [ ] Baterai cadangan. Layar dan kamera menyala selama berjam-jam.

## Saat acara

| Tulisan | Artinya | Yang dilakukan |
| --- | --- | --- |
| Silakan masuk | asli dan belum dipakai sejauh yang diketahui | persilakan |
| ... Belum dicocokkan dengan pintu lain | seperti di atas, server belum menjawab | persilakan |
| Sudah dipakai | kode ini sudah masuk, dengan pintu dan jamnya | tanyakan baik-baik; mungkin layar yang sama dipindai dua kali |
| Tiket acara lain | asli, tetapi bukan untuk malam ini | bantu cari tiketnya |
| Dibatalkan | pesanannya sudah dilepas | arahkan ke meja bantuan |
| Palsu | tidak dibuat server kita | arahkan ke meja bantuan |
| Tidak dikenal | kode yang diketik tidak ada di acara ini | periksa ketikannya |

Kode yang diketik tidak bertanda tangan, jadi memerlukan jaringan. Tanpa
jaringan, minta pemiliknya membuka "Tiket saya": halaman itu tersimpan di
ponselnya.

## Sesudah acara

- Biarkan halaman pintu terbuka sampai tertulis "Semua sudah terkirim".
- Yang masuk dua kali:

      SELECT t.code, array_agg(c.gate || ' ' || c.scanned_at)
      FROM check_ins c JOIN tickets t ON t.id = c.ticket_id
      GROUP BY t.code HAVING count(*) > 1;

- Catatannya dihapus 30 hari sesudah acara (data-pribadi.md).

## Batasnya

- Dua pintu tanpa sinyal tidak dapat saling mencegah. Untuk acara yang
  tiketnya laku dijual lagi, pakai satu pintu, atau satu jaringan Wi-Fi
  untuk semua pintu.
- Tiket yang dibatalkan sesudah bekal terakhir diunduh masih diterima.
- Petugas memakai akun panitia. Peran khusus petugas belum ada.
