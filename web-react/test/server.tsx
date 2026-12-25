// Server tiruan dan pembuka halaman, dipakai semua tes antarmuka.
import { QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createMemoryRouter, RouterProvider } from "react-router";
import { afterEach, beforeEach, vi } from "vitest";
import { createQueryClient } from "../src/api/queries.ts";
import type { components, operations } from "../src/api/schema.d.ts";
import { useCart } from "../src/cart.ts";
import { setLanguage } from "../src/i18n/index.ts";
import { routes } from "../src/routes.tsx";

type Schemas = components["schemas"];

const event = { id: 1, title: "Seminar Web", venue: "Aula", category: "",
  starts_at: "2099-02-13T09:00:00+07:00", description: "", organizer_id: 1 };
const types = [
  { id: 1, name: "Umum", price: 50000, left: 9 },
  { id: 2, name: "Mahasiswa", price: 25000, left: 3 },
];
const placed = { id: 9, event, ticket_type_id: 1, ticket_type: "Umum",
  quantity: 1, unit_price: 50000, total: 50000,
  created_at: "2099-01-01T09:30:00+07:00" };
const rina = { id: 4, name: "Rina", email: "rina@mhs.example",
  role: "attendee" } as const;

// Diubah tes untuk memilih keadaan server, atau dibaca sesudahnya.
export const state = {
  signedIn: false,
  staff: false,
  publicKey: "",
  offline: false,
  soldOut: new Set<number>(),
  orders: [] as { key: string | null; body: string }[],
  status: "paid" as Schemas["Order"]["status"],
  expiresIn: 1800,
  queue: 0, // panjang antrean; 0 = langsung 201
  extended: 0,
  questions: [] as unknown[],
  reply: [] as [name: string, data: unknown][],
  hang: false, // aliran asisten dibiarkan terbuka
  quota: true,
  rating: 0,
  forgotten: false,
  newsletter: false,
  erased: false,
  entered: [] as Schemas["Entry"][],
  sent: [] as Schemas["CheckInBatch"][],
};

// Aliran asisten. Potongannya sengaja tidak jatuh di batas peristiwa.
function sse(events: typeof state.reply, signal: AbortSignal) {
  const bytes = new TextEncoder().encode(events.map(([name, data]) =>
    `event: ${name}\ndata: ${JSON.stringify(data)}\n\n`).join(""));
  return new Response(new ReadableStream({
    start(stream) {
      for (let i = 0; i < bytes.length; i += 7) {
        stream.enqueue(bytes.slice(i, i + 7));
      }
      if (!state.hang) stream.close();
      signal.addEventListener("abort", () => stream.error(signal.reason));
    },
  }));
}

const problem = (status: number, slug: string) =>
  Response.json({ type: `https://x.example/problems/${slug}`, status },
    { status });

const current = () => ({ ...placed, status: state.status,
  tickets: state.status === "paid" ? ["TK-1"] : [],
  deadline: state.status !== "pending" ? undefined : {
    expires_at: `2099-01-01T10:${10 + state.extended}:00+07:00`,
    expires_in: state.expiresIn, can_extend: true } });

const consent = () => ({ purpose: "newsletter" as const,
  granted: state.newsletter, notice: "2026-12-24" });

const inQueue = () => state.queue > 0
  ? reply("placeOrder", 202,
    { id: "q1", state: "queued", position: state.queue-- })
  : reply("getOrderRequest", 200,
    { id: "q1", state: "succeeded", order_id: 9 });

// Isi respons menurut kontrak, dari schema.d.ts. Server tiruan yang
// mengarang bentuk jawabannya ditolak oleh npm run typecheck.
type Body<Op extends keyof operations, Status extends PropertyKey> =
  operations[Op]["responses"] extends { [S in Status]:
    { content: { "application/json": infer Json } } } ? Json : never;

const reply = <Op extends keyof operations, Status extends 200 | 201 | 202>(
  _: Op, status: Status, body: Body<Op, Status>,
) => Response.json(body, { status });

async function server(input: RequestInfo | URL): Promise<Response> {
  if (state.offline) throw new TypeError("Failed to fetch");
  const request = input as Request;
  const route = `${request.method} ${new URL(request.url).pathname}`;
  switch (route) {
    case "GET /api/v1/events":
      return reply("listEvents", 200,
        { items: [{ ...event, ticket_types: types }] });
    case "GET /api/v1/events/1": return reply("getEvent", 200, event);
    case "GET /api/v1/events/1/ticket-types":
      return reply("listTicketTypes", 200, { items: types });
    case "GET /api/v1/users/me":
      return state.signedIn ? reply("getMe", 200, state.staff
        ? { ...rina, id: 1, role: "organizer" } : rina)
        : problem(401, "unauthenticated");
    case "PATCH /api/v1/users/me":
      return reply("renameMe", 200,
        { ...rina, name: (await request.json()).name });
    case "PUT /api/v1/users/me/consents/newsletter":
      state.newsletter = (await request.json()).granted;
      return reply("setNewsletterConsent", 200, consent());
    case "GET /api/v1/users/me/consents/newsletter":
      return reply("getNewsletterConsent", 200, consent());
    case "POST /api/v1/users/me/export":
      return (await request.json()).password !== "benar"
        ? problem(422, "validation")
        : reply("exportMyData", 200, { generated_at: "2099-01-01T00:00:00Z",
          notice: "2026-12-24", account: rina, consents: [], orders: [],
          order_requests: [], reminders: {}, questions: [], events: [] });
    case "POST /api/v1/users/me/erasure":
      if ((await request.json()).password !== "benar") {
        return problem(422, "validation");
      }
      state.erased = true;
      state.signedIn = false;
      return reply("eraseMyAccount", 200, {
        erased_at: "2099-01-01T00:00:00Z", contact: "privasi@x.example" });
    case "GET /api/v1/events/1/info":
      return reply("getEventInfo", 200, { items: [
        { question: "Di mana parkirnya?", answer: "Gerbang Selatan." }] });
    case "GET /api/v1/events/1/gate":
      return reply("getGate", 200, { event, issued: 2, revoked: [],
        public_keys: [state.publicKey], entered: state.entered,
        ticket_types: [{ id: 1, name: "Umum" }] });
    case "POST /api/v1/events/1/check-ins": {
      const batch: Schemas["CheckInBatch"] = await request.json();
      state.sent.push(batch);
      return reply("checkIn", 200, { items: batch.check_ins.map(
        ({ id }) => state.entered[0]
          ? { id, result: "duplicate" as const, first: state.entered[0] }
          : { id, result: "accepted" as const }) });
    }
    case "POST /api/v1/assistant/messages":
      state.questions.push(await request.json());
      return state.quota ? sse(state.reply, request.signal)
        : problem(429, "assistant-quota");
    case "PUT /api/v1/assistant/messages/m1/rating":
      state.rating = (await request.json()).rating;
      return new Response(null, { status: 204 });
    case "DELETE /api/v1/assistant/conversations/c1":
      state.forgotten = true;
      return new Response(null, { status: 204 });
    case "POST /api/v1/sessions":
      state.signedIn = (await request.json()).password === "benar";
      return state.signedIn ? reply("login", 201, rina)
        : problem(401, "unauthenticated");
    case "GET /api/v1/orders":
      return reply("listMyOrders", 200, { items: [current()] });
    case "POST /api/v1/orders": {
      const key = request.headers.get("Idempotency-Key");
      const body = await request.text();
      state.orders.push({ key, body });
      return state.soldOut.has(JSON.parse(body).ticket_type_id)
        ? problem(409, "sold-out")
        : state.queue > 0 ? inQueue() : reply("placeOrder", 201, current());
    }
    case "GET /api/v1/order-requests/q1": return inQueue();
    case "POST /api/v1/orders/9/extend":
      state.extended++;
      state.expiresIn = 600;
      return reply("extendOrder", 200, current());
    case "POST /api/v1/orders/9/cancel":
      state.status = "cancelled";
      return new Response(null, { status: 204 });
    default: return problem(404, "not-found");
  }
}

// jsdom tidak mengenal EventSource; tes mengirim pesannya sendiri.
export class FakeEventSource {
  static all: FakeEventSource[] = [];
  url: string;
  closed = false;
  onmessage?: (message: { data: string }) => void;
  constructor(url: string) {
    this.url = url;
    FakeEventSource.all.push(this);
  }
  close() { this.closed = true; }
  send(body: unknown) { this.onmessage?.({ data: JSON.stringify(body) }); }
}

export function open(path: string) {
  const router = createMemoryRouter(routes, { initialEntries: [path] });
  const { container, unmount } = render(
    <QueryClientProvider client={createQueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
  return { router, container, unmount, user: userEvent.setup() };
}

beforeEach(() => {
  Object.assign(state, { signedIn: false, staff: false, offline: false,
    entered: [], sent: [],
    soldOut: new Set(), orders: [], status: "paid", expiresIn: 1800,
    queue: 0, extended: 0,
    questions: [], reply: [], hang: false, quota: true, rating: 0,
    forgotten: false, newsletter: false, erased: false });
  FakeEventSource.all = [];
  vi.stubGlobal("EventSource", FakeEventSource);
  useCart.getState().clear();
  setLanguage("id");
  vi.stubGlobal("fetch", server);
  vi.stubGlobal("scrollTo", () => {});
});
afterEach(cleanup);
