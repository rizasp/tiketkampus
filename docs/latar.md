# Pekerjaan di latar belakang

Dijalankan oleh `tiketkampus worker` dan dua layanan lain
([layanan.md](layanan.md)). Server hanya menulis ke tabel `outbox` dan
tidak mengenal broker.

| Antrean | Isi pesan | Pengulangan | Jeda | Bila tetap gagal |
| --- | --- | --- | --- | --- |
| `pembayaran` | uang yang masuk | 20 kali | +5 detik | uang menggantung; ditanyakan lagi tiap 5 menit |
| `putusan` | uang diterima atau ditolak | 20 kali | +5 detik | sama |
| `pengembalian` | ID pembayaran | 20 kali | +1 menit | uang belum kembali; harus ditangani |
| `etiket` | ID pesanan | 8 kali | +30 detik | pembeli tidak menerima email; tiketnya tetap ada di aplikasi |
| `kabar` | ID persetujuan | 8 kali | +1 menit | kabar acara tidak sampai |
| `langganan` | browser yang mencabut izin | 5 kali | +1 menit | dicoba lagi pada pengingat berikutnya |
| `pesanan` | ID permintaan | 50 kali | 1 detik | pembeli tetap "di antrean"; harus ditangani |
| `pengingat` | langganan dan acara | 5 kali | +1 menit | pengingat tidak sampai |
| `indeks` | ID acara | 8 kali | +30 detik | asisten memakai informasi lama ([asisten.md](asisten.md)) |

Pekerjaan berkala yang tidak memerlukan broker: melepas kursi yang tidak
dibayar, mencatat pengingat yang jatuh tempo, dan menghapus data yang
masa simpannya habis (`internal/privacy/retention.go`, setiap jam).
Mengantar `outbox` memerlukannya.

## Bila ada pesan mati

1. Lihat isinya: `tiketkampus mati etiket`.
2. Cari penyebabnya di log yang mengerjakannya (`msg="pekerjaan gagal"`, percobaan terakhir).
3. Perbaiki penyebabnya, lalu `tiketkampus mati etiket ulangi`.

Mengantar ulang aman: semua konsumen boleh menerima pesan yang sama dua
kali. Pesan yang memang rusak akan kembali ke antrean mati.

## Kabar acara

`tiketkampus kabar` mengirim acara dua minggu ke depan kepada yang
menyetujuinya. Jadwalkan seminggu sekali. Menjalankannya dua kali dalam
minggu yang sama tidak mengirim dua kali.

## Yang perlu dipantau

- log `masa simpan habis`: bila tidak pernah muncul, penghapusannya
  berhenti;
- umur baris `outbox` tertua yang belum terkirim (biasanya di bawah
  satu detik);
- jumlah pesan di setiap antrean `.mati` (seharusnya nol);
- pembayaran berstatus `refused` di basis data `bayar` yang tidak
  segera menjadi `refunded`.
