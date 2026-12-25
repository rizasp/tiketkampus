#!/bin/sh
# Memasang satu image di server ini. Satu-satunya perintah yang boleh
# dijalankan kunci SSH milik pipeline (lihat docs/deploy.md).
#   ssh deploy@server sha256:<64 digit heksadesimal>
set -eu
cd "$(dirname "$0")"

digest=${SSH_ORIGINAL_COMMAND:-${1:-}}
if ! printf %s "$digest" | grep -qxE 'sha256:[0-9a-f]{64}'; then
    echo "bukan digest: $digest" >&2
    exit 2
fi
exec 9> .kunci
flock -n 9 || { echo "deploy lain sedang berjalan" >&2; exit 3; }

repo=$(cat repositori) # mis. ghcr.io/hmif/tiketkampus
old=$(tail -n 1 riwayat 2>/dev/null | cut -d ' ' -f 2)
compose() { docker compose --progress quiet "$@"; }

# versi.yaml dibaca Compose bersama compose.yaml (COMPOSE_FILE di .env),
# jadi "docker compose logs" yang diketik orang mengenal versi yang sama.
tulis() {
    cat > versi.yaml <<EOF
services: # ditulis pasang.sh
  app: &versi { image: "$repo@$1" }
  worker: *versi
  migrate: *versi
EOF
}
# Tanpa menyentuh basis data dan broker yang sedang berjalan.
up() { compose up -d --wait --wait-timeout 90; }

docker pull -q "$repo@$digest"
tulis "$digest"
# Bila migrasinya gagal, versi lama tetap berjalan.
if compose run --rm migrate && up; then
    echo "$(date -u +%FT%TZ) $digest" >> riwayat
    echo "terpasang: $digest"
    exit 0
fi
compose logs --no-log-prefix --tail 5 app >&2
if [ -n "$old" ]; then
    echo "gagal, kembali ke $old" >&2
    tulis "$old"
    up
fi
exit 1
