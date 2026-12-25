# TiketKampus di Kubernetes

Satu server dengan Compose (`deploy.md`) masih cukup untuk beban kita.
Cluster dipakai bila satu server yang mati tidak boleh menghentikan
penjualan, atau bila kampus sudah mempunyai cluster untuk ditumpangi.

| Berkas | Isi |
| ------ | --- |
| `deploy/k8s/dasar/` | yang sama di semua lingkungan |
| `deploy/k8s/lokal/` | cluster di komputer sendiri, termasuk basis datanya |
| `deploy/k8s/staging/` | basis data dan broker di luar cluster |
| `deploy/k8s/cluster/` | dipasang sekali oleh pengelola cluster |
| `deploy/k8s/pasang.sh` | migrasi, lalu aplikasi, lalu tunggu siap |

## Di komputer sendiri

    kind create cluster --name kampus \
      --config deploy/k8s/cluster/kind.yaml
    kubectl apply --server-side -f https://github.com/kubernetes-sigs/gateway-api/releases/download/v1.7.1/standard-install.yaml
    kubectl apply -f deploy/k8s/cluster/kampus.yaml \
      -f deploy/k8s/cluster/gerbang.yaml \
      -f deploy/k8s/cluster/http.yaml

    docker build -t tiketkampus:lokal .
    kind load docker-image tiketkampus:lokal --name kampus
    deploy/k8s/pasang.sh lokal
    kubectl -n tiket exec -i db-0 -- psql -q -U tiket tiketkampus \
      < server/internal/db/seed.sql

Buka http://localhost:8080. Surat: `kubectl -n tiket port-forward
deploy/mailpit 8025`. Selesai: `kind delete cluster --name kampus`.

Penambahan Pod otomatis memerlukan metrics-server. Di kind, tambahkan
`--kubelet-insecure-tls` pada argumennya; jangan di cluster sungguhan.

## HTTPS di cluster sungguhan

1. Di `gerbang.yaml`, ganti `NodePort` dengan `LoadBalancer`. Arahkan DNS
   ke alamat yang diberikan penyedia.
2. Pasang cert-manager **sesudah** CRD Gateway API:

       helm install cert-manager \
         oci://quay.io/jetstack/charts/cert-manager --version v1.22.0 \
         -n cert-manager --create-namespace \
         --set crds.enabled=true --set config.gatewayAPI.enabled=true

3. Ganti kedua alamat `.example` di `https.yaml`, lalu pasang berkas itu
   sebagai ganti `http.yaml`.
4. `kubectl -n gerbang get certificate` harus `True` dalam satu menit.
   Bila tidak: `kubectl -n gerbang describe challenge`.

## Rahasia di staging

Dibuat sekali oleh pengelola, dari berkas yang tidak masuk Git:

    kubectl -n tiket create secret generic tiket-app \
      --from-env-file=tiket-app.env
    kubectl -n tiket create secret generic tiket-migrasi \
      --from-env-file=tiket-migrasi.env

`tiket-app` berisi `TIKET_DATABASE_URL` (peran `tiket_app`, dengan
`pool_max_conns=8`), `TIKET_AMQP_URL`, dan dua token antarlayanan.
Rahasia `pembayaran` dan `notifikasi` dibuat dengan cara yang sama; isinya
lihat `lokal/kustomization.yaml`. Basis data keduanya disiapkan sekali
dengan `deploy/layanan.sql`. `tiket-migrasi` berisi
`TIKET_DATABASE_URL` milik pemilik dan `TIKET_APP_DB_PASSWORD`.

Rahasia yang diganti tidak dibaca ulang oleh Pod yang sudah berjalan:
`kubectl -n tiket rollout restart deploy/app deploy/worker`.

Pipeline tidak boleh membaca Secret, tetapi boleh membuat Pod yang
memakainya. Karena itu kunci pipeline tetap harus dijaga seperti rahasia.

## Kubeconfig untuk pipeline

    kubectl -n tiket create token pipeline --duration=720h

Masukkan ke sebuah kubeconfig dan simpan sebagai rahasia `KUBECONFIG` di
environment `cluster`. Isi variabel repositori `CLUSTER` dengan `ya`.
Catat tanggal habisnya. Bila penyedia cluster mendukung OIDC dari GitHub,
pakai itu: tidak ada kunci yang perlu disimpan.

## Sebelum penjualan besar

HorizontalPodAutoscaler terlambat untuk lonjakan satu menit. Naikkan
batas bawahnya setengah jam sebelumnya, dan turunkan sesudahnya:

    kubectl -n tiket patch hpa app -p '{"spec":{"minReplicas":6}}'

Koneksi basis data: Pod app paling banyak x 8, ditambah 1 selama
penggantian, ditambah worker. (6 + 1 + 2) x 8 = 72. Pembayaran dan notifikasi masing-masing paling
banyak 3 x 4 = 12. Jumlahnya 96, di bawah `max_connections` 100 dengan
sisa yang tipis. Bila `maxReplicas` dinaikkan, hitung lagi.

## Bila ada yang salah

    kubectl -n tiket get pods
    kubectl -n tiket describe pod <nama>      # bagian Events
    kubectl -n tiket logs <nama> --previous   # sebelum dimulai ulang
    kubectl -n tiket rollout undo deploy/app

| Status | Biasanya |
| ------ | -------- |
| `ImagePullBackOff` | nama image salah, atau registry menolak |
| `CrashLoopBackOff` | program berhenti sendiri: baca log `--previous` |
| `Pending` | tidak ada node dengan cukup CPU atau memori |
| `CreateContainerConfigError` | ConfigMap atau Secret belum ada |
| `OOMKilled` | melewati `limits.memory` |

## Yang belum ada

- Cadangan bila basis datanya ditaruh di dalam cluster. Kita tidak
  menaruhnya di sana ([cadangan.md](cadangan.md)).
- Pemantauan Bab 22 di dalam cluster.
- Hitungan login gagal masih di memori setiap Pod: batasnya 5 kali untuk
  setiap Pod, bukan 5 kali seluruhnya.
