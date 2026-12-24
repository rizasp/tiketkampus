// Hak subjek data (Subbab 20.4), dari tombol sampai basis data.
import { readFileSync } from "node:fs";
import { expect, pilihTiket, test } from "./tes.ts";

test("mengunduh data, lalu menghapus akun", async ({
  masuk: page, akun, buatAcara, db,
}) => {
  const acara = await buatAcara({ Festival: 5 });
  await pilihTiket(page, acara, "Festival", 2);
  await page.getByRole("button", { name: "Pesan sekarang" }).click();
  await expect(page.getByRole("heading", { name: "Pesanan berhasil" }))
    .toBeVisible();
  expect(await acara.left("Festival")).toBe(3);

  await page.getByRole("link", { name: "Akun", exact: true }).click();
  const unduh = page.getByRole("form", { name: "Unduh data saya" });
  await unduh.getByLabel("Kata sandi").fill(akun.password);
  const menunggu = page.waitForEvent("download");
  await unduh.getByRole("button", { name: "Unduh" }).click();
  const isi = JSON.parse(readFileSync(
    await (await menunggu).path(), "utf8"));
  expect(isi.account.email).toBe(akun.email);
  expect(isi.orders[0]).toMatchObject(
    { event: acara.title, quantity: 2, status: "pending" });

  await page.getByRole("button", { name: "Hapus akun" }).click();
  const dialog = page.getByRole("dialog", { name: "Hapus akun" });
  await dialog.getByLabel("Kata sandi").fill(akun.password);
  await dialog.getByRole("button", { name: "Hapus untuk selamanya" })
    .click();
  await expect(page.getByRole("heading", { name: "Akun sudah dihapus" }))
    .toBeVisible();

  // Kursinya kembali, orangnya tidak ada lagi, dan ia tidak dapat masuk.
  expect(await acara.left("Festival")).toBe(5);
  const { rowCount } = await db.query(
    "SELECT FROM users WHERE email = $1", [akun.email]);
  expect(rowCount).toBe(0);
  const login = await page.request.post("/api/v1/sessions", { data: akun });
  expect(login.status()).toBe(401);
});

test("kabar acara: dicentang sendiri, dicabut dari tautan email", async ({
  masuk: page, akun, db,
}) => {
  await page.goto("/app/account");
  const kotak = page.getByRole("checkbox");
  await expect(kotak).toBeEnabled();
  await expect(kotak).not.toBeChecked();
  await kotak.check();
  await expect(page.getByText("Kabar acara dinyalakan.")).toBeAttached();
  const { rows } = await db.query<{ id: string }>(`SELECT c.id FROM consents c
    JOIN users u ON u.id = c.user_id WHERE u.email = $1`, [akun.email]);

  await page.goto(`/berhenti/${rows[0]!.id}`);
  await page.getByRole("button", { name: "Berhenti" }).click();
  await expect(page.getByRole("heading", { name: "Sudah berhenti" }))
    .toBeVisible();
  await page.goto("/app/account");
  await expect(kotak).toBeEnabled();
  await expect(kotak).not.toBeChecked();
});
