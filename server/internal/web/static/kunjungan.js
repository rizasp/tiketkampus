// Menghitung satu kunjungan tanpa mengenali pengunjungnya. Yang dikirim
// hanya halaman dan asalnya; credentials "omit" menahan cookie sesi.
const referrer = document.referrer && new URL(document.referrer).host;
const from = new URLSearchParams(location.search).get("utm_source")
  ?? (referrer === location.host ? "situs ini" : referrer);

fetch("/kunjungan", {
  method: "POST", keepalive: true, credentials: "omit",
  body: JSON.stringify({ page: location.pathname, from }),
}).catch(() => {}); // gagal menghitung bukan masalah pembaca
