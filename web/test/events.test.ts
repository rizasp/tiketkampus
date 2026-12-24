import assert from "node:assert/strict";
import { test } from "node:test";
import {
  categories, filterEvents, formatDate, priceLabel, type Filters,
} from "../src/events.ts";

const events = [
  { id: 1, title: "Seminar Web", venue: "Aula Timur",
    category: "Seminar", description: "Arsitektur aplikasi." },
  { id: 2, title: "Konser Amal", venue: "Lapangan",
    category: "Konser", description: "" },
];
const ids = (filters: Filters) =>
  filterEvents(events, filters).map((event) => event.id);

test("pencarian dan kategori", () => {
  assert.deepEqual(ids({}), [1, 2]);
  assert.deepEqual(ids({ q: "  KONSER " }), [2]);
  assert.deepEqual(ids({ q: "timur web" }), [1]); // urutan bebas
  assert.deepEqual(ids({ q: "web", category: "Konser" }), []);
  assert.deepEqual(ids({ category: "Seminar" }), [1]);
});

test("kategori unik dan terurut", () => {
  assert.deepEqual(categories([...events, ...events]),
    ["Konser", "Seminar"]);
  assert.deepEqual(categories([{ category: "" }]), []);
});

test("teks harga", () => {
  const label = (...types: [price: number, left: number][]) =>
    priceLabel(types.map(([price, left]) => ({ price, left })));
  assert.equal(label([75000, 9], [250000, 1]), "mulai Rp75.000");
  assert.equal(label([50000, 0], [25000, 120]), "Rp25.000");
  assert.equal(label([0, 12]), "Gratis");
  assert.equal(label([50000, 0]), "Habis");
  assert.equal(label(), ""); // server tanpa jenis tiket
});

test("waktu selalu dalam WIB", () => {
  assert.match(formatDate("2027-02-13T02:00:00Z"),
    /^Sabtu, 13 Februari 2027.*09\.00 WIB$/);
});
