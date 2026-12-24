// Klien API TiketKampus. Semua tipe berasal dari schema.d.ts yang
// dibangkitkan dari openapi.yaml (npm run api:types), sehingga
// perubahan kontrak langsung terlihat sebagai kesalahan kompilasi.
import createClient, { type Middleware } from "openapi-fetch";
import type { components, paths } from "./schema.d.ts";

export type Event = components["schemas"]["Event"];
export type Order = components["schemas"]["Order"];
export type Problem = components["schemas"]["Problem"];

/** Kesalahan dari API, membawa problem+json apa adanya. */
export class ApiError extends Error {
  readonly problem: Problem;
  constructor(problem: Problem) {
    super(problem.detail ?? problem.title);
    this.problem = problem;
  }
  /** Jenis masalah tanpa awalan URI, mis. "sold-out". */
  get kind(): string {
    return this.problem.type.split("/").pop() ?? "";
  }
}

export function createApi(baseUrl = "", cookie?: string) {
  const api = createClient<paths>({ baseUrl, credentials: "include" });
  if (cookie) {
    // Di browser cookie dikirim otomatis; di Node kita pasang sendiri.
    const withCookie: Middleware = {
      onRequest({ request }) {
        request.headers.set("Cookie", cookie);
        return request;
      },
    };
    api.use(withCookie);
  }
  return api;
}

export type Api = ReturnType<typeof createApi>;

/** Mengambil semua acara mendatang dengan mengikuti field next. */
export async function allEvents(api: Api): Promise<Event[]> {
  const out: Event[] = [];
  let cursor: string | undefined;
  do {
    const { data, error } = await api.GET("/api/v1/events", {
      params: { query: { limit: 2, cursor } },
    });
    if (error) throw new ApiError(error);
    out.push(...data.items);
    cursor = data.next
      ? new URL(data.next, "http://x").searchParams.get("cursor") ??
        undefined
      : undefined;
  } while (cursor);
  return out;
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

/**
 * Memesan tiket. Satu Idempotency-Key dibuat untuk satu niat memesan
 * dan dipakai ulang pada setiap percobaan, sehingga gangguan jaringan
 * tidak pernah menghasilkan pesanan ganda.
 */
export async function placeOrder(api: Api, ticketTypeId: number,
    quantity: number): Promise<Order> {
  const key = `"${crypto.randomUUID()}"`;
  for (let attempt = 1; ; attempt++) {
    try {
      const { data, error, response } = await api.POST("/api/v1/orders", {
        params: { header: { "Idempotency-Key": key } },
        body: { ticket_type_id: ticketTypeId, quantity },
      });
      if (data && "tickets" in data) return data;
      // 202 berarti masuk antrean, dan hanya dijawab bila kita
      // mengirim Prefer (Subbab 15.10). Halaman ini tidak pernah.
      if (data) throw new Error("jawaban 202 tidak diminta");
      if (response.status === 429 && attempt < 3) {
        await sleep(1000 * Number(response.headers.get("Retry-After")));
        continue;
      }
      throw new ApiError(error);
    } catch (e) {
      // TypeError = jaringan gagal; aman diulang dengan kunci sama.
      if (e instanceof TypeError && attempt < 3) {
        await sleep(500 * 2 ** attempt);
        continue;
      }
      throw e;
    }
  }
}
