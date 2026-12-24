#!/bin/sh
# Dijalankan pipeline: menyuruh server memasang satu digest, lalu
# memeriksanya dari luar, lewat alamat yang dipakai pengguna.
#   DEPLOY_HOST DEPLOY_KEY DEPLOY_KNOWN_HOSTS SITE_URL DIGEST COMMIT
set -eu
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
umask 077
printf '%s\n' "$DEPLOY_KEY" > "$dir/key"
printf '%s\n' "$DEPLOY_KNOWN_HOSTS" > "$dir/hosts"

ssh -i "$dir/key" -p "${DEPLOY_PORT:-22}" -o BatchMode=yes \
    -o StrictHostKeyChecking=yes -o UserKnownHostsFile="$dir/hosts" \
    "deploy@$DEPLOY_HOST" "$DIGEST"

get() { curl -fsS --max-time 20 "$SITE_URL$1"; }
get /version | tee /dev/stderr | grep -q "\"$COMMIT\""
get '/api/v1/events?limit=1' | grep -q '"items"'
get /app/ | grep -q '<div id="root"'
echo "berjalan di $SITE_URL"
