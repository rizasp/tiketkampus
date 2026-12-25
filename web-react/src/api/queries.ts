// Kunci cache, umur data, dan akibat setiap perubahan.
import {
  infiniteQueryOptions, MutationCache, QueryCache, QueryClient,
  queryOptions, useMutation, useQueryClient,
} from "@tanstack/react-query";
import { useCallback } from "react";
import { useCart } from "../cart.ts";
import { forgetGates } from "../gate/store.ts";
import { stopReminders } from "../reminders.ts";
import { forgetTickets, loadTickets } from "../savedTickets.ts";
import * as api from "./client.ts";
import { ApiError } from "./client.ts";

export function shouldRetry(count: number, error: Error): boolean {
  // Tanpa jaringan sama sekali, mengulang tidak ada gunanya.
  if (!navigator.onLine) return false;
  return count < 2 && api.isTemporary(error);
}

export function createQueryClient(): QueryClient {
  // Sesi dapat berakhir kapan saja. Dari mana pun 401 datang, pengguna
  // dianggap keluar, dan RequireUser membawanya ke halaman masuk.
  const onError = (error: Error) => {
    if (error instanceof ApiError && error.kind === "unauthenticated") {
      client.setQueryData(meQuery.queryKey, null);
    }
  };
  const client = new QueryClient({
    queryCache: new QueryCache({ onError }),
    mutationCache: new MutationCache({ onError }),
    defaultOptions: {
      // Tanpa jaringan: gagal sekarang. Query dijalankan lagi saat
      // jaringan kembali; pesanan tidak, agar tidak terkirim diam-diam.
      queries: { staleTime: 60_000, retry: shouldRetry,
        networkMode: "always", refetchOnReconnect: true },
      mutations: { networkMode: "always" },
    },
  });
  return client;
}

export const eventsQuery = queryOptions({
  queryKey: ["events"],
  queryFn: ({ signal }) => api.getEvents(signal),
});

export const eventQuery = (id: number) => queryOptions({
  queryKey: ["events", id],
  queryFn: ({ signal }) => api.getEvent(id, signal),
});

export const eventInfoQuery = (id: number) => queryOptions({
  queryKey: ["events", id, "info"],
  queryFn: ({ signal }) => api.getEventInfo(id, signal),
});

export const ticketTypesQuery = (eventId: number) => queryOptions({
  queryKey: ["events", eventId, "ticket-types"],
  queryFn: ({ signal }) => api.getTicketTypes(eventId, signal),
  staleTime: 5_000, // sisa kuota cepat usang
});

export const meQuery = queryOptions({
  queryKey: ["me"],
  queryFn: ({ signal }) => api.getMe(signal),
});

// Kabar pembayaran sampai ke server tanpa lewat browser ini, jadi
// pesanan yang menunggu dibayar ditanyakan berkala.
const whilePending = (orders: api.Order[] | undefined, ms: number) =>
  orders?.some((order) => order.status === "pending") ? ms : false;

export const ordersQuery = infiniteQueryOptions({
  queryKey: ["me", "orders"],
  queryFn: ({ pageParam, signal }) => api.getOrders(pageParam, signal),
  initialPageParam: undefined as string | undefined,
  getNextPageParam: (page) => api.nextCursor(page.next),
  refetchInterval: ({ state }) => whilePending(
    state.data?.pages.flatMap((page) => page.items), 5_000),
});

export const latestOrdersQuery = queryOptions({
  queryKey: [...ordersQuery.queryKey, "latest"],
  queryFn: ({ signal }) => api.getLatestOrders(signal),
  refetchInterval: ({ state }) => whilePending(state.data, 30_000),
});

export const savedTicketsQuery = queryOptions({
  queryKey: ["saved-tickets"],
  queryFn: loadTickets,
  staleTime: 0,
});

export function useLogin() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: api.login,
    onSuccess: (user) => client.setQueryData(meQuery.queryKey, user),
  });
}

// Komputer lab dipakai bergantian: jangan tinggalkan apa pun.
function forgetUser(client: QueryClient) {
  client.removeQueries({ queryKey: ordersQuery.queryKey });
  client.removeQueries({ queryKey: newsletterQuery.queryKey });
  client.setQueryData(meQuery.queryKey, null);
  useCart.getState().clear();
}

export const newsletterQuery = queryOptions({
  queryKey: ["me", "newsletter"],
  queryFn: ({ signal }) => api.getNewsletterConsent(signal),
});

export function useNewsletter() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: api.setNewsletterConsent,
    onSuccess: (consent) =>
      client.setQueryData(newsletterQuery.queryKey, consent),
    // Pemberitahuannya mungkin baru saja berganti.
    onError: () => client.invalidateQueries({
      queryKey: newsletterQuery.queryKey }),
  });
}

export function useRename() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: api.renameMe,
    onSuccess: (user) => client.setQueryData(meQuery.queryKey, user),
  });
}

// Server lebih dulu: bila ia menolak, salinan di sini masih dibutuhkan.
// Yang di browser dihapus sesudahnya, walaupun sebagian gagal.
export function useErase() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: async (password: string) => {
      const receipt = await api.eraseMyAccount(password);
      await Promise.allSettled([forgetTickets(), forgetGates(),
        stopReminders()]);
      client.removeQueries({ queryKey: savedTicketsQuery.queryKey });
      return receipt;
    },
  });
}

export function useForgetUser() {
  const client = useQueryClient();
  return useCallback(() => forgetUser(client), [client]);
}

export function useLogout() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      // Lebih dulu: harus terjadi walaupun server tidak menjawab.
      await Promise.all([forgetTickets(), forgetGates()]);
      client.removeQueries({ queryKey: savedTicketsQuery.queryKey });
      await stopReminders().catch(console.error);
      return api.logout();
    },
    onSuccess: () => forgetUser(client),
  });
}

export function useCancelOrder() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: api.cancelOrder,
    // Juga bila gagal: mungkin pesanannya sudah berubah di tab lain.
    onSettled: () => Promise.all([
      client.invalidateQueries({ queryKey: ordersQuery.queryKey }),
      client.invalidateQueries({ queryKey: ["events"] }),
    ]),
  });
}

export function useExtendOrder() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: api.extendOrder,
    onSettled: () => client.invalidateQueries({
      queryKey: ordersQuery.queryKey }),
  });
}
