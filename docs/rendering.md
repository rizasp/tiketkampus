# Strategi rendering per halaman

Status: disetujui, langkah 6 (Bab 11); `/app/` dibangun ulang dengan
React di langkah 7 (Bab 12). Tinjau ulang bila lalu lintas atau isi
halaman berubah.

## Pertanyaan yang dipakai

1. Apakah halaman harus ditemukan mesin pencari atau punya pratinjau?
2. Apakah isinya sama untuk semua orang?
3. Seberapa cepat isinya menjadi usang?
4. Seberapa sering pengguna berinteraksi setelah halaman terbuka?

## Keputusan

| Halaman | Strategi | Alasan |
| --- | --- | --- |
| `/` daftar acara | SSR, cache 60 detik | publik, dicari, sama untuk semua |
| `/events/{id}` detail | SSR, cache 60 detik, pulau | sama, kuota berubah |
| `/app/` pemesanan | SPA (CSR) | setelah login, banyak interaksi |
| `/app/` dasbor | SPA (CSR) | pribadi, tidak untuk mesin pencari |
| `/docs` | berkas statis | hanya berubah saat rilis |

## Konsekuensi

- Halaman publik tidak boleh memuat data pribadi: tidak ada nama
  pengguna di kepala halaman, tidak ada `Set-Cookie`.
- Sisa kuota di HTML boleh tertinggal paling lama 60 detik.
  `static/stock.js` memperbaruinya; keputusan akhir tetap di
  `POST /api/v1/orders`.
- Aturan harga ada di Go (`harga`) dan TypeScript (`lowestPrice`).
  Keduanya diuji dengan contoh yang sama.
- Halaman `/app/` memakai `noindex`.
- Rute SPA ditulis dua kali, di `web-react/src/routes.tsx` dan
  `server/internal/web/spa.go`, agar alamat yang salah dijawab 404.
  `TestSPARoutes` menjaga keduanya tetap sama.

## Yang tidak dipilih

- Semua sebagai SPA: halaman acara kosong bagi perayap yang tidak
  menjalankan JavaScript, dan pratinjau tautan tidak terbentuk.
- Next.js atau sejenisnya: menambah server Node.js di samping server
  Go. Dipertimbangkan lagi bila halaman publik butuh banyak interaksi.
- Halaman statis (SSG): acara dibuat dan diubah panitia setiap saat.
