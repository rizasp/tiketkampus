# PostgreSQL dan pgvector seperti biasa, ditambah pgBackRest. Keduanya
# harus serumah: PostgreSQL sendiri yang menyerahkan setiap potongan WAL.
FROM pgvector/pgvector:pg18
RUN apt-get update \
 && apt-get install -y --no-install-recommends pgbackrest ca-certificates \
 && rm -rf /var/lib/apt/lists/*
COPY pgbackrest.conf /etc/pgbackrest/pgbackrest.conf
COPY latihan.sh /latihan.sh
