import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState } from "react";
import { Link } from "react-router";
import { announce } from "../announce.ts";
import type { Order } from "../api/client.ts";
import {
  latestOrdersQuery, meQuery, ordersQuery, useExtendOrder,
} from "../api/queries.ts";
import { errorText, useI18n } from "../i18n/index.ts";

const WARN = 2 * 60 * 1000; // peringatan sebelum waktunya habis

// Satu batas waktu; perpanjangan menghasilkan batas waktu yang baru.
const keyOf = (order: Order) =>
  `${order.id} ${order.deadline?.expires_at}`;

export function soonest(
  orders: readonly Order[], seen: readonly string[],
): Order | undefined {
  return orders
    .filter((o) => o.deadline?.expires_in && !seen.includes(keyOf(o)))
    .sort((a, b) => a.deadline!.expires_in - b.deadline!.expires_in)[0];
}

// Dipasang di Layout: pengguna mungkin sedang membaca halaman lain.
export function PaymentDeadline() {
  const { t, format } = useI18n();
  const id = useId();
  const client = useQueryClient();
  const dialog = useRef<HTMLDialogElement>(null);
  const [seen, setSeen] = useState<string[]>([]);
  const { data: user } = useQuery(meQuery);
  const { data: orders, dataUpdatedAt } = useQuery({
    ...latestOrdersQuery, enabled: Boolean(user) });
  const extend = useExtendOrder();

  const order = user && soonest(orders ?? [], seen);
  const key = order && keyOf(order);
  // Sisa waktu menurut server, dihitung sejak jawabannya tiba. Jam
  // perangkat yang salah tidak berpengaruh.
  const due = dataUpdatedAt + (order?.deadline?.expires_in ?? 0) * 1000;

  useEffect(() => {
    if (!key) return;
    const left = due - Date.now();
    const warn = setTimeout(() => dialog.current?.showModal(),
      Math.max(0, left - WARN));
    const end = setTimeout(() => {
      setSeen((keys) => [...keys, key]);
      client.invalidateQueries({ queryKey: ordersQuery.queryKey });
    }, left);
    const open = dialog.current;
    return () => { clearTimeout(warn); clearTimeout(end); open?.close(); };
    // due bergeser sedikit setiap kali data diperbarui: cukup key.
    // oxlint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);

  if (!order?.deadline) return <dialog ref={dialog} />;
  const { expires_at, can_extend } = order.deadline;
  const time = format.time(Date.parse(expires_at));
  const dismiss = () => setSeen([...seen, keyOf(order)]);
  const text = `${id}-title ${id}-text`;

  function more() {
    extend.mutate(order!.id, {
      onSuccess: ({ deadline }) => announce(t.deadline.extended(
        format.time(Date.parse(deadline!.expires_at)))),
      onError: (error) => announce(errorText(t, error)),
    });
  }

  return (
    <dialog ref={dialog} onCancel={dismiss}
      aria-labelledby={`${id}-title`} aria-describedby={`${id}-text`}>
      <h2 id={`${id}-title`}>{t.deadline.title}</h2>
      <p id={`${id}-text`}>{t.deadline.text(order.event.title, time)}</p>
      {can_extend && (
        <button aria-describedby={text} onClick={more}>
          {t.deadline.extend}</button>
      )}{" "}
      <Link className="button" to="/tickets" onClick={dismiss}>
        {t.deadline.pay}</Link>{" "}
      <button className="secondary" onClick={dismiss}>
        {t.deadline.close}</button>
    </dialog>
  );
}
