# Data pribadi di TiketKampus

Rekam kegiatan pemrosesan (Pasal 31 UU PDP, Pasal 74 PP 33/2026). Tabel
di bawah dicetak oleh `tiketkampus inventaris` dari
`server/internal/privacy/inventory.go`; test membandingkannya dengan
skema basis data dan dengan berkas ini.

- Pengendali: Panitia HMIF. Kontak: `TIKET_PRIVACY_CONTACT`.
- Subjek data: pembeli tiket dan panitia acara.
- Data spesifik: tidak dikumpulkan dengan sengaja. Pembeli yang belum
  berusia 18 tahun mungkin ada, lihat [dpia.md](dpia.md).

## Di basis data

| Tabel | Data pribadi | Tujuan | Dasar | Disimpan |
| --- | --- | --- | --- | --- |
| `assistant_answers` | conversation_id, user_id, question, answer, rating, created_at | menjawab dan memperbaiki asisten | kepentingan sah | 30 hari |
| `check_ins` | ticket_id, gate, user_id, scanned_at | satu tiket untuk satu orang | kontrak | 30 hari sesudah acara |
| `consents` | id, user_id, purpose, notice, granted_at, withdrawn_at | bukti persetujuan | kewajiban hukum | 1 tahun sesudah ditarik, atau sampai akun dihapus |
| `devices` | device_hash, user_id, created_at | melindungi login | kepentingan sah | 180 hari |
| `erasures` | user_id, erased_at | menghapus lagi sesudah pemulihan | kewajiban hukum | 60 hari |
| `events` | organizer_id | menerbitkan acara | kontrak | selama acara diterbitkan |
| `order_requests` | id, user_id, ticket_type_id, quantity, idempotency_key, state, problem, order_id, created_at | antrean penjualan | kontrak | 30 hari |
| `orders` | user_id, idempotency_key, request_hash | menjual tiket | kontrak | 1 tahun sesudah acara, lalu dilepas dari orangnya |
| `outbox` | body | mengantar pekerjaan | kontrak | 7 hari |
| `payments` | id | pembukuan | kewajiban hukum | selama pembukuan wajib disimpan |
| `push_subscriptions` | endpoint, user_id, p256dh, auth, lang, created_at | pengingat acara | persetujuan | sampai dimatikan |
| `reminders` | user_id, event_id, claimed_at | tidak mengingatkan dua kali | persetujuan | 7 hari sesudah acara |
| `sessions` | token_hash, user_id, created_at, last_seen_at, expires_at | tetap masuk | kontrak | 7 hari |
| `tickets` | code | masuk acara | kontrak | 1 tahun sesudah acara |
| `users` | id, email, name, role, password_hash, created_at | akun | kontrak | selama akun ada |

## Di luar basis data ini

| Tempat | Data pribadi | Dasar | Disimpan |
| --- | --- | --- | --- |
| Layanan pembayaran (`bayar`) | nomor pembayaran | kewajiban hukum | selama pembukuan wajib disimpan |
| Layanan notifikasi (`notif`) | alamat push yang dicabut, di outbox | persetujuan | 7 hari |
| Log aplikasi | alamat IP, nomor akun, nama samaran email | kepentingan sah | 30 hari (`deploy/journald.conf`) |
| Redis | nomor akun dan alamat IP di kunci batas laju | kepentingan sah | paling lama satu jam |
| Browser pengguna | keranjang, salinan e-tiket | kontrak | sampai keluar |
| Ponsel petugas pintu | kode tiket yang masuk atau batal, tanpa nama | kontrak | sampai keluar |
| Antrean RabbitMQ | alamat push | persetujuan | sampai diantar; antrean `.mati` dikosongkan tiap bulan |
| Cadangan basis data | semua di atas | kepentingan sah | 35 hari, terenkripsi ([cadangan.md](cadangan.md)) |

Trace tidak memuat data pribadi: spannya hanya menyebut pola rute
(`/events/{id}`) dan teks SQL tanpa parameternya.

## Penerima

| Penerima | Yang diterima | Peran | Di luar Indonesia |
| --- | --- | --- | --- |
| Gerbang pembayaran | nomor pesanan, jumlah | pengendali sendiri | tidak |
| Penyimpan cadangan | berkas terenkripsi | prosesor | tergantung penyedia |
| Server surat | nama, email, e-tiket | prosesor | tergantung penyedia |
| Layanan push browser | alamat push, isi terenkripsi | pengendali sendiri | ya |
| Penyedia model bahasa | pertanyaan yang sudah disamarkan | prosesor | tergantung penyedia |

Sebelum menambah penerima: perjanjian tertulis dengan prosesor, baris
baru di tabel ini, dan versi baru pemberitahuan di `/privasi`.
