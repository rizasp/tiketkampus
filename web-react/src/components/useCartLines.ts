import { useQueries } from "@tanstack/react-query";
import type { Event, TicketType } from "../api/client.ts";
import { eventQuery, ticketTypesQuery } from "../api/queries.ts";
import { useCart, type CartItem } from "../cart.ts";

export interface CartLine {
  item: CartItem;
  event: Event | undefined;
  type: TicketType | undefined; // undefined: tidak lagi dijual
}

// Menggabungkan niat di keranjang dengan data terbaru dari server.
export function useCartLines() {
  const items = useCart((cart) => cart.items);
  const events = useQueries({
    queries: items.map((item) => eventQuery(item.eventId)) });
  const types = useQueries({
    queries: items.map((item) => ticketTypesQuery(item.eventId)) });

  const lines = items.map((item, i): CartLine => ({
    item,
    event: events[i]?.data,
    type: types[i]?.data?.find((tt) => tt.id === item.ticketTypeId),
  }));
  const total = lines.reduce((sum, { item, type }) =>
    sum + (type?.price ?? 0) * item.quantity, 0);
  return { lines, total,
    pending: [...events, ...types].some((query) => query.isPending) };
}
