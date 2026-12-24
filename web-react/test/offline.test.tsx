import "fake-indexeddb/auto";
import { screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, test, vi } from "vitest";
import type { Order } from "../src/api/client.ts";
import {
  forgetTickets, loadTickets, saveTickets, usable,
} from "../src/savedTickets.ts";
import { open, state } from "./server.tsx";

const hour = 60 * 60 * 1000;
const now = Date.parse("2027-02-13T10:00:00+07:00");
const order = (status: string, startsIn: number) => ({ id: startsIn, status,
  event: { starts_at: new Date(now + startsIn * hour).toISOString() },
}) as unknown as Order;

beforeEach(forgetTickets);

test("hanya tiket yang masih dapat dipakai yang disimpan", () => {
  const orders = [order("paid", 5), order("paid", -1), order("pending", 4),
    order("cancelled", 6), order("expired", 7), order("paid", -25)];
  expect(usable(orders, now).map(({ id }) => id)).toEqual([5, -1]);
});

test("tiket tersimpan tanpa membuka halaman tiket, lalu terbaca offline",
  async () => {
    state.signedIn = true;
    const online = open("/");
    await waitFor(async () =>
      expect((await loadTickets())?.orders).toHaveLength(1));
    online.unmount();

    state.offline = true;
    open("/tickets");
    await screen.findByText(/Ini salinan tiket Rina/, undefined,
      { timeout: 4000 });
    expect(screen.getByText("TK-1").parentElement!.querySelector("svg"))
      .not.toBeNull();
  });

test("keluar menghapus salinan walaupun server tidak menjawab",
  async () => {
    state.signedIn = true;
    const { user } = open("/tickets");
    await waitFor(async () => expect(await loadTickets()).not.toBeNull());
    state.offline = true;
    await user.click(await screen.findByRole("button", { name: "Keluar" }));
    await waitFor(async () => expect(await loadTickets()).toBeNull());
  });

test("salinan baru menimpa milik pengguna sebelumnya", async () => {
  await saveTickets({ user: { id: 1, name: "A" }, orders: [], savedAt: 1 });
  await saveTickets({ user: { id: 2, name: "B" }, orders: [], savedAt: 2 });
  expect((await loadTickets())?.user.name).toBe("B");
});

test("tanpa salinan, kegagalannya tetap disampaikan", async () => {
  state.offline = true;
  vi.spyOn(navigator, "onLine", "get").mockReturnValue(false);
  open("/tickets");
  await screen.findByText(/Server tidak dapat dihubungi/);
});
