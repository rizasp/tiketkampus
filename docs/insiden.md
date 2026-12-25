# Bila data pribadi bocor

Berlaku juga bila data hilang, rusak, atau diubah tanpa hak. Jangan
menunggu pasti: buka catatan insiden begitu ada dugaan yang wajar.

## Siapa

| Peran | Tugas |
| --- | --- |
| Pemimpin insiden | memutuskan, mencatat waktu, satu suara keluar |
| Teknis | menghentikan, mengamankan bukti, menghitung |
| Komunikasi | menulis kepada orang yang terkena dan lembaga |

Nama dan nomor telepon ada di grup pengurus, bukan di repositori publik.

## Tenggat

Jam 0 adalah ketika kita tahu, atau sepatutnya tahu. Paling lambat jam
72, pemberitahuan tertulis sampai kepada setiap orang yang terkena dan
kepada lembaga PDP (sebelum lembaga terbentuk: Komdigi).

| Jam | Yang harus selesai |
| --- | --- |
| 0 | catatan dibuka; pemimpin ditunjuk |
| 4 | kebocoran dihentikan; log dan cadangan disalin |
| 24 | siapa dan data apa yang terkena sudah diperkirakan |
| 48 | rancangan pemberitahuan disetujui |
| 72 | terkirim, walaupun penyelidikannya belum selesai |

## Menghentikan

1. Salin bukti dulu. Log dihapus sendiri sesudah 30 hari:
   `journalctl CONTAINER_NAME=tiketkampus-app-1 -o cat > app.jsonl`
2. Tutup jalannya: rollback ([deploy.md](deploy.md)), atau matikan
   fiturnya.
3. Ganti rahasia yang mungkin terbaca di `.env`, lalu mulai ulang.
4. Bila sesi mungkin terbaca, keluarkan semua orang:
   `DELETE FROM sessions;` sebagai pemilik basis data.

## Menghitung yang terkena

Setiap baris `msg=request` memuat alamat IP, alamat halaman, dan kode
status. Ambil nomor pesanan yang dijawab 200 kepada alamat pelaku, lalu
cari pemiliknya di basis data. Contohnya ada di
`contoh/06-terdampak`. Bila ragu apakah seseorang terkena, anggap
terkena.

## Isi pemberitahuan (Pasal 46 UU PDP)

> Subjek: Data pesananmu terbaca orang lain
>
> Pada [tanggal, jam] kami mengetahui bahwa [apa yang terjadi]. Data
> yang terbaca: [daftar]. Yang tidak terbaca: [kata sandi, ...].
>
> Yang sudah kami lakukan: [ditutup pukul ..., ...].
>
> Yang sebaiknya kamu lakukan: [satu atau dua hal]. Kami tidak pernah
> meminta kata sandi atau kode OTP.
>
> Pertanyaan: [kontak yang dijaga orang].

Jangan menulis "diduga" untuk hal yang sudah pasti, dan jangan memakai
email kabar acara untuk ini.

## Memulihkan dari cadangan

Cadangan lebih tua daripada sebagian penghapusan akun. Tanpa langkah 1
dan 3, orang yang sudah menghapus akunnya hidup kembali.

1. Sebelum memulihkan, simpan daftarnya:
   `psql -Atc "SELECT user_id FROM erasures" > hapus.txt`
2. Pulihkan basis data ([cadangan.md](cadangan.md)).
3. Sebelum membuka situs: `tiketkampus hapuslagi < hapus.txt`

`deploy/pulih.sh sungguhan` mengerjakan ketiganya.

## Sesudahnya

Catat semua insiden, juga yang tidak perlu diberitahukan: apa yang
terjadi, akibatnya, dan perbaikannya. Tambahkan test yang gagal bila
celah yang sama muncul lagi.
