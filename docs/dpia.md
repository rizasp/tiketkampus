# Penilaian dampak pelindungan data pribadi (DPIA)

Ditulis pada langkah 15 (Bab 20). Ditinjau lagi bila ada tujuan baru,
penerima baru, atau jenis data baru, dan paling sedikit setahun sekali.

- Pengendali: Panitia HMIF. Penulis: tim pengembang TiketKampus.
- Isi dan masa simpan data: [data-pribadi.md](data-pribadi.md).
- Ancaman teknis: [ancaman.md](ancaman.md).

## Apakah wajib?

| Kriteria (Pasal 34 UU PDP) | TiketKampus |
| --- | --- |
| Keputusan otomatis yang berakibat hukum | tidak |
| Data spesifik | tidak sengaja; anak mungkin membeli |
| Skala besar | ribuan orang per acara |
| Penilaian, penskoran, pemantauan | tidak |
| Mencocokkan kelompok data | tidak |
| Teknologi baru | ya: asisten dengan model bahasa |
| Membatasi pelaksanaan hak | tidak |

Satu "ya" sudah cukup, jadi dokumen ini dibuat.

## Perlu dan sebanding?

| Data | Dapatkah tanpa ini? | Keputusan |
| --- | --- | --- |
| Nama | tidak: panitia mencocokkan di pintu | disimpan |
| Email | tidak: e-tiket dan masuk kembali | disimpan |
| Nomor ponsel, NIM, tanggal lahir | ya | tidak diminta |
| Alamat IP | tidak: batas percobaan login | 30 hari di log |
| Pertanyaan ke asisten | sebagian | disamarkan, 30 hari |

## Risiko

Kemungkinan (K) dan dampak (D) bagi orangnya, bukan bagi panitia, dari 1
sampai 3. Sisa adalah K x D sesudah penanganan.

| No | Risiko bagi orangnya | K | D | Penanganan | Sisa |
| -- | --- | - | - | --- | - |
| 1 | Daftar pembeli bocor, lalu mereka ditipu | 2 | 3 | matriks akses, `tiket_app`, retensi 1 tahun | 3 |
| 2 | Pertanyaan pribadi sampai ke penyedia model | 3 | 2 | `Mask`, tanpa nama dan email, 30 hari | 2 |
| 3 | Akun dihapus oleh orang yang meminjam laptop | 2 | 2 | kata sandi diminta lagi | 2 |
| 4 | Data yang sudah dihapus kembali dari cadangan | 2 | 2 | `erasures`, `hapuslagi` | 1 |
| 5 | Email pembeli tertulis di log | 3 | 2 | `MaskAttr` | 1 |
| 6 | Anak membeli tanpa izin wali | 2 | 2 | hanya kalimat di `/privasi` | 4 |
| 7 | Jam kedatangan seseorang di acara diketahui orang lain | 1 | 2 | ponsel petugas hanya memuat kode, 30 hari | 1 |

## Diterima untuk sementara

- Risiko 6: umur tidak ditanyakan, dan menanyakannya menambah data.
  Keputusan pengelola diperlukan sebelum ada acara untuk siswa.
- Akun yang bertahun-tahun tidak dipakai belum dihapus sendiri.
- Pesanan yang sudah dilepas masih dapat dikaitkan kembali oleh orang
  yang juga memegang catatan gerbang pembayaran.
- Orang tidak diberi tahu satu per satu ketika masa simpannya habis;
  jadwalnya tertulis di `/privasi`.

## Persetujuan

| Peran | Nama | Tanggal | Keputusan |
| --- | --- | --- | --- |
| Penanggung jawab acara | | | |
| Pejabat atau petugas PDP kampus | | | |
