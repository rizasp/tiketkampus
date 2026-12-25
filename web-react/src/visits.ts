// Menghitung halaman yang dibuka, bukan orangnya (Subbab 25.7). Asalnya
// tidak dikirim: halaman publik sudah mencatatnya.
export function countVisit(page: string) {
  fetch("/kunjungan", {
    method: "POST", keepalive: true, credentials: "omit",
    body: JSON.stringify({ page, from: "situs ini" }),
  }).catch(() => {}); // gagal menghitung bukan masalah pembaca
}
