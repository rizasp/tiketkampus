// Yang harus selamat walaupun ponsel mati di tengah malam konser: bekal
// setiap acara, dan pemindaian yang belum sampai ke server.
import type { components } from "../api/schema.d.ts";

export type Gate = components["schemas"]["Gate"];
export type Entry = components["schemas"]["Entry"];

export interface SavedGate { gate: Gate; savedAt: number }

export interface Scan {
  id: string; // UUID; server memakainya untuk mengenali kiriman ulang
  event: number;
  gate: string;
  ticket: string;
  code: string;
  at: string;
}

function openDatabase(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open("tiketkampus-gate", 1);
    request.onupgradeneeded = () => {
      request.result.createObjectStore("gates");
      request.result.createObjectStore("scans", { keyPath: "id" });
    };
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  });
}

async function run<T>(name: "gates" | "scans", mode: IDBTransactionMode,
  work: (store: IDBObjectStore) => IDBRequest<T> | undefined) {
  const db = await openDatabase();
  try {
    return await new Promise<T>((resolve, reject) => {
      // strict: selesai berarti sudah di penyimpanan, bukan di memori.
      const tx = db.transaction(name, mode, { durability: "strict" });
      const request = work(tx.objectStore(name));
      tx.oncomplete = () => resolve(request?.result as T);
      tx.onabort = () => reject(tx.error);
    });
  } finally {
    db.close();
  }
}

export const saveGate = (gate: Gate) => run("gates", "readwrite",
  (store) => store.put({ gate, savedAt: Date.now() }, gate.event.id));

export const loadGate = (id: number) =>
  run<SavedGate | undefined>("gates", "readonly", (store) => store.get(id));

export const forgetGates = () =>
  run("gates", "readwrite", (store) => store.clear());

export const saveScan = (scan: Scan) =>
  run("scans", "readwrite", (store) => store.put(scan));

export const loadScans = (event: number) =>
  run<Scan[]>("scans", "readonly", (store) => store.getAll())
    .then((all) => all.filter((scan) => scan.event === event));

export const dropScans = (ids: readonly string[]) =>
  run("scans", "readwrite", (store) => {
    for (const id of ids) store.delete(id);
    return undefined;
  });
