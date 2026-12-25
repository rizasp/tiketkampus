# Ikut mengerjakan TiketKampus

1. `git switch main && git pull && git switch -c nama-singkat`
2. Kerjakan satu hal. Bila lebih dari dua hari, pecah.
3. Sebelum mengirim: `go test -short ./...` di `server/`, `npm test` di
   `web-react/` (sekali di awal, dan sesudah aturan pintu berubah:
   `npm run wasm`). Sisanya dikerjakan mesin.
4. Judul pull request memakai Conventional Commits, mis.
   `fix(server): tolak kunci idempoten kosong`. Judul itu menjadi pesan
   commit di `main`, karena kita memakai squash merge.
5. Tinjauan pertama paling lambat satu hari kerja.

Dengan mengirim perubahan, penulisnya setuju perubahan itu diterbitkan di
bawah lisensi MIT (`LICENSE`).
