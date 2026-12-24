import { createHash } from "node:crypto";
import react from "@vitejs/plugin-react";
import type { Plugin } from "vite";
import { defineConfig } from "vitest/config";

const BASE = "/app/"; // server Go menyajikan hasil build di sini

// Memberi tahu service worker nama semua berkas hasil build. Isi yang
// berubah mengubah __VERSION__, sehingga browser melihat sw.js baru.
function serviceWorker(): Plugin {
  return {
    name: "service-worker",
    enforce: "post",
    generateBundle(_, bundle) {
      const hash = createHash("sha256");
      const files: string[] = [];
      for (const [name, file] of Object.entries(bundle)) {
        hash.update(file.type === "chunk" ? file.code : file.source);
        if (/\.(js|css)$/.test(name) && name !== "sw.js") {
          files.push(BASE + name);
        }
      }
      const sw = bundle["sw.js"];
      if (sw?.type !== "chunk") throw new Error("sw.js tidak dibuat");
      sw.code = `const __FILES__ = ${JSON.stringify(files)};\n`
        + `const __VERSION__ = "${hash.digest("hex").slice(0, 12)}";\n`
        + sw.code;
    },
  };
}

export default defineConfig({
  base: BASE,
  publicDir: "../web/public", // poster yang sama dengan Bab 4
  plugins: [react(), serviceWorker()],
  build: {
    rolldownOptions: {
      input: { main: "index.html", sw: "sw/sw.ts" },
      output: { // alamat sw.js harus tetap dari versi ke versi
        entryFileNames: ({ name }) =>
          name === "sw" ? "sw.js" : "assets/[name]-[hash].js",
      },
    },
  },
  server: {
    fs: { allow: [".."] }, // web/style.css dipakai bersama
    // Origin browser tetap satu, jadi cookie sesi bekerja tanpa CORS.
    proxy: { "/api": "http://localhost:8080" },
  },
  test: { environment: "jsdom" },
});
