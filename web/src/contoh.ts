// Contoh pemakaian klien dari Node:  node src/contoh.ts
import { allEvents, ApiError, createApi, placeOrder } from "./api/client.ts";

const base = "http://localhost:8080";
const events = await allEvents(createApi(base));
for (const e of events) {
  console.log(e.id, e.title, new Date(e.starts_at).toLocaleDateString(
    "id-ID", { dateStyle: "long", timeZone: "Asia/Jakarta" }));
}

// Login dengan fetch biasa untuk mendapat cookie sesi.
const res = await fetch(base + "/api/v1/sessions", {
  method: "POST",
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify({ email: "rina@mhs.example",
    password: "rina-suka-konser-kampus" }),
});
const cookie = res.headers.get("set-cookie")!.split(";")[0];
const api = createApi(base, cookie);

const order = await placeOrder(api, 5, 1);
console.log("pesanan", order.id, order.status, order.tickets);
try {
  await placeOrder(api, 5, 9);
} catch (e) {
  if (!(e instanceof ApiError)) throw e;
  console.log(e.kind, e.problem.errors);
}
