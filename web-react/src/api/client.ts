// Satu-satunya berkas yang tahu alamat dan perilaku API. Semua tipe
// berasal dari schema.d.ts, hasil npm run api:types.
import createClient from "openapi-fetch";
import type { components, paths } from "./schema.d.ts";
import { readEvents } from "./sse.ts";

type Schemas = components["schemas"];
export type Event = Schemas["Event"];
export type EventItem = Schemas["EventItem"];
export type TicketType = Schemas["TicketType"];
export type TicketTypeList = Schemas["TicketTypeList"];
export type Order = Schemas["Order"];
export type User = Schemas["User"];
export type Consent = Schemas["Consent"];
export type AssistantOffer = Schemas["AssistantOffer"];
export type AssistantResult = Schemas["AssistantResult"];
export interface AssistantSource { event_id: number; title: string }
type Problem = Schemas["Problem"];

export class ApiError extends Error {
  readonly kind: string; // mis. "sold-out", "network", "timeout"
  readonly retryAfter: number; // detik; 0 bila tidak disebutkan

  constructor(kind: string, cause?: unknown, retryAfter = 0) {
    super(kind, { cause });
    this.name = "ApiError";
    this.kind = kind;
    this.retryAfter = retryAfter;
  }
}

const temporary = new Set(["network", "timeout", "server-error",
  "http-502", "http-503", "http-504"]);

export const isTemporary = (err: unknown) =>
  err instanceof ApiError && temporary.has(err.kind);

const TIMEOUT = 8000;

const api = createClient<paths>({
  baseUrl: location.origin,
  fetch: (request) => fetch(request, {
    signal: AbortSignal.any([request.signal, AbortSignal.timeout(TIMEOUT)]),
  }),
});

// Jawaban asisten mengalir lebih lama daripada TIMEOUT.
const streaming = createClient<paths>({
  baseUrl: location.origin, fetch: (request) => fetch(request),
});

interface Answer<T> { data?: T; error?: Problem; response: Response }

// Mengubah jawaban openapi-fetch menjadi data atau ApiError.
const unwrap = async <T>(call: Promise<Answer<T>>): Promise<T> =>
  (await settle(call)).data;

async function settle<T>(call: Promise<Answer<T>>) {
  let answer: Answer<T>;
  try {
    answer = await call;
  } catch (err) {
    if (!(err instanceof Error) || err.name === "AbortError") throw err;
    const kind = err.name === "TimeoutError" ? "timeout" : "network";
    throw new ApiError(kind, err);
  }
  const { data, error, response } = answer;
  const retryAfter = Number(response.headers.get("Retry-After")) || 0;
  if (response.ok) return { data: data as T, retryAfter };
  // Proxy di depan server dapat menjawab dengan HTML, bukan problem.
  const kind = error?.type?.split("/").pop() ?? `http-${response.status}`;
  throw new ApiError(kind, error, retryAfter);
}

export async function getEvents(signal: AbortSignal): Promise<EventItem[]> {
  const events: EventItem[] = [];
  let cursor: string | undefined;
  do {
    const page = await unwrap(api.GET("/api/v1/events", {
      signal, params: { query: { limit: 100, cursor } },
    }));
    events.push(...page.items);
    cursor = nextCursor(page.next);
  } while (cursor);
  return events;
}

export function nextCursor(next: string | undefined): string | undefined {
  if (!next) return undefined;
  const { searchParams } = new URL(next, location.origin);
  return searchParams.get("cursor") ?? undefined;
}

export const getEvent = (id: number, signal: AbortSignal) =>
  unwrap(api.GET("/api/v1/events/{id}", {
    signal, params: { path: { id } } }));

export const getTicketTypes = (id: number, signal: AbortSignal) =>
  unwrap(api.GET("/api/v1/events/{id}/ticket-types", {
    signal, params: { path: { id } } })).then((list) => list.items);

export async function getMe(signal: AbortSignal): Promise<User | null> {
  try {
    return await unwrap(api.GET("/api/v1/users/me", { signal }));
  } catch (err) {
    // Belum masuk adalah jawaban, bukan kegagalan.
    if (err instanceof ApiError && err.kind === "unauthenticated") {
      return null;
    }
    throw err;
  }
}

export const renameMe = (name: string) =>
  unwrap(api.PATCH("/api/v1/users/me", {
    body: { name },
    headers: { "Content-Type": "application/merge-patch+json" } }));

export const getNewsletterConsent = (signal: AbortSignal) =>
  unwrap(api.GET("/api/v1/users/me/consents/newsletter", { signal }));

export const setNewsletterConsent = (body: Schemas["ConsentAnswer"]) =>
  unwrap(api.PUT("/api/v1/users/me/consents/newsletter", { body }));

export const exportMyData = (password: string) =>
  unwrap(api.POST("/api/v1/users/me/export", { body: { password } }));

export const eraseMyAccount = (password: string) =>
  unwrap(api.POST("/api/v1/users/me/erasure", { body: { password } }));

export const login = (body: { email: string; password: string }) =>
  unwrap(api.POST("/api/v1/sessions", { body }));

export const logout = () =>
  unwrap(api.DELETE("/api/v1/sessions/current"));

export const getOrders = (cursor: string | undefined, signal: AbortSignal) =>
  unwrap(api.GET("/api/v1/orders", {
    signal, params: { query: { limit: 10, cursor } } }));

// Untuk salinan offline: satu halaman besar sudah cukup.
export const getLatestOrders = (signal: AbortSignal) =>
  unwrap(api.GET("/api/v1/orders", {
    signal, params: { query: { limit: 100 } } })).then((list) => list.items);

export const getPushKey = () =>
  unwrap(api.GET("/api/v1/push/key")).then((body) => body.public_key);

export const subscribePush = (body: Schemas["PushSubscription"]) =>
  unwrap(api.POST("/api/v1/push/subscriptions", { body }));

export const unsubscribePush = (endpoint: string) =>
  unwrap(api.DELETE("/api/v1/push/subscriptions", {
    params: { query: { endpoint } } }));

// Memesan, dan menunggu giliran bila tiketnya dijual lewat antrean.
// Hasilnya nomor pesanan. Bila gagal di tengah jalan, panggilan ulang
// dengan key yang sama kembali ke tempat yang sama di antrean.
export async function placeOrder(
  ticketTypeId: number, quantity: number, key: string,
  onQueue: (position: number) => void = () => {},
): Promise<number> {
  const { data, retryAfter } = await settle(api.POST("/api/v1/orders", {
    params: { header: {
      "Idempotency-Key": `"${key}"`, Prefer: "respond-async" } },
    body: { ticket_type_id: ticketTypeId, quantity },
  }));
  if (!("state" in data)) return data.id; // 201: langsung jadi

  let place = data;
  let wait = retryAfter;
  while (place.state === "queued") {
    onQueue(place.position ?? 1);
    await sleep(Math.max(1, wait) * 1000);
    try {
      const answer = await settle(api.GET("/api/v1/order-requests/{id}",
        { params: { path: { id: place.id } } }));
      place = answer.data;
      wait = answer.retryAfter;
    } catch (err) {
      // Tempat kita tidak hilang karena satu pertanyaan tidak terjawab.
      if (wait >= 30 || !isTemporary(err)) throw err;
      wait = Math.max(1, wait) * 2;
    }
  }
  if (place.order_id === undefined) {
    throw new ApiError(place.problem ?? "other");
  }
  return place.order_id;
}

const sleep = (ms: number) =>
  new Promise((resolve) => { setTimeout(resolve, ms); });

export const payOrder = (id: number) =>
  unwrap(api.POST("/api/v1/orders/{id}/payment", {
    params: { path: { id } } })).then((page) => page.url);

export const extendOrder = (id: number) =>
  unwrap(api.POST("/api/v1/orders/{id}/extend", {
    params: { path: { id } } }));

export const cancelOrder = (id: number) =>
  unwrap(api.POST("/api/v1/orders/{id}/cancel", {
    params: { path: { id } } }));

export const getEventInfo = (id: number, signal: AbortSignal) =>
  unwrap(api.GET("/api/v1/events/{id}/info", {
    signal, params: { path: { id } } })).then((list) => list.items);

// Bentuk setiap peristiwa dijelaskan di openapi.yaml (askAssistant).
export type AssistantEvent =
  | { name: "start"; data: { id: string; conversation_id: string } }
  | { name: "status"; data: "events" | "info" }
  | { name: "text"; data: string }
  | { name: "offer"; data: AssistantOffer }
  | { name: "done"; data: {
      id: string; sources: AssistantSource[]; cut: boolean } }
  | { name: "results"; data: AssistantResult[] }
  | { name: "error"; data: string };

export type CheckInResult = Schemas["CheckInResults"]["items"][number];

export const getGate = (id: number) =>
  unwrap(api.GET("/api/v1/events/{id}/gate", {
    params: { path: { id } } }));

export const checkIn = (id: number, body: Schemas["CheckInBatch"]) =>
  unwrap(api.POST("/api/v1/events/{id}/check-ins", {
    params: { path: { id } }, body })).then((list) => list.items);

export async function* askAssistant(
  question: string, conversation_id: string | undefined,
  signal: AbortSignal,
): AsyncGenerator<AssistantEvent> {
  const body = await unwrap(streaming.POST("/api/v1/assistant/messages", {
    signal, parseAs: "stream", body: { question, conversation_id } }));
  if (body) yield* readEvents(body) as AsyncGenerator<AssistantEvent>;
}

export const rateAnswer = (id: string, rating: 1 | -1) =>
  unwrap(api.PUT("/api/v1/assistant/messages/{id}/rating", {
    params: { path: { id } }, body: { rating } }));

export const forgetConversation = (id: string) =>
  unwrap(api.DELETE("/api/v1/assistant/conversations/{id}", {
    params: { path: { id } } }));
