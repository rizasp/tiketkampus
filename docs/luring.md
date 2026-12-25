# Data yang disimpan di perangkat

Berlaku sejak langkah 9 (Bab 14), diperbarui di langkah 10 dan 21.
Perbarui setiap kali ada data baru yang disimpan di browser.

| Data | Tempat | Diperbarui | Dihapus |
| --- | --- | --- | --- |
| Kerangka aplikasi | Cache `tiketkampus-shell-*` | setiap deploy | versi baru aktif |
| Poster | Cache `tiketkampus-posters` | setiap dilihat | oleh browser |
| E-tiket mendatang yang sudah lunas | IndexedDB `tiketkampus` | saat daring | keluar, atau pengguna lain masuk |
| Keranjang, bahasa | `localStorage` | saat diubah | keranjang: saat keluar |
| Langganan push | browser dan server | saat ditekan | keluar, atau izin dicabut |
| Halaman dan program pintu | Cache `tiketkampus-gate` | petugas membuka pintu, versi baru | versi baru aktif |
| Bekal pintu: kunci publik, kode yang batal dan yang sudah masuk | IndexedDB `tiketkampus-gate` | tiap menit saat daring | keluar |
| Pemindaian yang belum terkirim | IndexedDB `tiketkampus-gate` | setiap orang masuk | sesudah diterima server |

## Yang sengaja tidak disimpan

- Daftar acara dan sisa kuota: angka lama menyesatkan.
- Pesanan yang belum terkirim: hasilnya hanya diketahui server.
- Jawaban API di service worker: isinya milik satu pengguna.

## Aturan

- Setiap salinan menampilkan waktu penyimpanannya.
- Keluar menghapus e-tiket walaupun server tidak dapat dihubungi.
- Sesi yang berakhir sendiri tidak menghapus e-tiket: pemiliknya
  mungkin sedang berada di pintu masuk tanpa jaringan.
- Pemindaian yang belum terkirim tidak ikut terhapus saat keluar: itu
  satu-satunya catatan bahwa orangnya sudah masuk.
- Notifikasi tidak memuat kode tiket.
