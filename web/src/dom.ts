// Potongan DOM yang dipakai lebih dari satu halaman.
import { formatDate } from "./events.ts";
import type { Event } from "./schema.ts";

// Mencari elemen yang pasti ada, dengan jenis yang diperiksa.
export function find<T extends Element>(
  selector: string, type: new () => T, root: ParentNode = document,
): T {
  const element = root.querySelector(selector);
  if (element instanceof type) return element;
  throw new Error(`${type.name} "${selector}" tidak ada di halaman`);
}

export function createTime(iso: string): HTMLTimeElement {
  const time = document.createElement("time");
  time.dateTime = iso;
  time.textContent = formatDate(iso);
  return time;
}

export function createPoster(
  event: Pick<Event, "id">, alt: string,
): HTMLImageElement {
  const poster = new Image(640, 360);
  poster.alt = alt;
  poster.addEventListener("error", () => poster.remove());
  poster.src = `posters/${event.id}.svg`;
  return poster;
}
