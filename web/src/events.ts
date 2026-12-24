// Aturan tentang acara. Tidak menyentuh DOM maupun jaringan.
import type { Event, TicketType } from "./schema.ts";

export interface Filters {
  q?: string;
  category?: string;
}

function words(text: string): string[] {
  return text.toLowerCase().split(/\s+/).filter(Boolean);
}

type Searchable =
  Pick<Event, "title" | "venue" | "description" | "category">;

export function filterEvents<T extends Searchable>(
  events: readonly T[], { q = "", category = "" }: Filters,
): T[] {
  const wanted = words(q);
  return events.filter((event) => {
    if (category && event.category !== category) return false;
    const { title, venue, description } = event;
    const text = `${title} ${venue} ${description}`.toLowerCase();
    return wanted.every((word) => text.includes(word));
  });
}

export function categories(
  events: readonly Pick<Event, "category">[],
): string[] {
  const names = events.map((event) => event.category).filter(Boolean);
  return [...new Set(names)].sort();
}

const number = new Intl.NumberFormat("id-ID");

export function formatRupiah(amount: number): string {
  return amount === 0 ? "Gratis" : `Rp${number.format(amount)}`;
}

// Teks harga di kartu: harga termurah yang masih tersedia.
export function priceLabel(
  types: readonly Pick<TicketType, "price" | "left">[],
): string {
  if (types.length === 0) return "";
  const available = types.filter((type) => type.left > 0);
  if (available.length === 0) return "Habis";
  const lowest = Math.min(...available.map((type) => type.price));
  const prefix = available.length > 1 && lowest > 0 ? "mulai " : "";
  return prefix + formatRupiah(lowest);
}

const date = new Intl.DateTimeFormat("id-ID", {
  dateStyle: "full",
  timeStyle: "short",
  timeZone: "Asia/Jakarta", // waktu di tempat acara, bukan di perangkat
});

export function formatDate(iso: string): string {
  return `${date.format(new Date(iso))} WIB`;
}
