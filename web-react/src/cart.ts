// Keranjang: hanya niat pengguna. Nama, harga, dan sisa kuota selalu
// diambil dari server.
import * as z from "zod/mini";
import { create } from "zustand";
import { persist } from "zustand/middleware";

// Zod menyusun pemeriksanya dengan new Function(), yang dilarang CSP
// kita (Subbab 19.12). Tanpa itu ia sedikit lebih lambat, tidak terasa.
z.config({ jitless: true });

export const MAX_PER_ORDER = 4;

const itemSchema = z.object({
  eventId: z.int().check(z.positive()),
  ticketTypeId: z.int().check(z.positive()),
  quantity: z.int().check(z.minimum(1), z.maximum(MAX_PER_ORDER)),
  key: z.uuid(), // Idempotency-Key pesanan ini
});
const savedSchema = z.object({ items: z.array(itemSchema) });

export type CartItem = z.infer<typeof itemSchema>;

interface CartState {
  items: readonly CartItem[];
  add: (eventId: number, ticketTypeId: number, quantity: number) => void;
  setQuantity: (key: string, quantity: number) => void;
  remove: (key: string) => void;
  clear: () => void;
}

export const useCart = create<CartState>()(
  persist(
    (set) => ({
      items: [],
      add: (eventId, ticketTypeId, quantity) => set(({ items }) => {
        const same = items.find((i) => i.ticketTypeId === ticketTypeId);
        const total = Math.min(MAX_PER_ORDER,
          quantity + (same?.quantity ?? 0));
        const item = { eventId, ticketTypeId, quantity: total,
          key: crypto.randomUUID() };
        return { items: same ? items.map((i) => i === same ? item : i)
          : [...items, item] };
      }),
      // Isi pesanan berubah, jadi niatnya juga baru: kuncinya diganti.
      setQuantity: (key, quantity) => set(({ items }) => ({
        items: items.map((i) => i.key === key
          ? { ...i, quantity, key: crypto.randomUUID() } : i),
      })),
      remove: (key) => set(({ items }) => ({
        items: items.filter((i) => i.key !== key),
      })),
      clear: () => set({ items: [] }),
    }),
    {
      name: "tiketkampus-cart",
      version: 1,
      partialize: ({ items }) => ({ items }),
      // localStorage dapat berisi apa saja: periksa sebelum dipakai.
      merge: (saved, current) => ({
        ...current, ...savedSchema.safeParse(saved).data,
      }),
    },
  ),
);
