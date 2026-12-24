// Laju tetap untuk satu jenis request, tanpa peduli secepat apa server
// menjawab. Naikkan LAJU sampai persentil ke-95 melonjak.
//
//   k6 run -e APA=pesan -e LAJU=800 batas.js
import { check } from "k6";
import http from "k6/http";
import exec from "k6/execution";

const URL = __ENV.URL || "http://proxy";
const COOKIE = __ENV.COOKIE || "__Host-sesi";
const APA = __ENV.APA || "pesan"; // pesan, lihat, atau masuk
const LAJU = Number(__ENV.LAJU || 100);
const RUN = Date.now().toString(36);

export const options = {
  summaryTrendStats: ["med", "p(95)", "p(99)", "max"],
  scenarios: {
    tetap: {
      executor: "constant-arrival-rate",
      rate: LAJU, timeUnit: "1s", duration: __ENV.LAMA || "10s",
      preAllocatedVUs: Math.min(LAJU, 1000), maxVUs: 3000,
    },
  },
};

const json = { "Content-Type": "application/json" };
const act = {
  lihat: () => http.get(`${URL}/events/2`),
  masuk: (n) => http.post(`${URL}/api/v1/sessions`, JSON.stringify({
    email: `pembeli${n}@mhs.example`,
    password: "rina-suka-konser-kampus",
  }), { headers: json }),
  pesan: (n) => http.post(`${URL}/api/v1/orders`,
    JSON.stringify({ ticket_type_id: 3, quantity: 1 }),
    { headers: { ...json, Cookie: `${COOKIE}=uji-${n}`,
      "Idempotency-Key": `"${RUN}-${exec.scenario.iterationInTest}"` } }),
}[APA];

export default function () {
  const res = act(1 + exec.scenario.iterationInTest % 10000);
  check(res, { "tidak gagal": (r) => r.status > 0 && r.status < 500 });
}
