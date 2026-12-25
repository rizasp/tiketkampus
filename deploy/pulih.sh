#!/bin/sh
# Memulihkan ketiga basis data dari cadangan (docs/cadangan.md).
#   pulih.sh latihan                     tidak menyentuh produksi
#   pulih.sh sungguhan                   sampai WAL terakhir yang tiba
#   pulih.sh sungguhan '2026-12-25 10:14:00+07'
set -eu
cd "$(dirname "$0")"
cara=${1:-} waktu=${2:-}
set --
[ -z "$waktu" ] ||
    set -- --type=time "--target=$waktu" --target-action=promote
sql() { docker compose exec -T db psql -qU tiket -d tiketkampus -Atc "$1"; }

case $cara in
latihan)
    docker compose run --rm latihan "$@"
    sql "INSERT INTO backups (kind) VALUES ('latihan')"
    ;;
sungguhan)
    printf 'Isi basis data diganti. Ketik "pulihkan": ' >&2
    read -r jawab
    [ "$jawab" = pulihkan ] || exit 1
    # Akun yang dihapus sesudah titik pemulihan harus dihapus lagi
    # (Subbab 20.6). WAL terakhir sudah memuatnya, jadi daftar ini hanya
    # diperlukan ketika mundur ke waktu tertentu.
    if ! sql 'SELECT user_id FROM erasures' > hapus.txt; then
        [ -z "$waktu" ] || {
            echo 'basis data mati: pulihkan tanpa waktu lebih dulu' >&2
            exit 1
        }
    fi
    docker compose stop app worker pembayaran notifikasi db
    docker compose run --rm pulihkan "$@"
    docker compose up -d --wait db
    docker compose run --rm -T migrate hapuslagi < hapus.txt
    docker compose up -d --wait
    ./cadangan.sh # riwayat baru dimulai dari sini
    ;;
*)
    echo "pemakaian: pulih.sh latihan|sungguhan [waktu]" >&2
    exit 2
    ;;
esac
