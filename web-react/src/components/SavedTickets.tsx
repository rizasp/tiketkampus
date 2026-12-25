import { useQuery, type UseQueryResult } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { savedTicketsQuery } from "../api/queries.ts";
import { useI18n } from "../i18n/index.ts";
import { Failure, Loading } from "./Status.tsx";
import { TicketCodes } from "./TicketCodes.tsx";
import { When } from "./When.tsx";

const PATIENCE = 2000; // sinyal ada, tetapi server tidak menjawab

interface SavedTicketsProps {
  query: Pick<UseQueryResult, "error" | "failureCount" | "refetch">;
}

// Pengganti daftar tiket selama query belum atau gagal dijawab server.
export function SavedTickets({ query }: SavedTicketsProps) {
  const { t, format } = useI18n();
  const { data: saved } = useQuery(savedTicketsQuery);
  const [slow, setSlow] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => setSlow(true), PATIENCE);
    return () => clearTimeout(timer);
  }, []);

  if (query.failureCount === 0 && !slow) return <Loading />;
  if (!saved || saved.orders.length === 0) {
    return query.error
      ? <Failure error={query.error} onRetry={query.refetch} />
      : <Loading />;
  }
  return (
    <>
      <div className="panel notice" role="status">
        <p>{t.saved.notice(saved.user.name,
          format.time(saved.savedAt))}</p>
      </div>
      {saved.orders.map((order) => (
        <article key={order.id} className="panel order">
          <h2>{order.event.title}</h2>
          <p className="meta">
            <When iso={order.event.starts_at} /><br />{order.event.venue}
          </p>
          <p>{t.tickets.count(order.quantity, order.ticket_type)}</p>
          <TicketCodes codes={order.tickets} passes={order.passes} />
        </article>
      ))}
      <button className="secondary" onClick={() => query.refetch()}>
        {t.app.retry}
      </button>
    </>
  );
}
