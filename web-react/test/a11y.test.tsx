import { screen, waitFor } from "@testing-library/react";
import axe from "axe-core";
import { beforeEach, expect, test } from "vitest";
import { useCart } from "../src/cart.ts";
import { open, state } from "./server.tsx";

// jsdom tidak mengenal <dialog>; cukup buka dan tutup lewat atributnya.
beforeEach(() => {
  HTMLDialogElement.prototype.showModal = function () { this.open = true; };
  HTMLDialogElement.prototype.close = function () { this.open = false; };
});

const pages = [
  ["/", "Acara mendatang"], ["/events/1", "Seminar Web"],
  ["/assistant", "Tanya asisten"], ["/cart", "Keranjang"],
  ["/checkout", "Periksa pesanan"],
  ["/tickets", "Tiket saya"], ["/account", "Akun"], ["/zzz", "Halaman tidak ditemukan"],
];

test.each(pages)("axe tidak menemukan apa pun di %s", async (path, h1) => {
  state.signedIn = true;
  useCart.getState().add(1, 1, 1);
  const { container } = open(path!);
  await screen.findByRole("heading", { level: 1, name: h1! });
  await waitFor(() => expect(screen.queryByText("Memuat...")).toBeNull());
  // jsdom tidak menggambar, jadi kontras diperiksa di browser.
  const { violations } = await axe.run(container, {
    rules: { "color-contrast": { enabled: false } } });
  expect(violations.map((v) => v.id + v.nodes[0]?.html)).toEqual([]);
});

const focused = () => document.activeElement;

test("pindah halaman: fokus ke judul, juga bila datanya terlambat",
  async () => {
    const { user } = open("/");
    await user.click(await screen.findByRole("link",
      { name: "Seminar Web" }));
    const title = await screen.findByRole("heading", { level: 1 });
    await waitFor(() => expect(focused()).toBe(title));
    expect(title.textContent).toBe("Seminar Web");
  });

test("menghapus tiket: fokus pindah dan totalnya dibacakan", async () => {
  useCart.getState().add(1, 1, 1);
  useCart.getState().add(1, 2, 1);
  const { user } = open("/cart");
  await user.click(await screen.findByRole("button",
    { name: "Hapus Seminar Web, Umum" }));
  expect(focused()?.textContent).toBe("Keranjang");
  await screen.findByText(
    "Seminar Web, Umum dihapus. Total sekarang Rp25.000.");
});

test("masuk tanpa mengisi: fokus ke isian pertama yang kosong",
  async () => {
    const { user } = open("/login");
    await user.click(screen.getByRole("button", { name: "Masuk" }));
    expect(focused()).toBe(screen.getByLabelText("Email"));
    await user.keyboard("rina@mhs.example{Enter}");
    expect(focused()).toBe(screen.getByLabelText("Kata sandi"));
  });

test("membatalkan pesanan: fokus tidak hilang bersama tombolnya",
  async () => {
    Object.assign(state, { signedIn: true, status: "pending" });
    const { user } = open("/tickets");
    const cancel = await screen.findByRole("button",
      { name: "Batalkan pesanan: Seminar Web" });
    await user.click(cancel);
    await user.click(screen.getByRole("button",
      { name: "Batalkan pesanan" }));
    await waitFor(() => expect(cancel.isConnected).toBe(false));
    expect(focused()?.textContent).toBe("Seminar Web");
    await screen.findByText("Pesanan Seminar Web dibatalkan.");
  });
