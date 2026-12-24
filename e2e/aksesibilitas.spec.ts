// Yang tidak dapat diperiksa jsdom: kontras, ukuran, dan urutan Tab.
import AxeBuilder from "@axe-core/playwright";
import type { Locator, Page } from "@playwright/test";
import { expect, pilihTiket, test } from "./tes.ts";

async function periksa(page: Page) {
  const { violations } = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
    .analyze();
  expect.soft(violations.map((v) =>
    `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`)).toEqual([]);
  const extra = await page.evaluate(() =>
    document.documentElement.scrollWidth - innerWidth);
  expect.soft(extra, "luber ke samping").toBeLessThanOrEqual(0);
}

for (const colorScheme of ["light", "dark"] as const) {
  test(`semua halaman pada lebar 320 px, ${colorScheme}`, async ({
    masuk: page, buatAcara,
  }) => {
    await page.setViewportSize({ width: 320, height: 640 });
    await page.emulateMedia({ colorScheme, reducedMotion: "reduce" });
    const acara = await buatAcara({ Mahasiswa: 9 });
    for (const path of ["/", `/events/${acara.id}`, "/app/",
      `/app/events/${acara.id}`, "/app/cart", "/app/zzz"]) {
      await test.step(path, async () => {
        await page.goto(path);
        await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
        await expect(page.getByText("Memuat...")).toHaveCount(0);
        await periksa(page);
      });
    }
    await pilihTiket(page, acara, "Mahasiswa", 1);
    await expect(page.getByText("Pesan sekarang")).toBeVisible();
    await periksa(page);
    await page.getByText("Pesan sekarang").click();
    await page.getByRole("link", { name: "Bayar dan lihat tiket" }).click();
    await expect(page.getByText("Menunggu pembayaran")).toBeVisible();
    await periksa(page);
  });
}

test("memesan hanya dengan keyboard", async ({
  masuk: page, buatAcara, browserName,
}) => {
  test.skip(browserName === "webkit", "iPhone tidak punya tombol Tab");
  const acara = await buatAcara({ Mahasiswa: 9 });
  await page.goto(`/app/events/${acara.id}`);
  // Sesudah pindah halaman, fokus dipindahkan ke judulnya. Tab yang
  // ditekan sebelum itu terjadi akan kehilangan fokusnya lagi.
  const judulTerfokus = (name: string) =>
    expect(page.getByRole("heading", { name })).toBeFocused();
  const tabKe = async (target: Locator) => {
    for (let i = 0; i < 25; i++) {
      await page.keyboard.press("Tab");
      if (await target.evaluate((el) => el === document.activeElement)) {
        return;
      }
    }
    throw new Error(`${target} tidak tercapai dengan Tab`);
  };
  await tabKe(page.getByRole("radio", { name: "Mahasiswa" }));
  await page.keyboard.press("Space");
  await tabKe(page.getByRole("button", { name: "Tambah ke keranjang" }));
  await page.keyboard.press("Enter");
  await judulTerfokus("Keranjang");
  await tabKe(page.getByRole("link", { name: "Lanjut ke pemesanan" }));
  await page.keyboard.press("Enter");
  await judulTerfokus("Periksa pesanan");
  await tabKe(page.getByRole("button", { name: "Pesan sekarang" }));
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "Pesanan berhasil" }))
    .toBeFocused();
});
