# Uji beban

Menjalankan seluruh aplikasi di satu komputer dengan Docker, lalu
mengirim 5.000 pembeli dalam satu menit. **Jangan jalankan terhadap
staging bersama atau produksi**: `data.sql` menolak basis data yang
berisi pengguna sungguhan, tetapi k6 tidak tahu siapa yang diserangnya.

Butuh sedikitnya empat core. Dari folder `deploy/`, dengan `.env` yang
memakai `SITE=http://localhost` dan `app.env`:

    export IMAGE=tiketkampus:uji
    docker build -t $IMAGE ..
    dc="docker compose -f compose.yaml -f ../uji-beban/compose.yaml"
    sql="$dc exec -T db psql -U tiket tiketkampus"

    $dc run --rm siapkan
    $dc run --rm migrate
    $dc run --rm -e TIKET_ENV=development migrate seed
    $sql < ../uji-beban/data.sql
    $dc up -d --wait

Setiap pengukuran dimulai dari keadaan yang sama:

    $sql < ../uji-beban/ulang.sql
    docker run --rm --network tiketkampus_default --cpuset-cpus 3 \
      --ulimit nofile=20000 -v $PWD/../uji-beban:/uji:ro \
      grafana/k6:2.4.0 run -e MASUK=0 /uji/war.js

k6 berjalan di jaringan Compose, bukan lewat `localhost`. Port yang
dibuka Docker di `localhost` dilayani proses `docker-proxy`, dan proses
itulah yang lebih dulu tumbang pada percobaan pertama.

Untuk mengukur lewat CDN tiruan, nyalakan `$dc --profile cdn up -d
--wait` dan tambahkan `-e URL=http://cdn` pada perintah k6. Header
`X-Cache` menyebut dari mana jawabannya datang. Kosongkan salinannya di
antara dua pengukuran: `$dc --profile cdn restart cdn`.

| Berkas | Isi |
| ------ | --- |
| `war.js` | War tiket; `MASUK` = bagian pembeli yang belum masuk |
| `batas.js` | Laju tetap, untuk mencari batas satu jenis request |
| `terberat.sql` | Query yang paling banyak memakan waktu |
| `cdn/nginx.conf` | CDN tiruan |
| `../server/cmd/penonton` | Orang yang membuka halaman dan menunggu |

Profil diambil dari dalam container `app` selagi beban berjalan:

    docker run --rm --network container:tiketkampus-app-1 \
      curlimages/curl -s -o - \
      'http://127.0.0.1:6060/debug/pprof/profile?seconds=10' > cpu.prof
    go tool pprof -http=: cpu.prof
