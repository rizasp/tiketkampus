import { screen } from "@testing-library/react";
import { expect, test } from "vitest";
import { useCart } from "../src/cart.ts";
import { open, state } from "./server.tsx";

test("dari memilih tiket sampai pesanan berhasil", async () => {
  const { router, user } = open("/events/1");
  await user.click(await screen.findByRole("radio", { name: /Mahasiswa/ }));
  await user.selectOptions(screen.getByLabelText("Jumlah"), "2");
  await user.click(screen.getByText("Tambah ke keranjang"));
  expect(await screen.findAllByText("Rp50.000")).toHaveLength(2);

  await user.click(screen.getByText("Lanjut ke pemesanan"));
  const password = await screen.findByLabelText("Kata sandi");
  await user.type(screen.getByLabelText("Email"), "rina@mhs.example");
  await user.type(password, "salah{Enter}");
  await screen.findByText("Email atau kata sandi salah.");
  await user.clear(password);
  await user.type(password, "benar{Enter}");

  const [item] = useCart.getState().items;
  await user.click(await screen.findByText("Pesan sekarang"));
  await screen.findByRole("heading", { name: "Pesanan berhasil" });
  expect(router.state.location.pathname).toBe("/checkout");
  expect(state.orders).toEqual([{ key: `"${item!.key}"`,
    body: '{"ticket_type_id":2,"quantity":2}' }]);
  expect(useCart.getState().items).toEqual([]);
});

test("yang gagal tinggal di keranjang dengan kunci yang sama", async () => {
  state.signedIn = true;
  state.soldOut.add(1);
  useCart.getState().add(1, 1, 1);
  useCart.getState().add(1, 2, 1);
  const { user } = open("/checkout");
  await user.click(await screen.findByText("Pesan sekarang"));
  await screen.findByText("1 pesanan berhasil dibuat.", { exact: false });
  await screen.findByText("Tiketnya tidak cukup lagi.");

  state.soldOut.clear();
  await user.click(screen.getByText("Pesan sekarang"));
  await screen.findByRole("heading", { name: "Pesanan berhasil" });
  expect(state.orders).toHaveLength(3);
  expect(state.orders[2]!.key).toBe(state.orders[0]!.key);
});

test("bahasa berganti tanpa memuat ulang", async () => {
  const { user } = open("/cart");
  await user.click(screen.getByText("English"));
  await screen.findByText("Your cart is empty.", { exact: false });
  expect(document.documentElement.lang).toBe("en");
});
