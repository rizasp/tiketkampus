// Aturan tentang acara, dari Bab 5. Tidak mengenal React.
import type { EventItem, TicketType } from "./api/client.ts";

export interface Filters { q: string; category: string }

type Searchable =
  Pick<EventItem, "title" | "venue" | "description" | "category">;

export function filterEvents<T extends Searchable>(
  events: readonly T[], { q, category }: Filters,
): T[] {
  const words = q.toLowerCase().split(/\s+/).filter(Boolean);
  return events.filter((event) => {
    if (category && event.category !== category) return false;
    const text = `${event.title} ${event.venue} ${event.description}`
      .toLowerCase();
    return words.every((word) => text.includes(word));
  });
}

export function categories(
  events: readonly Pick<EventItem, "category">[],
): string[] {
  return [...new Set(events.map((e) => e.category))].filter(Boolean).sort();
}

export type Price =
  | { kind: "none" } | { kind: "sold-out" }
  | { kind: "exact" | "from"; amount: number };

// Harga termurah yang masih tersedia; teksnya urusan format.ts.
export function lowestPrice(
  types: readonly Pick<TicketType, "price" | "left">[],
): Price {
  if (types.length === 0) return { kind: "none" };
  const available = types.filter((type) => type.left > 0);
  if (available.length === 0) return { kind: "sold-out" };
  const amount = Math.min(...available.map((type) => type.price));
  return { kind: available.length > 1 && amount > 0 ? "from" : "exact",
    amount };
}
