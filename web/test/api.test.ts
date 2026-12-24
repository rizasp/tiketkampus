import assert from "node:assert/strict";
import { afterEach, test } from "node:test";
import { getEvent, getEvents, type ErrorKind } from "../src/api.ts";

const event = {
  id: 1, title: "Seminar Web", venue: "Aula",
  starts_at: "2027-02-13T09:00:00+07:00",
  description: "Seminar sehari.", category: "Seminar",
  ticket_types: [{ id: 2, name: "Mahasiswa", price: 25000, left: 9 }],
};

const realFetch = globalThis.fetch;
afterEach(() => { globalThis.fetch = realFetch; });

// Menjawab setiap alamat dengan badan JSON yang sudah ditentukan.
function serve(bodies: Record<string, unknown>): void {
  globalThis.fetch = async (input) => {
    const body = bodies[String(input)];
    return body === undefined
      ? new Response("tidak ada", { status: 404 })
      : Response.json(body);
  };
}

test("mengikuti next sampai halaman terakhir", async () => {
  const second = { ...event, id: 2 };
  serve({
    "/api/v1/events?limit=100": { items: [event], next: "/next?c=1" },
    "/next?c=1": { items: [second] },
  });
  assert.deepEqual(await getEvents(), [event, second]);
  serve({ "/api/v1/events?limit=100": { items: [] } });
  assert.deepEqual(await getEvents(), []); // daftar kosong pun sah
});

test("detail digabung dengan jenis tiketnya", async () => {
  const { ticket_types, ...detail } = event;
  serve({
    "/api/v1/events/1": detail,
    "/api/v1/events/1/ticket-types": { items: ticket_types },
  });
  assert.deepEqual(await getEvent(1), event);
  await assert.rejects(getEvent(99), { kind: "http", status: 404 });
});

const failures: Record<ErrorKind, typeof fetch> = {
  http: async () => new Response("rusak", { status: 500 }),
  format: async () => new Response("<h1>Login</h1>"),
  network: async () => { throw new TypeError("Failed to fetch"); },
  timeout: (_, init) => new Promise((_, reject) => {
    const signal = init?.signal;
    signal?.addEventListener("abort", () => reject(signal.reason));
  }),
};

for (const [kind, fake] of Object.entries(failures)) {
  test(`kesalahan ${kind} dikenali`, async () => {
    globalThis.fetch = fake;
    // Timer yang menjaga Node tetap hidup selama menunggu timeout.
    const alive = setTimeout(() => {}, 1000);
    await assert.rejects(getEvents({ timeout: 20 }), { kind });
    clearTimeout(alive);
  });
}

test("JSON dengan bentuk yang salah ditolak", async () => {
  const wrong: unknown[] = [
    [event],
    { items: [event], next: 2 },
    { items: [event, null] },
    { items: [{ ...event, id: "1" }] },
    { items: [{ ...event, title: undefined }] },
    { items: [{ ...event, starts_at: "besok" }] },
    { items: [{ ...event, ticket_types: {} }] },
    { items: [{ ...event, ticket_types: [null] }] },
    { items: [{
      ...event, ticket_types: [{ id: 2, name: "VIP", price: "1" }],
    }] },
  ];
  for (const body of wrong) {
    globalThis.fetch = async () => Response.json(body);
    await assert.rejects(getEvents(), { kind: "format" });
  }
});
