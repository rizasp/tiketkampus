#!/bin/sh
# Memasang satu image untuk satu atau semua layanan. Satu-satunya
# perintah yang boleh dijalankan kunci SSH pipeline (docs/deploy.md).
#   ssh deploy@server semua sha256:<64 digit heksadesimal>
#   ssh deploy@server pembayaran sha256:...
set -euf
cd "$(dirname "$0")"

# shellcheck disable=SC2086 # sengaja dipecah menjadi dua kata
set -- ${SSH_ORIGINAL_COMMAND:-$*}
layanan=${1:-} digest=${2:-}
case $layanan in
semua | app | pembayaran | notifikasi) ;;
*) echo "bukan layanan: $layanan" >&2; exit 2 ;;
esac
if ! printf %s "$digest" | grep -qxE 'sha256:[0-9a-f]{64}'; then
    echo "bukan digest: $digest" >&2
    exit 2
fi
exec 9> .kunci
flock -n 9 || { echo "deploy lain sedang berjalan" >&2; exit 3; }

repo=$(cat repositori) # mis. ghcr.io/hmif/tiketkampus
touch riwayat
# Baris riwayat: waktu, layanan, digest. Baris sebelum Bab 24 hanya
# waktu dan digest, dan isinya aplikasi utama.
lama() {
    awk -v l="$1" 'NF == 2 && l == "app" { d = $2 }
        $2 == l || $2 == "semua" { d = $3 } END { print d }' riwayat
}
# versi <layanan>: digest baru bila dipilih, selain itu yang terpasang.
versi() {
    d=$(lama "$1")
    case $layanan in "$1" | semua) d=$digest ;; esac
    echo "$repo@${d:-$digest}"
}
# versi.yaml dibaca Compose bersama compose.yaml (COMPOSE_FILE di .env),
# jadi "docker compose logs" dan kawan-kawannya mengenal versi yang sama.
tulis() {
    a=$(versi app)
    cat > versi.yaml <<EOF
services: # ditulis pasang.sh
  app: { image: "$a" }
  worker: { image: "$a" }
  migrate: { image: "$a" }
  pembayaran: { image: "$(versi pembayaran)" }
  notifikasi: { image: "$(versi notifikasi)" }
EOF
}
compose() { docker compose --progress quiet "$@"; }
siapkan() {
    compose run --rm siapkan || return
    case $layanan in semua | app) compose run --rm migrate ;; esac
}
# Layanan yang image-nya tidak berubah tidak disentuh.
up() { compose up -d --wait --wait-timeout 90; }

docker pull -q "$repo@$digest"
tulis
if siapkan && up; then
    echo "$(date -u +%FT%TZ) $layanan $digest" >> riwayat
    echo "terpasang: $layanan $digest"
    exit 0
fi
case $layanan in semua) set -- app pembayaran ;; *) set -- "$layanan" ;; esac
compose logs --no-log-prefix --tail 5 "$@" >&2
if [ -n "$(lama app)" ]; then
    echo "tidak sehat, kembali ke versi sebelumnya" >&2
    layanan=tidak-ada
    tulis
    up
fi
exit 1
