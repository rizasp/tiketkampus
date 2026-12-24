// Membandingkan gambar halaman dengan gambar yang sudah disetujui di
// tampilan.spec.ts-snapshots/. Jalankan di image Playwright resmi:
// font di setiap sistem operasi menghasilkan gambar yang berbeda.
import { expect, test } from "./tes.ts";

test("halaman acara", async ({ page, db }) => {
  const { rows } = await db.query<{ id: number }>(
    `INSERT INTO events (organizer_id, title, venue, starts_at,
       description, category)
     VALUES (1, 'Konser untuk Difoto', 'Aula Timur',
       '2099-02-13 19:00+07', 'Isinya selalu sama.', 'Konser')
     RETURNING id::int`);
  const id = rows[0]!.id;
  await db.query(`INSERT INTO ticket_types (event_id, name, price, quota,
      sold) VALUES ($1, 'Festival', 75000, 100, 0),
      ($1, 'VIP', 250000, 5, 5)`, [id]);
  await page.goto(`/app/events/${id}`);
  await page.getByRole("radio", { name: "Festival" }).check();
  await expect(page.getByRole("main")).toHaveScreenshot("acara.png");
});

test("keranjang kosong di ponsel, gelap", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 640 });
  await page.emulateMedia({ colorScheme: "dark" });
  await page.goto("/app/cart");
  await expect(page.getByText("Keranjang masih kosong.")).toBeVisible();
  await expect(page).toHaveScreenshot("keranjang-gelap.png");
});
