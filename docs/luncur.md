# Daftar periksa peluncuran

Yang dapat diperiksa mesin ada di `server/cmd/luncur`, dan diulang tiap
setengah jam oleh `.github/workflows/jaga.yml`:

    go run ./cmd/luncur https://tiket.kampus.example

Yang di bawah ini memerlukan orang. Setiap baris mempunyai satu nama dan
satu tanggal. "Belum" adalah jawaban yang sah, bila ditulis akibatnya.

## Hukum dan izin

- [ ] Terdaftar sebagai PSE, atau bagian hukum kampus menyatakan tertulis
      mengapa tidak perlu.
- [ ] `/privasi` sesuai dengan `data-pribadi.md`, dan kontaknya dijawab
      orang.
- [ ] Domain terdaftar atas nama lembaga, bukan mahasiswa yang akan lulus.
      Perpanjangan otomatis menyala.

## Data

- [ ] `pulih.sh latihan` berhasil di server produksi ini.
- [ ] Satu orang selain pemasangnya pernah memulihkan ke server kosong.
- [ ] Rahasia ada di brankas yang dapat dibuka dua orang.

## Pemakaian

- [ ] Memesan sampai menerima e-tiket di HP murah, dengan jaringan
      seluler, dan dengan uang sungguhan sebesar satu tiket.
- [ ] Gladi pintu masuk dengan ponsel petugas dan mode pesawat
      ([pintu.md](pintu.md)).
- [ ] Alur yang sama hanya dengan keyboard, dan dengan pembaca layar
      ([aksesibilitas.md](aksesibilitas.md)).
- [ ] Uji beban sebesar penjualan terbesar yang direncanakan
      ([kinerja.md](kinerja.md)).

## Operasi

- [ ] Alert percobaan sampai ke dua orang ([pantau.md](pantau.md)).
- [ ] Rollback pernah dijalankan di produksi, bukan hanya di staging.
- [ ] `JAGA_URL` terisi, dan surat gagalnya dibaca.
- [ ] Batas tagihan dan pemberitahuan biaya menyala di setiap penyedia.
- [ ] Ada orang yang ditunjuk untuk hari peluncuran, dan pengganti.

## Etika

- [ ] Tidak ada hitungan mundur palsu, biaya tersembunyi, atau persetujuan
      yang sudah tercentang.
- [ ] Yang belum selesai ditulis di sini, dan panitia mengetahuinya.

## Pencarian

- [ ] `TIKET_INDEX=1` hanya di produksi.
- [ ] Situs didaftarkan di Google Search Console dan sitemap-nya dikirim.
