// Salinan e-tiket di IndexedDB untuk dibuka tanpa jaringan.
import type { Order, User } from "./api/client.ts";

export interface SavedTickets {
  user: Pick<User, "id" | "name">;
  orders: Order[];
  savedAt: number; // milidetik, saat server menjawab
}

const STORE = "tickets";
const KEY = "latest"; // satu salinan: pengguna baru menimpa yang lama

function openDatabase(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open("tiketkampus", 1);
    request.onupgradeneeded = () => request.result.createObjectStore(STORE);
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  });
}

async function run<T>(
  mode: IDBTransactionMode, work: (store: IDBObjectStore) => IDBRequest<T>,
): Promise<T> {
  const db = await openDatabase();
  try {
    return await new Promise((resolve, reject) => {
      const tx = db.transaction(STORE, mode);
      const request = work(tx.objectStore(STORE));
      tx.oncomplete = () => resolve(request.result); // sudah tersimpan
      tx.onabort = () => reject(tx.error); // mis. ruang simpan penuh
    });
  } finally {
    db.close();
  }
}

// Tiket yang masih dapat dipakai masuk. Acara yang baru mulai tetap
// disertakan: banyak orang datang terlambat.
export function usable(orders: readonly Order[], now: number): Order[] {
  const DAY = 24 * 60 * 60 * 1000;
  return orders.filter((order) =>
    order.status === "paid"
    && Date.parse(order.event.starts_at) > now - DAY);
}

export const saveTickets = (tickets: SavedTickets) =>
  run("readwrite", (store) => store.put(tickets, KEY));

export async function loadTickets(): Promise<SavedTickets | null> {
  const saved = await run<SavedTickets | undefined>("readonly",
    (store) => store.get(KEY));
  return saved ?? null;
}

export const forgetTickets = () =>
  run("readwrite", (store) => store.delete(KEY));
