import { placeOrder } from "./api/client.ts";
import type { CartItem } from "./cart.ts";

export type Outcome =
  | { item: CartItem; orderId: number }
  | { item: CartItem; error: unknown };

// Satu jenis tiket adalah satu pesanan, jadi sebagian dapat berhasil
// dan sebagian gagal. Dikirim berurutan agar tidak melewati batas laju.
export async function placeAll(
  items: readonly CartItem[], onQueue: (position: number) => void,
  place = placeOrder,
): Promise<Outcome[]> {
  const outcomes: Outcome[] = [];
  for (const item of items) {
    try {
      const orderId = await place(
        item.ticketTypeId, item.quantity, item.key, onQueue);
      outcomes.push({ item, orderId });
    } catch (error) {
      outcomes.push({ item, error });
    }
  }
  return outcomes;
}
