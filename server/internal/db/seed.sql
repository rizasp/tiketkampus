-- Data awal untuk pengembangan. JANGAN dijalankan di produksi:
-- semua data lama dihapus lebih dulu.
TRUNCATE users, sessions, devices, events, ticket_types, orders, tickets,
    event_info, event_passages, assistant_answers,
    outbox, sent_emails, consents, erasures RESTART IDENTITY CASCADE;

-- Kata sandi (hanya untuk pengembangan!) berurutan:
-- panitia-hmif-rahasia, ukm-musik-rahasia-2027,
-- admin-tiketkampus-rahasia, rina-suka-konser-kampus
INSERT INTO users (email, name, role, password_hash) VALUES
    ('panitia@hmif.example', 'Panitia HMIF', 'organizer',
     '$argon2id$v=19$m=19456,t=2,p=1$' ||
     'vO0MV0OlktF8JbmUFl1m8g$TQF6R80Bw9NUoSg98uQ45OM+FBYQXrIiGQQNmLuQt8M'),
    ('ukm@musik.example', 'UKM Musik', 'organizer',
     '$argon2id$v=19$m=19456,t=2,p=1$' ||
     '7cE5/pkgbxi1o4GLUTdk/Q$tJsCcZrzVUqs51CVrV0oL2vtezgibDlWv4BJZiP2iyk'),
    ('admin@tiketkampus.example', 'Admin', 'admin',
     '$argon2id$v=19$m=19456,t=2,p=1$' ||
     '+Ipbwbj9TOEOZFbT7iUqmA$RRN7kXgcZLKpnxGe+WfFuZ+fS/QlnfzCoCkbtB+3XgA'),
    ('rina@mhs.example', 'Rina Wulandari', 'attendee',
     '$argon2id$v=19$m=19456,t=2,p=1$' ||
     'RfpPKTW+WnjjGIDii/yDVg$Q2oNKYNZmr7tg0DTKW02xKDbir6M/IhA3DF1n1ynZoM');

-- Tanggal acara dihitung dari hari ini (WIB) agar hanya acara 4 yang
-- sudah lewat, kapan pun seed dijalankan.
SET LOCAL TIME ZONE 'Asia/Jakarta';
INSERT INTO events (organizer_id, title, venue, starts_at,
    description, category) VALUES
    (1, 'Seminar Nasional Teknologi Web', 'Aula Timur',
     current_date + 14 + time '09:00',
     'Seminar sehari tentang arsitektur aplikasi web modern.',
     'Seminar'),
    (2, 'Konser Amal Himpunan', 'Lapangan Sipil',
     current_date + 28 + time '19:00',
     'Konser musik kampus; seluruh hasil tiket untuk beasiswa.',
     'Konser'),
    (1, 'Lokakarya Go untuk Pemula', 'Lab Komputer 2',
     current_date + 42 + time '13:00',
     'Praktik langsung membangun server HTTP dengan Go.',
     'Lokakarya'),
    (1, 'Dies Natalis Kampus', 'Aula Barat',
     current_date - 30 + time '08:00',
     'Upacara dan pameran karya mahasiswa.',
     'Upacara'),
    (2, 'Malam Akustik Kampus', 'Selasar Perpustakaan',
     current_date + 3 + time '19:30',
     'Musik akustik oleh band mahasiswa, ditutup panggung terbuka.',
     'Konser'),
    (1, 'Turnamen Futsal Antarjurusan', 'GOR Kampus',
     current_date + 5 + time '16:00',
     'Delapan tim memperebutkan piala bergilir.',
     'Olahraga'),
    (2, 'Malam Film Pendek', 'Ruang Audiovisual',
     current_date + 6 + time '19:00',
     'Tujuh film karya mahasiswa dan diskusi dengan sutradaranya.',
     'Film');

INSERT INTO ticket_types (event_id, name, price, quota) VALUES
    (1, 'Umum', 50000, 200), (1, 'Mahasiswa', 25000, 300),
    (2, 'Festival', 75000, 1000), (2, 'VIP', 250000, 50),
    (3, 'Peserta', 0, 30), (4, 'Undangan', 0, 500),
    (5, 'Reguler', 40000, 150), (6, 'Penonton', 10000, 400),
    (7, 'Reguler', 15000, 60);
UPDATE ticket_types SET sold = quota WHERE event_id = 7; -- habis

INSERT INTO event_info (event_id, position, question, answer) VALUES
    (1, 1, 'Apakah peserta mendapat sertifikat?',
     'Ya, sertifikat digital dikirim lewat email tiga hari setelah acara.'),
    (1, 2, 'Bagaimana mendapat harga mahasiswa?',
     'Tunjukkan kartu mahasiswa yang masih berlaku di meja registrasi.'),
    (2, 1, 'Bolehkah membawa minuman sendiri?',
     'Boleh, dalam botol plastik atau tumbler. Botol kaca dititipkan.'),
    (2, 2, 'Di mana tempat parkirnya?',
     'Gerbang Selatan, dibuka pukul 17.00. Motor Rp3.000, mobil Rp5.000.'),
    (2, 3, 'Apakah tersedia akses kursi roda?',
     'Ya. Jalur landai di sisi barat, dengan area khusus dekat panggung.'),
    (2, 4, 'Bisakah tiket dikembalikan?',
     'Tidak, kecuali bila konser dibatalkan panitia.'),
    (3, 1, 'Apakah peserta mendapat sertifikat?',
     'Ya, sertifikat diberikan kepada peserta yang mengikuti sampai akhir.'),
    (3, 2, 'Perlukah membawa laptop?',
     'Tidak perlu, komputer lab disediakan. Laptop sendiri boleh dibawa.'),
    (5, 1, 'Bolehkah ikut tampil?',
     'Boleh. Daftar di meja panitia sebelum pukul 20.00, satu lagu.'),
    (6, 1, 'Sepatu apa yang boleh dipakai di lapangan?',
     'Penonton tidak masuk lapangan. Pemain wajib memakai sol karet.');

-- Worker menghitung indeks pencarian asisten dari pesan ini.
INSERT INTO outbox (key, body)
    SELECT 'event.changed', jsonb_build_object('event_id', id)
    FROM events;
