// Petugas pintu, dengan program Go yang sesungguhnya: gate.wasm hasil
// npm run wasm, dijalankan tanpa worker.
import { generateKeyPairSync, sign } from "node:crypto";
import { readFile } from "node:fs/promises";
import "fake-indexeddb/auto";
import { screen } from "@testing-library/react";
import { beforeAll, beforeEach, expect, test } from "vitest";
import type { Machine } from "../src/gate/machine.ts";
import { Session } from "../src/gate/session.ts";
import { dropScans, forgetGates, loadScans } from "../src/gate/store.ts";
import "../src/gate/wasm_exec.js";
import { open, state } from "./server.tsx";

const keys = generateKeyPairSync("ed25519");
let machine: Machine;

beforeAll(async () => {
  type Reply = { value?: string; error?: string };
  const global = globalThis as unknown as {
    Go: new () => { importObject: WebAssembly.Imports;
      run: (instance: WebAssembly.Instance) => Promise<void> };
    gate: Record<string, (...args: unknown[]) => Reply>;
  };
  const go = new global.Go();
  const bytes = await readFile("src/gate/gate.wasm");
  const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
  go.run(instance);
  const ask = (name: string, ...args: unknown[]) => {
    const { value, error } = global.gate[name]!(...args);
    if (error) throw new Error(error);
    return value ?? "";
  };
  machine = {
    open: async (gate) => { ask("open", JSON.stringify(gate)); },
    read: async (image) => ask("read", image.data, image.width, image.height),
    check: async (...args) => JSON.parse(ask("check", ...args)),
  };
});

beforeEach(async () => {
  state.publicKey = keys.publicKey.export({ type: "spki", format: "der" })
    .subarray(-32).toString("base64");
  await forgetGates();
  await dropScans((await loadScans(1)).map((scan) => scan.id));
});

// Tanda tangan dibuat di sini, bukan oleh kode Go kita: bila bentuknya
// berubah di satu sisi, test ini yang mengetahuinya.
function pass(event: number, code: string): string {
  const body = Buffer.alloc(8);
  body.writeUInt32BE(event, 0);
  body.writeUInt32BE(1, 4);
  const data = Buffer.concat([body, Buffer.from(code.slice(3))]);
  const signature = sign(null, Buffer.concat([Buffer.from("TK1:"), data]),
    keys.privateKey);
  const bits = [...data, ...signature].map((byte) =>
    byte.toString(2).padStart(8, "0")).join("");
  return "TK1:" + (bits.match(/.{1,5}/g) ?? []).map((five) =>
    "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"[parseInt(five.padEnd(5, "0"), 2)],
  ).join("");
}

const A = "TK-AAAAAAAAAAAA";
const B = "TK-BBBBBBBBBBBB";

async function start() {
  const session = new Session(1, machine);
  await session.refresh();
  return session;
}

test("dengan jaringan: dicatat, dikirim, dan dicocokkan", async () => {
  const session = await start();
  expect(await session.decide(pass(1, A), "Utara")).toMatchObject(
    { verdict: "welcome", code: A, ticket_type_id: 1, sure: true });
  expect(state.sent).toMatchObject([{ gate: "Utara",
    check_ins: [{ ticket: pass(1, A) }] }]);
  expect(await loadScans(1)).toEqual([]);
  expect(await session.decide(pass(2, A), "Utara")).toMatchObject(
    { verdict: "wrong_event" });
  // Bit sisa di karakter terakhir tidak boleh membuat tulisan kedua.
  expect(await session.decide(pass(1, A).replace(/.$/, "B"), "Utara"))
    .toMatchObject({ verdict: "forged" });
});

test("tanpa jaringan: tetap memutuskan, lalu menyusul", async () => {
  const session = await start();
  state.offline = true;
  expect(await session.decide(pass(1, A), "Utara")).toMatchObject(
    { verdict: "welcome", sure: false });
  expect(await session.decide(pass(1, A), "Utara")).toMatchObject(
    { verdict: "used", first: { gate: "Utara" } });

  // Ponselnya mati dan dinyalakan lagi, masih tanpa jaringan.
  const again = new Session(1, machine);
  expect(await again.restore()).toBe(true);
  expect(await again.decide(pass(1, A), "Selatan")).toMatchObject(
    { verdict: "used", first: { gate: "Utara" } });
  expect(await again.decide(pass(1, B), "Selatan")).toMatchObject(
    { verdict: "welcome" });
  await expect(again.refresh()).rejects.toThrow("network");
  expect(await loadScans(1)).toHaveLength(2);

  state.offline = false;
  await again.refresh();
  expect(state.sent.map((batch) => batch.gate).sort())
    .toEqual(["Selatan", "Utara"]);
  expect(await loadScans(1)).toEqual([]);
});

test("bekal baru dari server tidak membuat pintu ini lupa", async () => {
  const session = await start();
  await session.decide(pass(1, A), "Utara");
  await session.refresh(); // disusun server sebelum kiriman kita tiba
  expect(session.gate?.entered).toHaveLength(1);
  state.offline = true;
  expect(await session.decide(pass(1, A), "Utara")).toMatchObject(
    { verdict: "used", first: { gate: "Utara" } });
  expect(await loadScans(1)).toEqual([]);
});

test("salinan yang sudah dipakai di pintu lain ditolak server", async () => {
  const session = await start();
  state.entered = [{ code: A, gate: "Selatan",
    at: "2099-02-13T09:00:00+07:00" }];
  expect(await session.decide(pass(1, A), "Utara")).toMatchObject(
    { verdict: "used", first: { gate: "Selatan" } });
});

test("kode yang diketik hanya dapat dijawab server", async () => {
  const session = await start();
  expect(await session.decide("tk aaaa aaaa aaaa", "Utara")).toMatchObject(
    { verdict: "welcome", code: A });
  state.offline = true;
  await expect(session.decide(B, "Utara")).rejects.toThrow("network");
  expect(await loadScans(1)).toEqual([]);
});

test("hanya panitianya yang melihat tautan ke pintu", async () => {
  state.signedIn = true;
  const rina = open("/events/1");
  await screen.findByText("Akun");
  await screen.findByText("Aula", { exact: false });
  expect(screen.queryByRole("link", { name: "Buka pintu masuk" })).toBeNull();
  rina.unmount();
  state.staff = true;
  open("/events/1");
  const link = await screen.findByRole("link", { name: "Buka pintu masuk" });
  expect(link.getAttribute("href")).toBe("/app/gate/1");
});
