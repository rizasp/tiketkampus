import { act, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import type { Order } from "../src/api/client.ts";
import { useCart } from "../src/cart.ts";
import { soonest } from "../src/components/PaymentDeadline.tsx";
import { open, state } from "./server.tsx";

beforeEach(() => {
  HTMLDialogElement.prototype.showModal = function () { this.open = true; };
  HTMLDialogElement.prototype.close = function () { this.open = false; };
  vi.useFakeTimers({ shouldAdvanceTime: true });
});
afterEach(() => vi.useRealTimers());

const pass = (seconds: number) =>
  act(() => vi.advanceTimersByTimeAsync(seconds * 1000));

test("menunggu giliran sampai pesanannya jadi", async () => {
  Object.assign(state, { signedIn: true, queue: 3 });
  useCart.getState().add(1, 1, 1);
  const { user } = open("/checkout");
  await user.click(await screen.findByText("Pesan sekarang"));
  // Dua kali: di halaman, dan sekali dibacakan pembaca layar.
  expect(await screen.findAllByText("Kamu di antrean nomor 3."))
    .toHaveLength(2);
  await pass(1.1);
  expect(await screen.findAllByText("Kamu di antrean nomor 2."))
    .toHaveLength(1);
  await pass(3);
  await screen.findByRole("heading", { name: "Pesanan berhasil" });
  expect(useCart.getState().items).toEqual([]);
});

test("jaringan putus sebentar tidak menghilangkan giliran", async () => {
  Object.assign(state, { signedIn: true, queue: 2 });
  useCart.getState().add(1, 1, 1);
  const { user } = open("/checkout");
  await user.click(await screen.findByText("Pesan sekarang"));
  await screen.findAllByText("Kamu di antrean nomor 2.");
  state.offline = true;
  await pass(4); // dua pertanyaan tidak terjawab
  state.offline = false;
  await pass(8);
  await screen.findByRole("heading", { name: "Pesanan berhasil" });
  expect(state.orders).toHaveLength(1);
});

test("peringatan muncul dua menit sebelum habis, dan dapat ditambah",
  async () => {
    Object.assign(state, { signedIn: true, status: "pending",
      expiresIn: 180 });
    const { user } = open("/");
    await screen.findByText("Seminar Web");
    await pass(50);
    expect(screen.queryByRole("dialog")).toBeNull();
    await pass(15);
    expect(screen.getByRole("dialog",
      { name: "Waktu membayar hampir habis" })).toBeTruthy();
    await user.click(screen.getByRole("button",
      { name: "Tambah 10 menit" }));
    await screen.findByText(/Batas waktu baru: .*10.11/);
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

test("kode tiket baru tampil setelah kabar pembayaran tiba", async () => {
  Object.assign(state, { signedIn: true, status: "pending" });
  open("/tickets");
  await screen.findByRole("button", { name: "Bayar: Seminar Web" });
  expect(screen.queryByText("TK-1")).toBeNull();
  state.status = "paid";
  await pass(6);
  await screen.findByText("TK-1");
  await screen.findByText("Pesanan Seminar Web lunas. E-tiketnya terbit.");
  expect(screen.queryByRole("button", { name: /^Bayar/ })).toBeNull();
});

test("yang paling mendesak dan belum ditutup yang diperingatkan", () => {
  const order = (id: number, left?: number) => ({ id,
    deadline: left === undefined ? undefined
      : { expires_at: "x", expires_in: left } }) as unknown as Order;
  const orders = [order(1, 500), order(2, 90), order(3), order(4, 0)];
  expect(soonest(orders, [])?.id).toBe(2);
  expect(soonest(orders, ["2 x"])?.id).toBe(1);
  expect(soonest(orders, ["2 x", "1 x"])).toBeUndefined();
});
