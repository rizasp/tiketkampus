import { describe, expect, test } from "vitest";
import { filterEvents, lowestPrice } from "../src/events.ts";
import { en } from "../src/i18n/en.ts";
import { createFormat } from "../src/i18n/format.ts";
import { id } from "../src/i18n/id.ts";

const format = { id: createFormat("id", id), en: createFormat("en", en) };

// Contoh yang sama dengan TestHarga di server (pages_test.go).
test.each([
  ["", "", []],
  ["Habis", "Sold out", [[50000, 0]]],
  ["Gratis", "Free", [[0, 5], [50000, 5]]],
  ["Rp1.250.000", "Rp1,250,000", [[25000, 0], [1250000, 3]]],
  ["mulai Rp25.000", "from Rp25,000", [[50000, 1], [25000, 2]]],
])("harga %j", (wantId, wantEn, pairs) => {
  const types = pairs.map(([price = 0, left = 0]) => ({ price, left }));
  const price = lowestPrice(types);
  expect(format.id.price(price)).toBe(wantId);
  expect(format.en.price(price)).toBe(wantEn);
});

test("waktu selalu waktu Jakarta", () => {
  const iso = "2027-01-15T02:00:00Z";
  expect(format.id.date(iso)).toBe("Jumat, 15 Januari 2027 pukul 09.00 WIB");
  // Tanda baca dari Intl dapat berbeda antarversi, jadi komanya bebas.
  expect(format.en.date(iso))
    .toMatch(/^Friday,? 15 January 2027 at 09:00 WIB$/);
});

describe("filterEvents", () => {
  const events = [
    { title: "Seminar Web", venue: "Aula", description: "", category: "S" },
    { title: "Konser", venue: "Aula", description: "amal", category: "K" },
  ];
  test.each([
    ["", "", 2], ["aula KONSER", "", 1], ["", "S", 1], ["amal", "S", 0],
  ])("q=%j kategori=%j", (q, category, count) => {
    expect(filterEvents(events, { q, category })).toHaveLength(count);
  });
});
