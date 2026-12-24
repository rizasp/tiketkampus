import { beforeEach, expect, test, vi } from "vitest";
import { ApiError } from "../src/api/client.ts";
import { useCart } from "../src/cart.ts";
import { placeAll } from "../src/checkout.ts";
import { safeNext } from "../src/safeNext.ts";

const cart = () => useCart.getState();
beforeEach(() => cart().clear());

test("jenis yang sama digabung, paling banyak empat", () => {
  cart().add(1, 2, 3);
  cart().add(1, 2, 3);
  cart().add(2, 4, 1);
  expect(cart().items.map((i) => [i.ticketTypeId, i.quantity]))
    .toEqual([[2, 4], [4, 1]]);
});

test("jumlah baru berarti kunci baru", () => {
  cart().add(1, 2, 1);
  const [before] = cart().items;
  cart().setQuantity(before!.key, 2);
  expect(cart().items[0]).toMatchObject({ quantity: 2 });
  expect(cart().items[0]!.key).not.toBe(before!.key);
});

test.each([
  ["bukan bentuk kita", { items: [{ eventId: "1" }] }],
  ["jumlah diubah lewat DevTools", { items: [{ eventId: 1,
    ticketTypeId: 2, quantity: 99, key: crypto.randomUUID() }] }],
])("isi localStorage yang %s dibuang", async (_, state) => {
  localStorage.setItem("tiketkampus-cart",
    JSON.stringify({ state, version: 1 }));
  await useCart.persist.rehydrate();
  expect(cart().items).toEqual([]);
});

test("satu pesanan gagal tidak menghentikan yang lain", async () => {
  cart().add(1, 1, 1);
  cart().add(2, 4, 2);
  cart().add(3, 5, 1);
  const soldOut = new ApiError("sold-out");
  const place = vi.fn(async (typeId: number) => {
    if (typeId === 4) throw soldOut;
    return typeId;
  });
  const noQueue = () => {};
  const items = cart().items;
  const outcomes = await placeAll(items, noQueue, place);
  expect(outcomes).toEqual([
    { item: items[0], orderId: 1 },
    { item: items[1], error: soldOut },
    { item: items[2], orderId: 5 },
  ]);
  expect(place).toHaveBeenCalledWith(4, 2, items[1]!.key, noQueue);
});

test.each([
  ["/checkout", "/checkout"], ["/events/1?x=2", "/events/1?x=2"],
  [null, "/"], ["", "/"], ["https://jahat.example", "/"],
  ["//jahat.example", "/"], ["/\\jahat.example", "/"],
  ["javascript:alert(1)", "/"],
])("tujuan %j menjadi %j", (next, want) => {
  expect(safeNext(next)).toBe(want);
});
