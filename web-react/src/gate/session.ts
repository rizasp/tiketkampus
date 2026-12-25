// Keputusan di satu pintu: ponsel dulu, server bila sempat.
import { checkIn, getGate, type CheckInResult } from "../api/client.ts";
import type { Machine, Result } from "./machine.ts";
import {
  dropScans, loadGate, loadScans, saveGate, saveScan,
  type Entry, type Gate, type Scan,
} from "./store.ts";

export const PATIENCE = 1500; // menunggu server sesudah ponsel setuju
const BATCH = 100; // sama dengan maxScans di server

export type Decision = Omit<Result, "verdict"> & {
  verdict: Result["verdict"] | "unknown";
  sure: boolean; // server sudah ikut menjawab
};

export class Session {
  readonly event: number;
  readonly machine: Machine;
  gate?: Gate;
  savedAt = 0;

  constructor(event: number, machine: Machine) {
    this.event = event;
    this.machine = machine;
  }

  // Bekal lama dibuka lebih dulu, jadi pintu siap tanpa menunggu.
  async restore(): Promise<boolean> {
    const saved = await loadGate(this.event);
    if (saved) await this.use(saved.gate, saved.savedAt);
    return saved !== undefined;
  }

  // Mengirim yang tertunda, lalu mengambil bekal terbaru.
  async refresh(): Promise<void> {
    await this.send();
    const gate = await getGate(this.event);
    await saveGate(gate);
    await this.use(gate, Date.now());
  }

  // Bekal baru tidak boleh membuat pintu ini lupa: yang masuk di sini
  // mungkin belum terkirim, atau terkirim sesudah bekalnya disusun.
  private use(gate: Gate, savedAt: number) {
    return this.alone(async () => {
      const mine = await loadScans(this.event);
      const all = [...gate.entered, ...this.gate?.entered ?? [], ...mine];
      const entered = new Map<string, Entry>();
      for (const { code, gate, at } of all) {
        if (!entered.has(code)) entered.set(code, { code, gate, at });
      }
      this.gate = { ...gate, entered: [...entered.values()] };
      this.savedAt = savedAt;
      await this.machine.open(this.gate);
    });
  }

  // Memeriksa satu e-tiket dan mengganti bekal tidak boleh berselang-
  // seling: yang baru saja masuk akan terlupa.
  private turn: Promise<unknown> = Promise.resolve();
  private alone<T>(work: () => Promise<T>): Promise<T> {
    const result = this.turn.then(work);
    this.turn = result.catch(() => {});
    return result;
  }

  async decide(text: string, gateName: string): Promise<Decision> {
    const now = new Date();
    const at = now.toISOString();
    const scan = { id: crypto.randomUUID(), event: this.event,
      gate: gateName, ticket: text, at };
    const result = await this.alone(async () => {
      const answer = await this.machine.check(text, gateName,
        now.getTime());
      if (answer.verdict === "welcome") {
        // Dicatat sebelum orangnya dipersilakan masuk, bukan sesudahnya.
        const code = answer.code!;
        await saveScan({ ...scan, code });
        this.gate?.entered.push({ code, gate: gateName, at });
      }
      return answer;
    });
    if (result.verdict === "unsigned") { // hanya server yang tahu
      const [answer] = await this.report([scan]);
      return merge(result, answer!);
    }
    if (result.verdict !== "welcome") return { ...result, sure: true };
    const answer = await Promise.race([
      this.send().then((all) => all.find((one) => one.id === scan.id))
        .catch(() => undefined),
      new Promise<undefined>((resolve) => {
        setTimeout(resolve, PATIENCE);
      }),
    ]);
    return answer ? merge(result, answer) : { ...result, sure: false };
  }

  // Aman dipanggil bersamaan dan diulang: server mengenali id-nya.
  async send(): Promise<CheckInResult[]> {
    const answers: CheckInResult[] = [];
    let left = await loadScans(this.event);
    while (left[0]) {
      const { gate } = left[0]; // satu kiriman untuk satu nama pintu
      const part = left.filter((scan) => scan.gate === gate)
        .slice(0, BATCH);
      answers.push(...await this.report(part));
      await dropScans(part.map((scan) => scan.id));
      left = left.filter((scan) => !part.includes(scan));
    }
    return answers;
  }

  private report(scans: Omit<Scan, "code">[]) { // semuanya dari satu pintu
    return checkIn(this.event, { gate: scans[0]!.gate,
      check_ins: scans.map(({ id, ticket, at }) => ({ id, ticket, at })) });
  }
}

const verdicts = { accepted: "welcome", duplicate: "used",
  revoked: "revoked", unknown: "unknown" } as const;

function merge(result: Result, answer: CheckInResult): Decision {
  return { ...result, verdict: verdicts[answer.result],
    first: answer.first, sure: true };
}
