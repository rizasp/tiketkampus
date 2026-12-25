#!/bin/sh
# Memulihkan cadangan terbaru ke folder sementara, lalu memeriksa isinya.
# Dijalankan "pulih.sh latihan" di container yang dibuang sesudahnya.
set -eu
data=/tmp/latihan
sql() { psql -X -h /tmp -U tiket -d "$1" -Atc "$2"; }

pgbackrest --stanza=utama --pg1-path=$data \
    --log-level-console=error restore "$@"
# Latihan tidak boleh mengirim WAL ke tempat cadangan yang asli.
pg_ctl -D $data -w -t 600 -l /tmp/log start -o "-c archive_mode=off \
    -c listen_addresses='' -c unix_socket_directories=/tmp" > /dev/null ||
    { tail -5 /tmp/log >&2; exit 1; }
until [ "$(sql tiketkampus 'SELECT pg_is_in_recovery()')" = f ]; do
    sleep 1
done

pg_amcheck --install-missing -h /tmp -U tiket --all --exclude-database=template0
echo "pesanan terbaru: $(sql tiketkampus \
    'SELECT max(created_at) FROM orders')"
for t in tiketkampus:users tiketkampus:orders tiketkampus:tickets \
    bayar:payments; do
    echo "$t $(sql "${t%:*}" "SELECT count(*) FROM ${t#*:}")"
done
# Uang yang diterima harus punya pesanan lunas di basis data tetangganya.
sql bayar "SELECT order_id FROM payments WHERE status = 'accepted'" |
    sort > /tmp/uang
sql tiketkampus "SELECT id FROM orders WHERE status = 'paid'" |
    sort > /tmp/lunas
yatim=$(comm -23 /tmp/uang /tmp/lunas | wc -l)
echo "uang tanpa pesanan lunas: $yatim"
test "$yatim" -eq 0
