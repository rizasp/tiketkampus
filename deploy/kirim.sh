#!/bin/sh
# Dijalankan pipeline: menyuruh server memasang satu digest, lalu
# memeriksanya dari luar, lewat alamat yang dipakai pengguna.
#   DEPLOY_HOST DEPLOY_KEY DEPLOY_KNOWN_HOSTS SITE_URL
#   LAYANAN DIGEST COMMIT
set -eu
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
umask 077
printf '%s\n' "$DEPLOY_KEY" > "$dir/key"
printf '%s\n' "$DEPLOY_KNOWN_HOSTS" > "$dir/hosts"

ssh -i "$dir/key" -p "${DEPLOY_PORT:-22}" -o BatchMode=yes \
    -o StrictHostKeyChecking=yes -o UserKnownHostsFile="$dir/hosts" \
    "deploy@$DEPLOY_HOST" "$LAYANAN $DIGEST"

get() { curl -fsS --max-time 20 "$SITE_URL$1"; }
case $LAYANAN in semua | app)
    get /version | tee /dev/stderr | grep -q "\"$COMMIT\"" ;;
esac
# Webhook tanpa tanda tangan ditolak layanan pembayaran: 403.
curl -s --max-time 20 -o /dev/null -w '%{http_code}' -X POST \
    "$SITE_URL/api/v1/payments/webhook" | grep -qx 403
get '/api/v1/events?limit=1' | grep -q '"items"'
get /app/ | grep -q '<div id="root"'
echo "berjalan di $SITE_URL"
