// Satu-satunya berkas yang tahu alamat dan perilaku API.
import * as z from "zod";
import {
  eventPageSchema, eventSchema, ticketTypeListSchema,
  type Event, type EventPage,
} from "./schema.ts";

export type ErrorKind = "network" | "timeout" | "http" | "format";

interface ApiErrorOptions {
  cause?: unknown;
  status?: number;
}

export class ApiError extends Error {
  readonly kind: ErrorKind;
  readonly status: number | undefined;

  constructor(
    kind: ErrorKind, message: string, options: ApiErrorOptions = {},
  ) {
    super(message, { cause: options.cause });
    this.name = "ApiError";
    this.kind = kind;
    this.status = options.status;
  }
}

function classify(err: unknown): unknown {
  if (!(err instanceof Error)) return err;
  switch (err.name) {
    case "TimeoutError":
      return new ApiError("timeout", "Server terlalu lama menjawab.",
        { cause: err });
    case "SyntaxError":
      return new ApiError("format", "Jawaban server tidak dikenali.",
        { cause: err });
    case "TypeError":
      return new ApiError("network", "Server tidak dapat dihubungi.",
        { cause: err });
    default:
      return err;
  }
}

export interface RequestOptions {
  timeout?: number; // milidetik
}

async function getJSON<T>(
  path: string, schema: z.ZodType<T>,
  { timeout = 8000 }: RequestOptions = {},
): Promise<T> {
  let body: unknown;
  try {
    const res = await fetch(path, {
      headers: { Accept: "application/json" },
      signal: AbortSignal.timeout(timeout),
    });
    if (!res.ok) {
      throw new ApiError("http", `Server menjawab ${res.status}.`,
        { status: res.status });
    }
    body = await res.json();
  } catch (err) {
    throw classify(err);
  }
  const result = schema.safeParse(body);
  if (!result.success) {
    throw new ApiError("format", "Jawaban server tidak dikenali.",
      { cause: result.error });
  }
  return result.data;
}

// Semua acara mendatang: ikuti next sampai halaman terakhir.
export async function getEvents(
  options?: RequestOptions,
): Promise<Event[]> {
  const events: Event[] = [];
  let path: string | undefined = "/api/v1/events?limit=100";
  while (path !== undefined) {
    const page: EventPage = await getJSON(path, eventPageSchema, options);
    events.push(...page.items);
    path = page.next;
  }
  return events;
}

// Satu acara. Jenis tiket diambil terpisah karena sisa kuotanya tidak
// boleh disimpan cache, sedangkan data acaranya boleh.
export async function getEvent(
  id: number, options?: RequestOptions,
): Promise<Event> {
  const path = `/api/v1/events/${id}`;
  const [event, types] = await Promise.all([
    getJSON(path, eventSchema, options),
    getJSON(`${path}/ticket-types`, ticketTypeListSchema, options),
  ]);
  return { ...event, ticket_types: types.items };
}

// Pesan untuk pengguna; rincian teknisnya cukup di Console.
export function userMessage(err: unknown): string {
  return err instanceof ApiError ? err.message : "Terjadi kesalahan.";
}
