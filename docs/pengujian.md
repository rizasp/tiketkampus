# Strategi pengujian

| Lapisan | Yang dijaga | Letak | Perintah |
| ------- | ----------- | ----- | -------- |
| Unit | aturan murni: kuota, masukan, tanda tangan | `server/internal/*/*_test.go` | `go test -short ./...` |
| Integrasi | SQL, kunci baris, broker, S3 | berkas yang memakai `testenv` | `go test ./...` |
| Kontrak | setiap janji `openapi.yaml` pernah diuji | `internal/web/*_test.go` | `go test ./internal/web` |
| Komponen | layar, fokus, pesan kesalahan | `web-react/test/` | `npm test` |
| WebAssembly | aturan pintu sebagai `.wasm` | `internal/pass`, `internal/scan` | lihat job `server` di `ci.yml` |
| End-to-end | pemesanan dan pintu masuk, tiga browser | `e2e/*.spec.ts` | `npm test` di `e2e/` |

## Aturan

- Test yang gagal kadang-kadang diperbaiki atau dihapus pada hari itu.
  Tidak ada `retries`.
- Test yang membutuhkan Docker gagal bila Docker tidak ada. Melewatinya
  harus diminta dengan `-short`.
- Setiap test membuat datanya sendiri.
- Bug yang sampai ke pengguna mendapat test yang gagal lebih dulu, di
  lapisan terendah yang dapat menangkapnya.
- Gambar acuan hanya diperbarui di image Playwright resmi, dan
  perubahannya dilihat orang.

## Yang tidak diuji di sini

- Asisten: mutunya diukur `tiketkampus evaluasi`, bukan test.
- Kinerja di bawah beban: diukur dengan `uji-beban/`, lihat
  [kinerja.md](kinerja.md).
- Gerbang pembayaran sungguhan.
- Kamera ponsel sungguhan, terutama di tempat gelap: gladi resik di
  [pintu.md](pintu.md).
- Pembaca layar dan Safari di iPhone sungguhan: diperiksa dengan tangan.
