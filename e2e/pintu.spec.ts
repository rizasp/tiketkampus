// Pintu masuk (Subbab 26.7): pembeli menunjukkan layar ponselnya,
// petugas memindainya, dan jaringan boleh hilang di tengahnya.
import { writeFile } from "node:fs/promises";
import AxeBuilder from "@axe-core/playwright";
import { chromium, type Browser, type Page } from "@playwright/test";
import type { Pool } from "pg";
import { expect, test as base, type Acara } from "./tes.ts";

interface Malam { acara: Acara; qr: Buffer; code: string; pintu: Page }

const test = base.extend<{ malam: Malam }>({
  // Satu acara dengan panitia dan satu pembeli yang tiketnya lunas.
  malam: async ({ page, browser, akun, buatAcara, db, request, baseURL },
    use) => {
    const acara = await buatAcara({ Reguler: 10 });
    const pembeli = await akunBaru(request, "pembeli");
    await db.query(`WITH u AS (UPDATE users SET role = 'organizer'
        WHERE email = $1 RETURNING id)
      UPDATE events SET organizer_id = (SELECT id FROM u)
      WHERE id = $2`, [akun.email, acara.id]);
    const code = await lunas(db, acara.id, pembeli.email);

    // QR-nya difoto dari halaman tiket pembeli, bukan dibuat di sini.
    const lain = await browser.newContext({ baseURL });
    await lain.request.post("/api/v1/sessions", { data: pembeli });
    const layar = await lain.newPage();
    await layar.goto("/app/tickets");
    const qr = await layar.locator(".qr").screenshot();
    await lain.close();

    await page.request.post("/api/v1/sessions", { data: akun });
    await use({ acara, qr, code, pintu: page });
  },
});

type Request = Page["request"];

async function akunBaru(request: Request, nama: string) {
  const data = { email: `${nama}-${crypto.randomUUID()}@mhs.example`,
    name: nama, password: "kalimat rahasia untuk pengujian" };
  expect((await request.post("/api/v1/users", { data })).status()).toBe(201);
  return { email: data.email, password: data.password };
}

async function lunas(db: Pool, event: number, email: string) {
  const code = "TK-" + Array.from(crypto.getRandomValues(new Uint8Array(12)),
    (n) => "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"[n % 32]).join("");
  await db.query(`WITH o AS (INSERT INTO orders (user_id, ticket_type_id,
      quantity, unit_price, status)
    SELECT u.id, t.id, 1, t.price, 'paid' FROM users u, ticket_types t
    WHERE u.email = $1 AND t.event_id = $2 RETURNING id)
    INSERT INTO tickets (order_id, code) SELECT id, $3 FROM o`,
  [email, event, code]);
  return code;
}

const foto = (page: Page, buffer: Buffer) =>
  page.getByLabel("Foto kode QR").setInputFiles(
    { name: "qr.png", mimeType: "image/png", buffer });

async function buka(page: Page, acara: Acara) {
  await page.goto(`/app/events/${acara.id}`);
  await page.getByRole("link", { name: "Buka pintu masuk" }).click();
  await expect(page.getByRole("heading", { level: 1 }))
    .toHaveText(`Pintu masuk: ${acara.title}`);
  await expect(page.getByText("dapat dibuka tanpa jaringan"))
    .toBeVisible();
}

test("memindai, menolak yang kedua, dan tetap bekerja tanpa jaringan",
  async ({ malam: { acara, qr, code, pintu }, context, db }) => {
    await buka(pintu, acara);
    const jawaban = pintu.getByRole("status");
    await context.setOffline(true);
    await pintu.reload(); // halaman, program, dan bekalnya sudah di ponsel
    await foto(pintu, qr);
    await expect(jawaban).toContainText("Silakan masuk");
    await expect(jawaban).toContainText(`Reguler, ${code}`);
    await expect(jawaban).toContainText("Belum dicocokkan");
    await expect(pintu.getByText("1 belum terkirim")).toBeVisible();
    await foto(pintu, qr);
    await expect(jawaban).toContainText("Sudah dipakai");

    await context.setOffline(false);
    await expect(pintu.getByText("Semua sudah terkirim"))
      .toBeVisible({ timeout: 15_000 }); // dicoba lagi tiap 10 detik
    await expect(pintu.getByText("1 dari 1 sudah masuk")).toBeVisible();
    const { rows } = await db.query(`SELECT gate FROM check_ins c
      JOIN tickets t ON t.id = c.ticket_id WHERE t.code = $1`, [code]);
    expect(rows).toEqual([{ gate: "Utama" }]);
  });

test("kode yang diketik ditanyakan ke server", async ({ malam }) => {
  const { acara, code, pintu } = malam;
  await buka(pintu, acara);
  const periksa = async (text: string) => {
    await pintu.getByLabel("Kode di bawah QR").fill(text);
    await pintu.getByRole("button", { name: "Periksa" }).click();
  };
  const jawaban = pintu.getByRole("status");
  await periksa(code.slice(3).toLowerCase());
  await expect(jawaban).toContainText("Silakan masuk");
  await periksa(code);
  await expect(jawaban).toContainText("Sudah dipakai");
  await periksa("TK-ZZZZZZZZZZZZ");
  await expect(jawaban).toContainText("Tidak dikenal");
});

test("halaman pintu lulus axe di layar sempit", async ({ malam }) => {
  const { acara, qr, pintu } = malam;
  await pintu.setViewportSize({ width: 320, height: 640 });
  await buka(pintu, acara);
  await foto(pintu, qr);
  await expect(pintu.getByRole("status")).toContainText("Silakan masuk");
  const { violations } = await new AxeBuilder({ page: pintu }).analyze();
  expect(violations.map((v) => v.id)).toEqual([]);
  const lebar = await pintu.evaluate(() =>
    document.documentElement.scrollWidth);
  expect(lebar).toBeLessThanOrEqual(320);
});

test("kamera", async ({ malam, browserName, baseURL }, info) => {
  test.skip(browserName !== "chromium", "kamera tiruan hanya di Chromium");
  const { acara, qr, pintu, code } = malam;
  const film = info.outputPath("kamera.y4m");
  await writeFile(film, await rekam(pintu, qr));
  let browser: Browser | undefined;
  try {
    browser = await chromium.launch({ args: [
      "--use-fake-ui-for-media-stream", "--use-fake-device-for-media-stream",
      `--use-file-for-fake-video-capture=${film}`] });
    const context = await browser.newContext({ baseURL, locale: "id-ID",
      storageState: await pintu.context().storageState() });
    const page = await context.newPage();
    await buka(page, acara);
    await page.getByRole("button", { name: "Nyalakan kamera" }).click();
    await expect(page.getByRole("status")).toContainText(code);
    // QR-nya masih di depan kamera: jawabannya tidak boleh berubah.
    await page.waitForTimeout(1500);
    await expect(page.getByRole("status")).toContainText("Silakan masuk");
  } finally {
    await browser?.close();
  }
});

// rekam membuat film Y4M satu gambar, 640x480, dari sebuah PNG.
async function rekam(page: Page, png: Buffer): Promise<Buffer> {
  await page.goto("/app/");
  const luma = await page.evaluate(async (bytes) => {
    const image = await createImageBitmap(new Blob([new Uint8Array(bytes)]));
    const context = new OffscreenCanvas(640, 480).getContext("2d")!;
    context.fillStyle = "#777";
    context.fillRect(0, 0, 640, 480);
    context.drawImage(image, 170, 90, 300, 300);
    const { data } = context.getImageData(0, 0, 640, 480);
    return Array.from({ length: 640 * 480 }, (_, i) =>
      16 + Math.round(data[4 * i + 1]! * 219 / 255));
  }, [...png]);
  return Buffer.concat([Buffer.from(
    "YUV4MPEG2 W640 H480 F10:1 Ip A1:1 C420jpeg\nFRAME\n"),
  Buffer.from(luma), Buffer.alloc(640 * 480 / 2, 128)]);
}
