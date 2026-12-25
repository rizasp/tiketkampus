#!/bin/sh
# Memasang TiketKampus di sebuah cluster: migrasi dulu, baru aplikasinya.
#   deploy/k8s/pasang.sh lokal
#   DIGEST=sha256:... IMAGE=ghcr.io/hmif/tiketkampus pasang.sh staging
set -eu
cd "$(dirname "$0")"
env=${1:?lokal atau staging}
k="kubectl -n tiket"
isi=$(mktemp)
trap 'rm -f "$isi" "$isi.asli"' EXIT

kubectl kustomize "$env" > "$isi.asli"
if [ "$env" = lokal ]; then
    cp "$isi.asli" "$isi"
else # image diganti di hasilnya, bukan di berkas yang masuk Git
    echo "${DIGEST:?}" | grep -qxE 'sha256:[0-9a-f]{64}'
    sed "s|image: ghcr.io/.*|image: ${IMAGE:?}@$DIGEST|" "$isi.asli" > "$isi"
fi
pasang() { $k apply -f "$isi" "$@"; }

if [ "$env" = lokal ]; then # basis data dan kawan-kawan
    pasang -l tahap=layanan
    $k rollout status statefulset/db --timeout 120s
fi
# Job tidak dapat diubah, jadi yang lama dihapus dulu.
$k delete job migrasi --ignore-not-found
pasang -l tahap=migrasi
$k wait --for=condition=Complete job/migrasi --timeout 180s ||
    { $k logs job/migrasi --tail 5; exit 1; }

pasang
if ! $k rollout status deployment/app --timeout 120s; then
    $k logs deployment/app --tail 5 || true
    $k rollout undo deployment/app
    $k rollout status deployment/app --timeout 120s
    exit 1
fi
$k rollout status deployment/worker --timeout 120s
