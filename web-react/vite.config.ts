import { createHash } from "node:crypto";
import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { brotliCompressSync, constants, gzipSync } from "node:zlib";
import react from "@vitejs/plugin-react";
import type { Plugin } from "vite";
import { defineConfig } from "vitest/config";

const BASE = "/app/"; // server Go menyajikan hasil build di sini

// Hanya diunduh ponsel petugas pintu (Subbab 26.7).
const FOR_GATE = /^assets\/(gate|worker)-.+\.(js|css|wasm)$/;

// Memberi tahu service worker nama semua berkas hasil build. Isi yang
// berubah mengubah __VERSION__, sehingga browser melihat sw.js baru.
function serviceWorker(): Plugin {
  return {
    name: "service-worker",
    enforce: "post",
    generateBundle(_, bundle) {
      const hash = createHash("sha256");
      const files: string[] = [];
      const gate: string[] = [];
      for (const [name, file] of Object.entries(bundle)) {
        hash.update(file.type === "chunk" ? file.code : file.source);
        if (FOR_GATE.test(name)) gate.push(BASE + name);
        else if (/\.(js|css)$/.test(name) && name !== "sw.js") {
          files.push(BASE + name);
        }
      }
      const sw = bundle["sw.js"];
      if (sw?.type !== "chunk") throw new Error("sw.js tidak dibuat");
      sw.code = `const __FILES__ = ${JSON.stringify(files)};\n`
        + `const __GATE__ = ${JSON.stringify(gate)};\n`
        + `const __VERSION__ = "${hash.digest("hex").slice(0, 12)}";\n`
        + sw.code;
    },
  };
}

// Saat pengembangan: /app/gate/7 dijawab gate.html, seperti di server Go.
function gatePage(): Plugin {
  return {
    name: "gate-page",
    configureServer({ middlewares }) {
      middlewares.use((request, _, next) => {
        request.url = request.url?.replace(/^\/app\/gate\/\d+$/,
          "/app/gate.html");
        next();
      });
    },
  };
}

// Menyimpan setiap berkas di assets/ dalam bentuk terkompresi juga.
// Isinya tidak pernah berubah, jadi cukup dikompresi satu kali di sini
// sekuat-kuatnya, bukan untuk setiap pengunjung. Build gagal bila yang
// harus diunduh melewati anggaran di docs/kinerja.md.
const BUDGET = 130_000; // byte JavaScript dan CSS, sesudah Brotli

function precompress(): Plugin {
  return {
    name: "precompress",
    apply: "build",
    writeBundle({ dir = "dist" }, bundle) {
      let total = 0;
      for (const name of Object.keys(bundle)) {
        if (!/^assets\/.+\.(js|css|wasm)$/.test(name)) continue;
        const body = readFileSync(join(dir, name));
        // Tingkat 11 menghemat 13 persen lagi untuk berkas .wasm kita,
        // tetapi memerlukan 20 detik setiap kali membangun.
        const wasm = name.endsWith(".wasm");
        const small = brotliCompressSync(body, { params: {
          [constants.BROTLI_PARAM_QUALITY]: wasm ? 9 : 11 } });
        if (!FOR_GATE.test(name)) total += small.length;
        writeFileSync(join(dir, `${name}.br`), small);
        writeFileSync(join(dir, `${name}.gz`),
          gzipSync(body, { level: 9 }));
      }
      if (total > BUDGET) this.error(`${total} byte, batasnya ${BUDGET}`);
    },
  };
}

export default defineConfig({
  base: BASE,
  publicDir: "../web/public", // poster yang sama dengan Bab 4
  plugins: [react(), gatePage(), serviceWorker(), precompress()],
  build: {
    rolldownOptions: {
      input: { main: "index.html", gate: "gate.html", sw: "sw/sw.ts" },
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
  worker: { format: "es" },
  test: { environment: "jsdom" },
});
