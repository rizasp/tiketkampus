// War tiket: 5.000 orang memesan tiket konser dalam 60 detik pertama,
// paling ramai di detik-detik awal.
//
//   k6 run -e URL=http://proxy -e MASUK=0.4 war.js
//
// MASUK adalah bagian pembeli yang belum masuk ketika penjualan dibuka.
import { check } from "k6";
import http from "k6/http";
import { Counter } from "k6/metrics";
import exec from "k6/execution";

const URL = __ENV.URL || "http://proxy";
const COOKIE = __ENV.COOKIE || "__Host-sesi";
const MASUK = Number(__ENV.MASUK ?? 0.4);
const RUN = Date.now().toString(36);
const APP = "/app/events/2";

const sold = new Counter("terjual");
const busy = new Counter("login_ditolak");

export const options = {
  summaryTrendStats: ["med", "p(95)", "p(99)", "max"],
  scenarios: {
    pembeli: {
      executor: "ramping-arrival-rate",
      startRate: 300, timeUnit: "1s",
      preAllocatedVUs: 1000, maxVUs: 3000,
      stages: [
        { target: 300, duration: "5s" },
        { target: 50, duration: "15s" },
        { target: 22, duration: "10s" },
        { target: 14, duration: "30s" },
      ],
    },
  },
  thresholds: { // anggaran dari docs/kinerja.md
    "http_req_duration{langkah:lihat}": ["p(95)<300"],
    "http_req_duration{langkah:pesan}": ["p(95)<500"],
    "http_req_duration{langkah:masuk}": ["p(95)<4000"],
    checks: ["rate>0.99"],
    dropped_iterations: ["count==0"],
  },
};

// Alamat berkas JavaScript berubah di setiap build: baca dari halamannya.
export function setup() {
  const page = http.get(URL + APP).body;
  return [...page.matchAll(/(?:src|href)="(\/app\/assets\/[^"]+)"/g)]
    .map((m) => m[1]);
}

const json = { "Content-Type": "application/json" };
const step = (langkah) => ({ tags: { langkah } });

export default function (assets) {
  const n = 1 + exec.scenario.iterationInTest % 10000;
  let res = http.get(`${URL}/events/2`, step("lihat"));
  check(res, { "halaman acara tampil": (r) => r.status === 200 });
  http.get(URL + APP, step("berkas"));
  http.batch(assets.map((path) => ["GET", URL + path, null, {
    headers: { "Accept-Encoding": "gzip, br" }, ...step("berkas"),
    responseType: "none", // k6 tidak perlu membukanya
  }]));

  let token = `uji-${n}`;
  if (Math.random() < MASUK) {
    res = http.post(`${URL}/api/v1/sessions`, JSON.stringify({
      email: `pembeli${n}@mhs.example`,
      password: "rina-suka-konser-kampus",
    }), { headers: json, ...step("masuk"),
      responseCallback: http.expectedStatuses(201, 503) });
    check(res, { "login dijawab": (r) => [201, 503].includes(r.status) });
    if (res.status !== 201) {
      busy.add(1);
      return;
    }
    token = res.cookies[COOKIE][0].value;
  }

  const headers = { ...json, Cookie: `${COOKIE}=${token}`,
    "Idempotency-Key": `"${RUN}-${n}"`,
    Prefer: "respond-async" };
  http.get(`${URL}/api/v1/events/2`, { headers, ...step("lihat") });
  res = http.post(`${URL}/api/v1/orders`,
    JSON.stringify({ ticket_type_id: 3, quantity: 1 }),
    { headers, ...step("pesan"),
      responseCallback: http.expectedStatuses(201, 202, 409) });
  check(res, {
    "pesanan dijawab": (r) => [201, 202, 409].includes(r.status),
  });
  if (res.status === 201) sold.add(1);
}
