// Sisa kuota yang mengikuti server lewat server-sent events.
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import type { TicketTypeList } from "./client.ts";
import { ticketTypesQuery } from "./queries.ts";

export function useStock(eventId: number) {
  const client = useQueryClient();
  const [live, setLive] = useState(false);

  useEffect(() => {
    const { queryKey } = ticketTypesQuery(eventId);
    let source: EventSource | undefined;

    function follow() {
      source?.close();
      setLive(false);
      if (document.hidden) return; // tidak ada yang melihat
      source = new EventSource(
        `/api/v1/events/${eventId}/ticket-types/stream`);
      source.onmessage = ({ data }) => {
        const { items } = JSON.parse(data) as TicketTypeList;
        // Jawaban GET yang masih di jalan mungkin lebih lama dari ini.
        void client.cancelQueries({ queryKey });
        client.setQueryData(queryKey, items);
        setLive(true);
      };
      source.onerror = () => setLive(false); // browser menyambung lagi
    }

    follow();
    document.addEventListener("visibilitychange", follow);
    return () => {
      source?.close();
      document.removeEventListener("visibilitychange", follow);
    };
  }, [client, eventId]);

  // Selama aliran putus atau ditolak, kembali bertanya tiap 15 detik.
  return useQuery({ ...ticketTypesQuery(eventId),
    refetchInterval: live ? false : 15_000 });
}
