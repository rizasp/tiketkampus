# Asisten tanya-jawab

Menjawab pertanyaan tentang acara dengan model bahasa. Jawabannya hanya
boleh berasal dari data publik: acara, jenis tiket, dan informasi
praktis yang ditulis panitia.

## Pengaturan

| Variabel | Bawaan | Arti |
| --- | --- | --- |
| `TIKET_LLM_URL` | kosong | alamat API; kosong = asisten dimatikan |
| `TIKET_LLM_KEY` | kosong | kunci API, hanya di server |
| `TIKET_LLM_MODEL` | `qwen3.5:4b` | nama model |
| `TIKET_LLM_PRICE` | 0 | harga token masuk, cache, keluar |
| `TIKET_LLM_BUDGET` | US$1 | biaya tertinggi per hari, semua pengguna |
| `TIKET_EMBED_MODEL` | `embeddinggemma` | model embedding, 768 angka |

Bila model embedding diganti, jalankan `tiketkampus indeks`.

## Data yang disimpan

- Pertanyaan, jawaban, penilaian, dan pemakaian token di tabel
  `assistant_answers`, selama 30 hari. Worker menghapusnya setiap jam,
  juga sesudah asisten dimatikan.
- Email, nomor 16 angka, dan nomor ponsel di pertanyaan ditutup sebelum
  disimpan dan sebelum dikirim (`privacy.Mask`).
- "Hapus percakapan" mengosongkan isinya saat itu juga. Barisnya tetap
  ada supaya jatah dan biaya hari itu tidak kembali.
- Yang dikirim ke penyedia model: prompt sistem, pertanyaan, empat
  tanya-jawab terakhir, dan hasil alat. Nama, email, dan nomor pengguna
  tidak ikut. Nama yang ditulis orang di pertanyaannya tetap ikut.

## Mengubah prompt atau alat

1. Ubah `prompt.txt` atau penjelasan alat, lalu naikkan `PromptVersion`.
2. Jalankan `tiketkampus evaluasi` dengan data contoh.
3. Baca setiap soal yang gagal. Soal yang goyah dijalankan beberapa kali.
4. Pertanyaan yang dinilai "Tidak membantu" menjadi calon soal baru,
   setelah data pribadinya dihapus.

## Bila ada masalah

- Penyedia mati atau anggaran habis: pengguna melihat hasil pencarian
  kata biasa. Lihat log `anggaran asisten hari ini habis`.
- Jawaban memakai informasi lama: periksa antrean `indeks.mati`.
- Mematikan asisten: kosongkan `TIKET_LLM_URL`, lalu mulai ulang server.
