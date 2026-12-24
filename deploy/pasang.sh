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

up() { # tanpa menyentuh basis data dan broker yang sedang berjalan
    export IMAGE="$repo@$1"
    compose up -d --wait --wait-timeout 90
}

export IMAGE="$repo@$digest"
compose pull app
compose run --rm migrate # gagal di sini: versi lama tetap berjalan

if up "$digest"; then
    echo "$(date -u +%FT%TZ) $digest" >> riwayat
    echo "terpasang: $digest"
    exit 0
fi
compose logs --no-log-prefix --tail 5 app >&2
if [ -n "$old" ]; then
    echo "tidak sehat, kembali ke $old" >&2
    up "$old"
fi
exit 1
