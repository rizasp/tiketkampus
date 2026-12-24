# Pekerjaan di latar belakang

Dijalankan oleh `tiketkampus worker`. Server hanya menulis ke tabel
`outbox` dan tidak mengenal broker.

| Antrean | Isi pesan | Pengulangan | Jeda | Bila tetap gagal |
| --- | --- | --- | --- | --- |
| `etiket` | ID pesanan | 8 kali | +30 detik | pembeli tidak menerima email; tiketnya tetap ada di aplikasi |
| `pesanan` | ID permintaan | 50 kali | 1 detik | pembeli tetap "di antrean"; harus ditangani |
| `pengingat` | langganan dan acara | 5 kali | +1 menit | pengingat tidak sampai |
| `indeks` | ID acara | 8 kali | +30 detik | asisten memakai informasi lama ([asisten.md](asisten.md)) |

Pekerjaan berkala yang tidak memerlukan broker: melepas kursi yang tidak
dibayar, mencatat pengingat yang jatuh tempo, dan menghapus data yang
masa simpannya habis (`internal/privacy/retention.go`, setiap jam).
Mengantar `outbox` memerlukannya.

## Bila ada pesan mati

1. Lihat isinya: `tiketkampus mati etiket`.
2. Cari penyebabnya di log worker (`msg="pekerjaan gagal"`, percobaan terakhir).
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
- pembayaran berstatus `refund` yang belum dikembalikan.
