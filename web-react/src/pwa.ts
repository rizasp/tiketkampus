// Pendaftaran service worker dan tawaran memuat versi baru.
import { create } from "zustand";

export const useUpdate = create<{ waiting: ServiceWorker | null }>(() =>
  ({ waiting: null }));

export function applyUpdate(): void {
  useUpdate.getState().waiting?.postMessage("activate");
}

export async function registerServiceWorker(): Promise<void> {
  if (!("serviceWorker" in navigator)) return;
  const registration = await navigator.serviceWorker.register(
    `${import.meta.env.BASE_URL}sw.js`);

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
