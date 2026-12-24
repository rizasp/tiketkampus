// Memperbarui sisa kuota di halaman yang dirender server. Tanpa
// berkas ini halaman tetap lengkap, hanya angkanya bisa tertinggal.
const list = document.querySelector("[data-event]");
let source;

function show({ data }) {
  for (const { id, left } of JSON.parse(data).items) {
    const label = list.querySelector(`[data-ticket="${id}"]`);
    if (label) label.textContent = left === 0 ? "habis" : `sisa ${left}`;
  }
}

// Tab yang tersembunyi tidak perlu memegang koneksi.
function follow() {
  source?.close();
  if (document.hidden) return;
  const { event } = list.dataset;
  source = new EventSource(`/api/v1/events/${event}/ticket-types/stream`);
  source.onmessage = show; // bila putus, browser menyambung sendiri
}

if (list) {
  follow();
  document.addEventListener("visibilitychange", follow);
}
