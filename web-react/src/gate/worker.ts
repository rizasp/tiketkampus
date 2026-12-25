// Program Go berjalan di worker, supaya membaca gambar tidak menahan
// layar. Satu pesan masuk untuk setiap panggilan, satu pesan keluar
// untuk jawabannya. Hanya berkas ini yang boleh menjalankan WebAssembly:
// izinnya ada di CSP berkas ini sendiri (gateWorker di security.go).
import wasmUrl from "./gate.wasm?url";
import "./wasm_exec.js"; // memasang globalThis.Go

declare const self: DedicatedWorkerGlobalScope & {
  gate: Record<string, (...args: unknown[]) => object>; // cmd/gate
};
declare const Go: new () => {
  importObject: WebAssembly.Imports;
  run: (instance: WebAssembly.Instance) => Promise<void>;
};

async function start() {
  const go = new Go();
  const { instance } = await WebAssembly.instantiateStreaming(
    fetch(wasmUrl), go.importObject); // dikompilasi sambil diunduh
  go.run(instance); // kembali begitu main menunggu; self.gate terpasang
}

const ready = start();

self.addEventListener("message", async ({ data: { id, call, args } }) => {
  try {
    await ready;
    self.postMessage({ id, ...self.gate[call]!(...args) });
  } catch (err) {
    console.error(err);
    self.postMessage({ id, error: String(err) });
  }
});
