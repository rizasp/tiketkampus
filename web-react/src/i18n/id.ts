export const id = {
  app: {
    skip: "Langsung ke isi", nav: "Utama", events: "Acara",
    cart: (n: number) => n > 0 ? `Keranjang (${n})` : "Keranjang",
    assistant: "Tanya", tickets: "Tiket saya",
    login: "Masuk", logout: "Keluar", account: "Akun", privacy: "Privasi",
    language: "Bahasa", loading: "Memuat...", retry: "Coba lagi",
    footer: "Dikelola Panitia HMIF",
    update: "Versi baru aplikasi sudah siap.", reload: "Muat ulang",
  },
  list: {
    title: "Acara mendatang", search: "Cari acara", category: "Kategori",
    all: "Semua kategori", found: (n: number) => `${n} acara`,
    none: "Tidak ada acara yang cocok.",
  },
  event: {
    back: "Semua acara", about: "Tentang acara", info: "Info dari panitia",
    order: "Pesan tiket",
    types: "Jenis tiket", quantity: "Jumlah", add: "Tambah ke keranjang",
    limit: (max: number) => `Paling banyak ${max} tiket per pesanan.`,
    closed: "Penjualan tiket belum dibuka.",
    left: (n: number) => n === 0 ? "habis" : `sisa ${n}`,
    changed: (name: string, left: number) => left === 0
      ? `Tiket ${name} baru saja habis. Pilih jenis lain.`
      : `Tiket ${name} tinggal ${left}. Jumlahnya disesuaikan.`,
    poster: (title: string) => `Poster ${title}`,
  },
  assistant: {
    title: "Tanya asisten", question: "Pertanyaan", send: "Tanya",
    stop: "Berhenti", thinking: "Asisten sedang menjawab...",
    intro: "Tanyakan jadwal, harga, atau info acara. Misalnya: acara "
      + "musik minggu ini yang masih ada tiketnya?",
    privacy: "Dijawab oleh AI. Jangan menulis data pribadi. Pertanyaan "
      + "disimpan 30 hari untuk memperbaiki asisten.",
    searching: { events: "Mencari acara...", info: "Membaca info panitia..." },
    sources: "Sumber:", notice: "Jawaban AI dapat keliru.",
    helpful: "Membantu", unhelpful: "Tidak membantu",
    fallback: "Asisten sedang tidak tersedia. Ini hasil pencarian biasa.",
    nothing: "Asisten sedang tidak tersedia, dan pencarian biasa tidak "
      + "menemukan apa pun.",
    stopped: "Dihentikan.", cut: "Jawabannya terpotong.",
    failed: "Jawabannya terputus. Coba tanyakan lagi.",
    forget: "Hapus percakapan", forgotten: "Percakapan dihapus.",
  },
  price: {
    free: "Gratis", soldOut: "Habis",
    from: (money: string) => `mulai ${money}`,
  },
  cart: {
    title: "Keranjang", empty: "Keranjang masih kosong.",
    browse: "Lihat acara", remove: "Hapus",
    removeItem: (name: string) => `Hapus ${name}`,
    quantityOf: (name: string) => `Jumlah ${name}`,
    gone: "Tiket ini tidak lagi dijual.",
    newTotal: (money: string) => `Total sekarang ${money}.`,
    removed: (name: string, money: string) =>
      `${name} dihapus. Total sekarang ${money}.`,
    total: "Total", next: "Lanjut ke pemesanan",
  },
  checkout: {
    title: "Periksa pesanan", as: (name: string) => `Pemesan: ${name}`,
    submit: "Pesan sekarang", sending: "Memesan...",
    done: "Pesanan berhasil",
    success: (n: number) => `${n} pesanan berhasil dibuat.`,
    partial: (n: number) => `${n} pesanan belum berhasil.`,
    toTickets: "Bayar dan lihat tiket",
    queued: (n: number) => `Kamu di antrean nomor ${n}.`,
    queueHelp: "Halaman ini memperbarui diri. Bila ditutup, giliranmu "
      + "tetap berjalan dan hasilnya ada di Tiket saya.",
  },
  login: {
    title: "Masuk", email: "Email", password: "Kata sandi",
    submit: "Masuk", wrong: "Email atau kata sandi salah.",
    required: "Wajib diisi.",
  },
  account: {
    title: "Akun", name: "Nama", save: "Simpan nama", saved: "Nama disimpan.",
    newsletter: "Kabar acara",
    newsletterAsk: "Kirimi saya email berisi acara dua minggu ke depan, "
      + "paling banyak sekali seminggu.",
    newsletterHelp: "Tidak memengaruhi pembelian tiket. Dapat dimatikan "
      + "di sini atau dari setiap emailnya.",
    on: "Kabar acara dinyalakan.", off: "Kabar acara dimatikan.",
    data: "Unduh data saya",
    dataHelp: "Satu berkas JSON berisi semua yang kami simpan tentangmu.",
    download: "Unduh", downloaded: "Data sudah diunduh.",
    password: "Kata sandi", wrong: "Kata sandi salah.",
    erase: "Hapus akun",
    eraseHelp: "Nama, email, pesanan, dan pertanyaanmu dihapus sekarang "
      + "juga dan tidak dapat dikembalikan. Pesanan yang belum dibayar "
      + "dibatalkan.",
    eraseTickets: "Tiket yang sudah lunas tetap berlaku, tetapi hanya "
      + "ada di emailmu. Simpan email itu, karena kami tidak dapat "
      + "mengirimnya lagi atau mengabarimu bila acaranya berubah.",
    eraseConfirm: "Hapus untuk selamanya", keep: "Tidak jadi",
    erased: "Akun sudah dihapus",
    erasedText: "Data pribadimu sudah dihapus dari TiketKampus. Salinan "
      + "cadangan ikut habis dalam 35 hari. Simpan alamat ini bila masih "
      + "ada pertanyaan.",
  },
  tickets: {
    title: "Tiket saya", empty: "Belum ada pesanan.", more: "Muat lagi",
    cancel: "Batalkan pesanan", keep: "Tidak jadi",
    confirm: (title: string) => `Batalkan pesanan untuk ${title}?`,
    warning: "Tiketnya dilepas dan dapat dibeli orang lain.",
    cancelled: (title: string) => `Pesanan ${title} dibatalkan.`,
    codes: "Kode e-tiket", pay: "Bayar",
    payBefore: (time: string) => `Bayar sebelum ${time}.`,
    paid: (title: string) => `Pesanan ${title} lunas. E-tiketnya terbit.`,
    count: (n: number, type: string) => `${n} tiket ${type}`,
  },
  deadline: {
    title: "Waktu membayar hampir habis",
    text: (title: string, time: string) =>
      `Pesanan ${title} dilepas ${time}.`,
    extend: "Tambah 10 menit", pay: "Bayar sekarang", close: "Tutup",
    extended: (time: string) => `Batas waktu baru: ${time}.`,
  },
  saved: {
    notice: (name: string, time: string) => `Server belum dapat dihubungi. `
      + `Ini salinan tiket ${name} yang disimpan ${time}.`,
  },
  reminders: {
    title: "Pengingat acara",
    off: "Terima notifikasi sehari sebelum acara dimulai.",
    on: "Pengingat aktif di perangkat ini.",
    denied: "Notifikasi diblokir. Izinkan lewat pengaturan browser.",
    install: "Di iPhone, tambahkan TiketKampus ke layar utama dulu.",
    start: "Ingatkan saya", stop: "Matikan pengingat",
  },
  gate: {
    title: "Pintu masuk", open: "Buka pintu masuk",
    back: "Kembali ke halaman acara", name: "Nama pintu", main: "Utama",
    camera: "Gambar kamera", start: "Nyalakan kamera",
    stop: "Matikan kamera", ready: "Arahkan kamera ke kode QR e-tiket.",
    noCamera: "Kamera tidak dapat dipakai. Izinkan di pengaturan browser, "
      + "ambil foto kodenya, atau ketik kodenya.",
    typed: "Kode di bawah QR", check: "Periksa", photo: "Foto kode QR",
    tally: "Jumlah masuk",
    inside: (n: number, issued: number) => `${n} dari ${issued} sudah masuk`,
    waiting: (n: number) => `${n} belum terkirim ke server.`,
    sent: "Semua sudah terkirim ke server.",
    updated: (time: string) => `Data terakhir ${time}.`,
    offline: "Tanpa server. Keaslian e-tiket tetap diperiksa di ponsel "
      + "ini, tetapi yang masuk lewat pintu lain belum terlihat.",
    saved: "Halaman ini dapat dibuka tanpa jaringan.",
    unsaved: "Halaman ini belum tersimpan. Biarkan terbuka sebentar "
      + "selagi ada jaringan.",
    unsure: "Belum dicocokkan dengan pintu lain.",
    first: (gate: string, time: string) => `Dipakai di ${gate}, ${time}.`,
    verdict: {
      welcome: "Silakan masuk", used: "Sudah dipakai",
      revoked: "Dibatalkan", wrong_event: "Tiket acara lain",
      forged: "Palsu", unknown: "Tidak dikenal",
      unsigned: "Tanyakan ke server", not_ticket: "Bukan e-tiket",
    },
  },
  status: {
    pending: "Menunggu pembayaran", paid: "Lunas",
    cancelled: "Dibatalkan", expired: "Kedaluwarsa",
  },
  missing: {
    title: "Halaman tidak ditemukan", failed: "Terjadi kesalahan",
    home: "Kembali ke daftar acara",
  },
  errors: {
    network: "Server tidak dapat dihubungi. Periksa jaringan.",
    timeout: "Server terlalu lama menjawab.",
    "sold-out": "Tiketnya tidak cukup lagi.",
    "person-limit": "Paling banyak empat tiket sejenis per orang.",
    "owns-events": "Akun ini memiliki acara. Pindahkan acaranya dulu.",
    "old-notice": "Pemberitahuan privasi berganti. Baca lagi, lalu ulangi.",
    "sales-closed": "Penjualan sudah ditutup.",
    "not-found": "Tidak ditemukan.",
    "not-cancellable": "Pesanan ini tidak dapat dibatalkan lagi.",
    "not-payable": "Pesanan ini tidak lagi menunggu pembayaran.",
    "not-extendable": "Batas waktunya tidak dapat ditambah lagi.",
    busy: "Banyak yang masuk bersamaan. Tunggu sebentar, lalu ulangi.",
    unavailable: "Layanan ini sedang tidak tersedia.",
    unauthenticated: "Sesi sudah berakhir. Silakan masuk lagi.",
    "rate-limited": "Terlalu banyak percobaan. Tunggu sebentar.",
    "assistant-quota": "Jatah pertanyaan hari ini habis. Coba besok.",
    other: "Terjadi kesalahan. Coba beberapa saat lagi.",
  },
};

export type Messages = typeof id;
