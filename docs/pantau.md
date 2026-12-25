# Pemantauan

## Yang dijanjikan (SLO, 30 hari)

| Yang dirasakan pembeli | SLI | SLO |
| ---------------------- | --- | --- |
| Pesanannya dijawab | `POST /api/v1/orders` yang tidak berakhir 5xx | 99% |
| Jawabannya cepat | `POST /api/v1/orders` yang selesai dalam 500 ms | 95% |

"Tiket habis" (409) dan "terlalu sering" (429) dihitung berhasil: itu
jawaban yang benar. Yang dihitung adalah yang sampai ke server kita. Orang
yang jaringannya putus sebelum itu tidak terlihat di sini.

Bila anggaran kesalahannya habis: fitur baru ditahan dulu, dan pekerjaan
berikutnya adalah sebab kegagalan yang terbesar. Pengelola yang
memutuskan kapan fitur dilanjutkan.

## Membuka layarnya

    ssh -L 3000:localhost:3000 -L 16686:localhost:16686 pengelola@server

| Layar | Alamat | Menjawab |
| ----- | ------ | -------- |
| Grafana | `localhost:3000` | seberapa parah, sejak kapan |
| Jaeger | `localhost:16686` | di bagian mana satu request tertahan |
| Log | `docker compose logs app` | apa yang terjadi pada request itu |

Nomor trace sama di ketiganya: `X-Request-Id` di jawaban, `trace_id` di
log, dan kotak pencarian di Jaeger. Hanya 5% trace yang dikirim
(`TRACE_RATIO` di `.env`); nomornya tetap ada di log untuk semuanya.

## Bila ada peringatan

Tingkat `bangunkan` ditangani sekarang, `besok` pada jam kerja. Bila
sesudah deploy: rollback dulu ([deploy.md](deploy.md)), cari sebabnya
kemudian.

### PesananGagal

Akibat: orang tidak dapat memesan.

1. Lihat baris "Pesanan gagal" di dasbor. Sejak kapan? Bertepatan dengan
   garis versi baru?
2. `docker compose logs app --since 15m | grep '"ERROR"'`
3. Semua gagal sesudah tepat 10 detik (`context deadline exceeded`):
   basis datanya tidak menjawab. `docker compose ps db`. Batas itu
   `patience` di `server/internal/web/middleware.go`.
4. Koneksi basis data penuh atau antreannya panjang: periksa
   `docker compose ps db` dan `pg_stat_activity`.

### PesananLambat

Akibat: orang menunggu, lalu mengulang, dan bebannya bertambah.

1. Dasbor: CPU penuh, atau menunggu koneksi basis data?
2. Jaeger: cari `POST /api/v1/orders` dengan *Min Duration* 500 ms.
3. Lanjutkan dengan [kinerja.md](kinerja.md), "Bila terasa lambat".

### AnggaranMenipis

Akibat: belum darurat, tetapi janji 30 hari akan terlewati.

Kelompokkan baris ERROR tiga hari terakhir menurut `msg` dan `route`.
Kerjakan yang terbanyak.

### ServerMati

Akibat: tidak ada yang dapat membuka apa pun.

1. `docker compose ps`, lalu `docker compose logs app --tail 50`
2. `docker inspect` menyebut `OOMKilled`: memorinya habis.
3. Hidup tetapi tidak menjawab: ambil `/debug/pprof/goroutine?debug=2`
   sebelum memulainya kembali.

### AntreanMacet

Akibat: pembeli sudah membayar, tetapi e-tiketnya belum datang.

1. `docker compose ps worker notifikasi rabbitmq`, lalu log ketiganya.
2. Notifikasi hidup tetapi `connection refused`: ia menanyakan isi surat
   kepada `app` di port 8081.
3. Tidak ada yang hilang: outbox dikirim begitu semuanya pulih.

### PembayaranMati

Akibat: orang dapat memesan, tetapi tidak dapat membayar. Kursinya tetap
ditahan sampai batas waktunya.

1. `docker compose ps pembayaran`, lalu `docker compose logs pembayaran
   --tail 50`.
2. Sesudah deploy layanan ini: kembalikan layanan ini saja
   ([deploy.md](deploy.md)). Yang lain tidak perlu ikut.
3. Kabar yang ditolak selama ia mati dikirim lagi oleh gerbang.

### UangMenggantung

Akibat: uang pembeli sudah masuk, tetapi pesanannya belum lunas dan
uangnya belum dikembalikan.

1. Worker aplikasi utama hidup? Ia yang memutuskan.
2. `docker compose exec app /tiketkampus mati pembayaran`: ada pesan yang
   ditinggalkan?
3. Daftarnya: `SELECT * FROM payments WHERE status = 'received'` di basis
   data `bayar`. Cari `payment_id`-nya di Jaeger atau di log kedua
   layanan.

### PesanMati

Akibat: satu atau beberapa pekerjaan ditinggalkan sesudah semua percobaan
gagal.

1. Baca pesannya di layar RabbitMQ, antrean `.mati`. Header `traceparent`
   berisi nomor trace-nya; cari di log worker.
2. Perbaiki sebabnya, lalu pindahkan kembali ke antrean asalnya.

### CadanganTua

Akibat: belum ada, sampai server ini rusak. Label `kind` mengatakan yang
mana: `cadangan` atau `latihan` pemulihan.

1. `/srv/tiketkampus/cadangan.sh`, dan baca kesalahannya. Tempat cadangan
   penuh, kuncinya diganti, atau cron tidak lagi berjalan?
2. Untuk `latihan`: `/srv/tiketkampus/pulih.sh latihan`
   ([cadangan.md](cadangan.md)).

Angkanya baru muncul sesudah `cadangan.sh siapkan`. Periksa sekali di
Prometheus bahwa ia ada: alert atas angka yang tidak ada selalu diam.

### ArsipMacet

Akibat: setiap menit yang lewat adalah menit yang hilang bila server ini
mati sekarang. WAL juga menumpuk di disk.

1. `docker compose logs db | grep -i archive`: ditolak (kunci) atau tidak
   terjangkau (jaringan)?
2. Sesudah lebih dari 4 GB, pgBackRest membuang WAL supaya disk tidak
   penuh. Cadangan yang lama lalu terputus: jalankan `cadangan.sh` begitu
   tempatnya pulih.

### TebakanKataSandi

Akibat: ada yang mencoba kata sandi. Batas login sudah menahannya.

1. Log dengan `event` `authn_login_fail`: dari berapa alamat?
2. `authn_login_success` dari alamat yang sama: anggap akunnya bocor dan
   ikuti [insiden.md](insiden.md).

## Yang tidak terlihat

- Pemantaunya berada di server yang sama. Bila servernya mati, tidak ada
  yang mengirim peringatan. `.github/workflows/jaga.yml` memeriksa dari
  luar tiap setengah jam. Selama penjualan, pakai juga layanan pemeriksa
  yang membuka `/healthz` tiap menit.
- Halaman publik yang dijawab CDN tidak sampai ke server, jadi tidak
  tercatat di sini.
- Penjualan besar selesai dalam satu menit, lebih cepat daripada
  peringatan mana pun. Pada hari itu harus ada orang di depan dasbor.
