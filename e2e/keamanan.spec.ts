// Lapis pertahanan XSS (Subbab 19.4), di halaman yang sesungguhnya.
import { test as polos } from "@playwright/test";
import { expect, test } from "./tes.ts";

const jahat = `<img src="x" onerror="window.kena = 1">`
  + `<script>window.kena = 1</script>`;

test("deskripsi berisi skrip tampil sebagai teks", async ({
  page, buatAcara, db,
}) => {
  const acara = await buatAcara({ Festival: 5 });
  await db.query("UPDATE events SET description = $2 WHERE id = $1",
    [acara.id, jahat]);
  for (const path of [`/events/${acara.id}`, `/app/events/${acara.id}`]) {
    await page.goto(path);
    await expect(page.getByText("window.kena = 1").first()).toBeVisible();
    expect(await page.evaluate("window.kena")).toBeUndefined();
  }
});

// Memakai test bawaan Playwright: di sini CSP memang harus memblokir.
polos("skrip yang lolos dari escaping tetap tidak berjalan", async ({
  page,
}) => {
  await page.goto("/app/");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  const outcome = await page.evaluate(async (html) => {
    try {
      document.body.innerHTML = html;
      return "innerHTML diterima";
    } catch (e) {
      return (e as Error).name;
    }
  }, jahat);
  expect(outcome).toBe("TypeError"); // Trusted Types

  // Penyerang yang menyisipkan HTML sebelum halaman sampai ke browser.
  await page.route("**/app/cart", async (route) => {
    const response = await route.fetch();
    const body = (await response.text()).replace("<body>", "<body>" + jahat);
    await route.fulfill({ response, body });
  });
  await page.goto("/app/cart");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  expect(await page.evaluate("window.kena")).toBeUndefined();
});

polos("service worker lolos dari Trusted Types", async ({ page }) => {
  await page.goto("/app/");
  await expect.poll(() => page.evaluate(async () =>
    (await navigator.serviceWorker.ready).active?.scriptURL))
    .toMatch(/\/app\/sw\.js$/);
});
