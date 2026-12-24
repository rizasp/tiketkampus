// Perlengkapan bersama: setiap test mendapat acara dan akun sendiri,
// jadi semuanya boleh berjalan bersamaan dan dalam urutan apa pun.
import { readFileSync } from "node:fs";
import { test as base, expect, type Page } from "@playwright/test";
import pg from "pg";

const password = "kalimat rahasia untuk pengujian";
let serial = 0;
const unique = () => `${Date.now().toString(36)}-${process.pid}-${++serial}`;

export interface Acara {
  id: number;
  title: string;
  left: (type: string) => Promise<number>; // sisa menurut API
}

interface Fixtures {
  buatAcara: (quotas: Record<string, number>) => Promise<Acara>;
  akun: { email: string; password: string };
  masuk: Page; // halaman yang sudah login sebagai akun
  csp: void; // otomatis: gagal bila browser memblokir sesuatu
}

export const test = base.extend<Fixtures, { db: pg.Pool }>({
  db: [async ({}, use) => {
    const { database } = JSON.parse(readFileSync(".panggung.json", "utf8"));
    const pool = new pg.Pool({ connectionString: database, max: 2 });
    await use(pool);
    await pool.end();
  }, { scope: "worker" }],

  buatAcara: async ({ db, request }, use) => {
    await use(async (quotas) => {
      const title = `Konser ${unique()}`;
      const { rows } = await db.query<{ id: number }>(
        `INSERT INTO events (organizer_id, title, venue, starts_at,
           description, category)
         VALUES (1, $1, 'Aula Timur', now() + interval '30 days',
           'Dibuat oleh test.', 'Konser') RETURNING id::int`, [title]);
      const id = rows[0]!.id;
      for (const [name, quota] of Object.entries(quotas)) {
        await db.query(`INSERT INTO ticket_types (event_id, name, price,
          quota) VALUES ($1, $2, 25000, $3)`, [id, name, quota]);
      }
      return { id, title, left: async (type) => {
        const res = await request.get(`/api/v1/events/${id}/ticket-types`);
        const { items } = await res.json();
        return items.find((t: { name: string }) => t.name === type).left;
      } };
    });
  },

  csp: [async ({ page }, use) => {
    const blocked: string[] = [];
    await page.exposeFunction("diblokir", (why: string) => blocked.push(why));
    await page.addInitScript(() => {
      document.addEventListener("securitypolicyviolation", (e) =>
        (window as unknown as { diblokir: (why: string) => void })
          .diblokir(`${e.effectiveDirective} ${e.blockedURI} ${e.sample}`));
    });
    await use();
    expect(blocked, "diblokir CSP").toEqual([]);
  }, { auto: true }],

  akun: async ({ request }, use) => {
    const email = `${unique()}@mhs.example`;
    const res = await request.post("/api/v1/users",
      { data: { email, name: "Rina", password } });
    expect(res.status()).toBe(201);
    await use({ email, password });
  },

  // Login lewat API: halaman login cukup diuji oleh satu test.
  masuk: async ({ page, akun }, use) => {
    const res = await page.request.post("/api/v1/sessions", { data: akun });
    expect(res.status()).toBe(201);
    await use(page);
  },
});

export { expect };

export async function pilihTiket(page: Page, acara: Acara, type: string,
  quantity: number) {
  await page.goto(`/app/events/${acara.id}`);
  await page.getByRole("radio", { name: type }).check();
  await page.getByLabel("Jumlah").selectOption(String(quantity));
  await page.getByRole("button", { name: "Tambah ke keranjang" }).click();
  await page.getByRole("link", { name: "Lanjut ke pemesanan" }).click();
}
