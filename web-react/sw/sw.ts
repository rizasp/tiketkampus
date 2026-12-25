// Service worker TiketKampus. Hanya menyimpan kerangka aplikasi dan
// poster. Jawaban API tidak pernah disimpan di sini: isinya milik
// pengguna yang masuk, dan sisa kuota yang basi menyesatkan.
declare const self: ServiceWorkerGlobalScope;

// Diisi plugin di vite.config.ts saat build.
declare const __FILES__: string[]; // berkas JavaScript dan CSS
declare const __GATE__: string[]; // berkas halaman pintu saja
declare const __VERSION__: string; // berubah bila ada yang berubah

const SHELL = `tiketkampus-shell-${__VERSION__}`;
const POSTERS = "tiketkampus-posters";
const PAGE = "/app/";
const GATE = "tiketkampus-gate"; // program pintu, hanya untuk petugas
const GATE_PAGE = "/app/gate/0"; // semua nomor acara: halaman yang sama

self.addEventListener("install", (event) => {
  event.waitUntil((async () => {
    const cache = await caches.open(SHELL);
    await cache.addAll([PAGE, GATE_PAGE, ...__FILES__]);
    // Ponsel petugas: versi baru tidak boleh datang tanpa programnya.
    if (await caches.has(GATE)) await saveGate();
  })());
});

self.addEventListener("activate", (event) => {
  event.waitUntil((async () => {
    for (const name of await caches.keys()) {
      if (name.startsWith("tiketkampus-shell-") && name !== SHELL) {
        await caches.delete(name);
      }
    }
    if (!await caches.has(GATE)) return;
    const cache = await caches.open(GATE);
    for (const old of await cache.keys()) {
      if (!__GATE__.includes(new URL(old.url).pathname)) {
        await cache.delete(old);
      }
    }
  })());
});

self.addEventListener("fetch", (event) => {
  const { request } = event;
  const { origin, pathname } = new URL(request.url);
  if (request.method !== "GET" || origin !== location.origin) return;

  if (request.mode === "navigate") {
    if (pathname === "/app/event.html") return; // dialihkan server
    const gate = pathname.startsWith("/app/gate/");
    event.respondWith(fromShell(gate ? GATE_PAGE : PAGE, request));
  } else if (__FILES__.includes(pathname) || __GATE__.includes(pathname)) {
    event.respondWith(fromShell(pathname, request));
  } else if (pathname.startsWith("/app/posters/")) {
    event.respondWith(staleWhileRevalidate(event));
  }
});

// Kerangka dan berkasnya selalu dari versi yang sama. Jaringan hanya
// dipakai bila browser telah menghapus cache.
async function fromShell(key: string, request: Request) {
  const cache = await caches.open(__GATE__.includes(key) ? GATE : SHELL);
  return await cache.match(key) ?? fetch(request);
}

// Dipanggil saat halaman pintu dibuka: sesudah ini ia dapat dibuka lagi
// tanpa jaringan.
async function saveGate() {
  const cache = await caches.open(GATE);
  await cache.addAll(__GATE__);
}

async function staleWhileRevalidate(event: FetchEvent) {
  const cache = await caches.open(POSTERS);
  const saved = await cache.match(event.request);
  const fresh = fetch(event.request).then(async (response) => {
    if (response.ok) await cache.put(event.request, response.clone());
    return response;
  });
  if (!saved) return fresh;
  event.waitUntil(fresh.catch(() => {}));
  return saved;
}

self.addEventListener("message", (event) => {
  if (event.data === "activate") self.skipWaiting();
  if (event.data === "gate") {
    event.waitUntil(saveGate().then(
      () => event.ports[0]?.postMessage(true),
      () => event.ports[0]?.postMessage(false)));
  }
});

// Browser dengan Declarative Web Push menampilkan pengingat sendiri;
// dua event ini hanya untuk browser lain.
self.addEventListener("push", (event) => {
  const { title, navigate, ...options } = event.data!.json().notification;
  event.waitUntil(self.registration.showNotification(title, {
    ...options, icon: "/app/icons/192.png", data: navigate }));
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const url: string = event.notification.data;
  event.waitUntil((async () => {
    const pages = await self.clients.matchAll({ type: "window" });
    const open = pages.find((page) => page.url === url);
    await (open ? open.focus() : self.clients.openWindow(url));
  })());
});

export {}; // berkas ini modul bagi TypeScript; tidak mengekspor apa pun
