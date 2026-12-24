# Kinerja

## Beban yang direncanakan

Penjualan satu acara besar: 5.000 pembeli dalam 60 detik pertama,
300 orang per detik selama lima detik pertama.

## Anggaran

| Yang diukur | Anggaran | Diperiksa oleh |
| ----------- | -------- | -------------- |
| Melihat acara, p95 | 300 ms | `uji-beban/war.js` |
| Memesan, p95 | 500 ms | `uji-beban/war.js` |
| Masuk (*login*), p95 | 4 detik | `uji-beban/war.js` |
| Request yang gagal | 0 | `uji-beban/war.js` |
| CPU per pembeli, tanpa login | 7 ms | `cpuacct.usage` container |
| JavaScript dan CSS, Brotli | 130 kB | `npm run build` |
| LCP, INP, CLS (p75) | 2,5 detik, 200 ms, 0,1 | Lighthouse, lapangan |

## Hasil, 24 Desember 2026

Server 2 core (Xeon 2,1 GHz), basis data 1 core, k6 di core sendiri.

Setiap versi diukur empat kali, bergantian. Yang ditulis mediannya,
dengan rentang di dalam kurung.

| | Langkah 15 | Langkah 16 |
| --- | --- | --- |
| Semua sudah masuk: lihat, p95 | 234 ms (124-317) | 48 ms (19-105) |
| Semua sudah masuk: pesan, p95 | 398 ms (187-530) | 70 ms (26-161) |
| 40% baru masuk: lihat, p95 | 10,7 s (9,4-12,7) | 2,7 s (2,1-3,8) |
| 40% baru masuk: pesan, p95 | 14,4 s (12,7-16,9) | 4,5 s (3,7-5,9) |
| 40% baru masuk: request gagal | 0 sampai 1.154 | 0 |
| 40% baru masuk: diminta kembali (503) | - | 764 sampai 859 |
| 40% baru masuk: terjual dari 1.000 | 368 sampai 1.000 | 1.000 |
| Dikirim ke browser | 2,6 GB | 0,66 GB |

Bila 40% pembeli baru masuk sesudah penjualan dibuka, anggarannya
**belum** terpenuhi. Hitungannya: 300 orang per detik memerlukan 1,9 core
untuk melihat dan memesan, dan 3,1 core lagi untuk memeriksa kata sandi.
Sebelum penjualan besar: ingatkan orang untuk masuk sehari sebelumnya,
atau pakai server dengan delapan core.

### Langkah 17: cache dan CDN

Setiap versi diukur tiga kali, bergantian, dalam satu rangkaian.
Angkanya **tidak** dapat dibandingkan dengan tabel di atas: beberapa jam
kemudian, mesin virtual yang sama jauh lebih cepat.

| | Langkah 16 | Langkah 17, lewat CDN |
| --- | --- | --- |
| Semua sudah masuk: lihat, p95 | 4,2 ms (3,9-4,7) | 2,0 ms (1,9-23) |
| Semua sudah masuk: pesan, p95 | 5,5 ms (4,6-6,5) | 9,2 ms (8,1-22) |
| Semua sudah masuk: CPU server | 31 detik | 15 detik |
| 40% baru masuk: lihat, p95 | 650 ms (570-999) | 1,3 ms (1,2-11) |
| 40% baru masuk: pesan, p95 | 1,1 s (0,96-1,8) | 14 ms (12-34) |
| 40% baru masuk: masuk, p95 | 3,8 s (3,7-4,3) | 3,0 s (3,0-3,0) |
| 40% baru masuk: diminta kembali (503) | 875 (818-901) | 775 (677-821) |

Dengan Redis saja, tanpa CDN, CPU server hampir tidak berubah (30
detik). CDN-nya tiruan: nginx dengan satu core di komputer yang sama.

## Bila terasa lambat

1. Ulangi keluhannya dengan `uji-beban/`. Catat angkanya.
2. Lihat CPU setiap container. Penuh: ambil profil. Tidak penuh: cari
   yang ditunggu (`pg_stat_activity`, profil goroutine).
3. Ubah satu hal, ukur lagi dengan perintah yang sama.
4. Yang tidak membaik dikembalikan seperti semula.
