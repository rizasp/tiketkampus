#!/bin/sh
# Memasang TiketKampus di sebuah cluster: migrasi dulu, baru aplikasinya.
# LAYANAN=pembayaran (atau notifikasi) hanya mengganti satu layanan.
#   deploy/k8s/pasang.sh lokal
#   DIGEST=sha256:... IMAGE=ghcr.io/hmif/tiketkampus pasang.sh staging
set -eu
cd "$(dirname "$0")"
env=${1:?lokal atau staging}
k="kubectl -n tiket"
layanan=${LAYANAN:-semua}
isi=$(mktemp)
trap 'rm -f "$isi" "$isi.asli"' EXIT

selesai() { # tunggu siap; bila tidak, kembali ke yang sebelumnya
    $k rollout status "deployment/$1" --timeout 120s && return
    $k logs "deployment/$1" --tail 5 || true
    $k rollout undo "deployment/$1"
    $k rollout status "deployment/$1" --timeout 120s
    exit 1
}
case $layanan in
pembayaran | notifikasi)
    echo "${DIGEST:?}" | grep -qxE 'sha256:[0-9a-f]{64}'
    $k set image "deployment/$layanan" "$layanan=${IMAGE:?}@$DIGEST"
    selesai "$layanan"
    exit ;;
esac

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
    # Di luar komputer sendiri, pengelola menjalankannya satu kali.
    $k exec -i db-0 -- env BAYAR_DB_PASSWORD=lokal \
        NOTIF_DB_PASSWORD=lokal psql -q -U tiket -d tiketkampus \
        < ../layanan.sql
fi
# Job tidak dapat diubah, jadi yang lama dihapus dulu.
$k delete job migrasi --ignore-not-found
pasang -l tahap=migrasi
$k wait --for=condition=Complete job/migrasi --timeout 180s ||
    { $k logs job/migrasi --tail 5; exit 1; }

pasang
for d in pembayaran notifikasi app worker; do selesai "$d"; done
