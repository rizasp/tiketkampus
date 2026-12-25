// Pintu ke program Go: mengubah pertukaran pesan dengan worker menjadi
// fungsi biasa.
import type { Gate } from "./store.ts";
import workerUrl from "./worker.ts?worker&url";

export type Verdict = "welcome" | "used" | "revoked" | "wrong_event"
  | "forged" | "unsigned" | "not_ticket";

export interface Result { // sama dengan pass.Result
  verdict: Verdict;
  code?: string;
  ticket_type_id?: number;
  first?: { gate: string; at: string };
}

export interface Machine {
  open(gate: Gate): Promise<void>;
  read(image: ImageData): Promise<string>; // "" = tidak ada QR
  check(text: string, gateName: string, at: number): Promise<Result>;
}

const policy = window.trustedTypes?.createPolicy("gate", {
  createScriptURL: (url) => {
    if (url !== workerUrl) throw new TypeError(`bukan pekerja: ${url}`);
    return url;
  },
});

export function startMachine(): Machine {
  const worker = new Worker(policy?.createScriptURL(workerUrl) ?? workerUrl,
    { type: "module" });

  const waiting = new Map<number, {
    resolve: (value: never) => void; reject: (reason: unknown) => void }>();
  let last = 0;
  worker.addEventListener("message", ({ data: { id, value, error } }) => {
    const call = waiting.get(id);
    waiting.delete(id);
    if (error) call?.reject(new Error(error));
    else call?.resolve(value as never);
  });
  worker.addEventListener("error", (event) => {
    for (const call of waiting.values()) call.reject(event);
    waiting.clear();
  });
  function ask<T>(call: string, args: unknown[], move: Transferable[] = []) {
    return new Promise<T>((resolve, reject) => {
      waiting.set(++last, { resolve, reject });
      worker.postMessage({ id: last, call, args }, move);
    });
  }
  return {
    open: (gate) => ask("open", [JSON.stringify(gate)]),
    // Piksel dipindahkan ke worker, bukan disalin.
    read: ({ data, width, height }) =>
      ask("read", [data, width, height], [data.buffer]),
    check: async (text, gateName, at) =>
      JSON.parse(await ask("check", [text, gateName, at])),
  };
}
