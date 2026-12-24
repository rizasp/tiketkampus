# Data yang disimpan di perangkat

Berlaku sejak langkah 9 (Bab 14), diperbarui di langkah 10. Perbarui setiap kali ada data baru
yang disimpan di browser.

| Data | Tempat | Diperbarui | Dihapus |
| --- | --- | --- | --- |
| Kerangka aplikasi | Cache `tiketkampus-shell-*` | setiap deploy | versi baru aktif |
| Poster | Cache `tiketkampus-posters` | setiap dilihat | oleh browser |
| E-tiket mendatang yang sudah lunas | IndexedDB `tiketkampus` | saat daring | keluar, atau pengguna lain masuk |
| Keranjang, bahasa | `localStorage` | saat diubah | keranjang: saat keluar |
| Langganan push | browser dan server | saat ditekan | keluar, atau izin dicabut |

## Yang sengaja tidak disimpan

- Daftar acara dan sisa kuota: angka lama menyesatkan.
- Pesanan yang belum terkirim: hasilnya hanya diketahui server.
- Jawaban API di service worker: isinya milik satu pengguna.

## Aturan

- Setiap salinan menampilkan waktu penyimpanannya.
- Keluar menghapus e-tiket walaupun server tidak dapat dihubungi.
- Sesi yang berakhir sendiri tidak menghapus e-tiket: pemiliknya
  mungkin sedang berada di pintu masuk tanpa jaringan.
- Notifikasi tidak memuat kode tiket.
