#!/bin/sh
# Satu cadangan untuk ketiga basis data. Dipanggil cron setiap malam:
#   15 2 * * * /srv/tiketkampus/cadangan.sh
# Yang pertama sekali: cadangan.sh siapkan
set -eu
cd "$(dirname "$0")"
gudang() {
    docker compose exec -T -u postgres db pgbackrest --stanza=utama "$@"
}
if [ "${1:-}" = siapkan ]; then
    gudang stanza-create
    gudang check # mengirim satu WAL dan menunggunya tiba
fi
jenis=diff # yang berubah sejak cadangan penuh terakhir
[ "$(date +%u)" = 7 ] && jenis=full
gudang --type=$jenis backup
# Baris ini yang diawasi alert CadanganTua. Bila sesuatu di atas gagal,
# ia tidak pernah tertulis.
docker compose exec -T db psql -qU tiket -d tiketkampus \
    -c "INSERT INTO backups (kind) VALUES ('cadangan')"
gudang info
