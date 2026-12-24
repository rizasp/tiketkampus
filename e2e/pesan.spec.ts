// Kriteria penerimaan "memesan tiket" dari Subbab 1.7.
import { expect, pilihTiket, test } from "./tes.ts";

test("pesanan tercatat dan sisa tiketnya berkurang", async ({
  masuk: page, buatAcara,
}) => {
  // Given pengunjung sudah login dan sisa tiket Mahasiswa 120
  const acara = await buatAcara({ Mahasiswa: 120 });
  // When ia memesan 2 tiket Mahasiswa
  await pilihTiket(page, acara, "Mahasiswa", 2);
  await page.getByRole("button", { name: "Pesan sekarang" }).click();
  // Then pesanan tercatat dengan status menunggu pembayaran
  await page.getByRole("link", { name: "Bayar dan lihat tiket" }).click();
  await expect(page.getByText("Menunggu pembayaran")).toBeVisible();
  // And sisa tiket Mahasiswa menjadi 118
  expect(await acara.left("Mahasiswa")).toBe(118);
});

test("pesanan ditolak bila sisa tiketnya tidak cukup", async ({
  masuk: page, buatAcara, db,
}) => {
  // Given sisa tiket VIP tinggal 1, sesudah pengunjung memilih 2
  const acara = await buatAcara({ VIP: 10 });
  await pilihTiket(page, acara, "VIP", 2);
  await db.query("UPDATE ticket_types SET sold = 9 WHERE event_id = $1",
    [acara.id]);
  // When pengunjung memesan 2 tiket VIP
  await page.getByRole("button", { name: "Pesan sekarang" }).click();
  // Then pesanan ditolak dengan pesan
  await expect(page.getByText("Tiketnya tidak cukup lagi.")).toBeVisible();
  // And sisa tiket VIP tetap 1
  expect(await acara.left("VIP")).toBe(1);
});

test("dari tamu sampai e-tiketnya muncul", async ({
  page, akun, buatAcara,
}) => {
  const acara = await buatAcara({ Festival: 5 });
  await pilihTiket(page, acara, "Festival", 1);

  await page.getByLabel("Email").fill(akun.email);
  await page.getByLabel("Kata sandi").fill(akun.password);
  await page.getByRole("button", { name: "Masuk", exact: true }).click();
  await page.getByRole("button", { name: "Pesan sekarang" }).click();
  await page.getByRole("link", { name: "Bayar dan lihat tiket" }).click();
  await page.getByRole("button", { name: `Bayar: ${acara.title}` }).click();

  // Halaman gerbang pembayaran, lalu kembali. Kabarnya datang belakangan.
  await page.getByRole("button", { name: "Bayar" }).click();
  await expect(page.getByText("Lunas", { exact: true }))
    .toBeVisible({ timeout: 15_000 });
  await expect(page.getByText(/^TK-[A-Z2-7]{12}$/)).toBeVisible();
});
