// Pendaftaran service worker dan tawaran memuat versi baru.
import { create } from "zustand";

export const useUpdate = create<{ waiting: ServiceWorker | null }>(() =>
  ({ waiting: null }));

export function applyUpdate(): void {
  useUpdate.getState().waiting?.postMessage("activate");
}

interface SwPolicy { createScriptURL(url: string): string }
declare global { // belum ada di tipe bawaan TypeScript
  interface Window {
    trustedTypes?: { createPolicy(name: string, rules: SwPolicy): SwPolicy };
  }
}

// CSP menolak string biasa sebagai alamat skrip (Trusted Types, Subbab
// 19.4). Kebijakan "sw" hanya meloloskan satu alamat ini.
const script = `${import.meta.env.BASE_URL}sw.js`;
const policy = window.trustedTypes?.createPolicy("sw", {
  createScriptURL: (url) => {
    if (url !== script) throw new TypeError(`bukan service worker: ${url}`);
    return url;
  },
});

export async function registerServiceWorker(): Promise<void> {
  if (!("serviceWorker" in navigator)) return;
  const registration = await navigator.serviceWorker.register(
    policy?.createScriptURL(script) ?? script);

  const offer = () => useUpdate.setState({ waiting: registration.waiting });
  offer(); // mungkin sudah menunggu sejak kunjungan lalu
  registration.addEventListener("updatefound", () => {
    registration.installing?.addEventListener("statechange", offer);
  });

  // Aplikasi terpasang jarang dimuat ulang: periksa saat dibuka lagi.
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden) registration.update().catch(() => {});
  });

  // Kunjungan pertama belum punya pengendali: tidak perlu dimuat ulang.
  let reload = navigator.serviceWorker.controller !== null;
  navigator.serviceWorker.addEventListener("controllerchange", () => {
    if (reload) location.reload();
    reload = false;
  });
}

// Menyimpan halaman pintu untuk dibuka tanpa jaringan. Hasilnya false
// bila gagal, atau bila browser tidak punya service worker.
export async function saveGatePage(): Promise<boolean> {
  if (!("serviceWorker" in navigator)) return false;
  const { active } = await navigator.serviceWorker.ready;
  // Minta agar tidak dibuang diam-diam. Tidak ditunggu: Firefox bertanya
  // dulu kepada penggunanya, dan boleh jadi tidak pernah dijawab.
  navigator.storage?.persist?.().catch(console.error);
  return new Promise((resolve) => {
    const { port1, port2 } = new MessageChannel();
    port1.onmessage = (event) => resolve(event.data);
    active!.postMessage("gate", [port2]);
  });
}
