import { useInfiniteQuery, useMutation } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState } from "react";
import { Link } from "react-router";
import { announce } from "../announce.ts";
import { payOrder, type Order } from "../api/client.ts";
import { ordersQuery, useCancelOrder } from "../api/queries.ts";
import { BusyButton } from "../components/BusyButton.tsx";
import { PageTitle } from "../components/PageTitle.tsx";
import { Reminders } from "../components/Reminders.tsx";
import { SavedTickets } from "../components/SavedTickets.tsx";
import { Failure } from "../components/Status.tsx";
import { TicketCodes } from "../components/TicketCodes.tsx";
import { When } from "../components/When.tsx";
import { useI18n } from "../i18n/index.ts";

export function TicketsPage() {
  const { t } = useI18n();
  const orders = useInfiniteQuery(ordersQuery);
  const all = orders.data?.pages.flatMap((page) => page.items);
  const [firstNew, setFirstNew] = useState<number>();
  return (
    <>
      <PageTitle>{t.tickets.title}</PageTitle>
      {all ? (
        <>
          {all.length === 0 && (
            <p>{t.tickets.empty} <Link to="/">{t.cart.browse}</Link></p>
          )}
          {all.map((order, i) => (
            <OrderCard key={order.id} order={order}
              takeFocus={i === firstNew} />
          ))}
          {orders.hasNextPage && (
            <BusyButton className="secondary" busy={orders.isFetching}
              onClick={() => {
                setFirstNew(all.length); // fokus ke pesanan baru pertama
                orders.fetchNextPage();
              }}>{t.tickets.more}</BusyButton>
          )}
          {all.length > 0 && <Reminders />}
        </>
      ) : <SavedTickets query={orders} />}
    </>
  );
}

interface OrderCardProps { order: Order; takeFocus: boolean }

function OrderCard({ order, takeFocus }: OrderCardProps) {
  const { t, format } = useI18n();
  const title = useRef<HTMLHeadingElement>(null);
  const focusTitle = () => title.current?.focus();
  useEffect(() => { if (takeFocus) focusTitle(); }, [takeFocus]);
  // Kabar "lunas" datang dari server, bukan dari ketukan pengguna.
  const before = useRef(order.status);
  useEffect(() => {
    if (before.current === "pending" && order.status === "paid") {
      announce(t.tickets.paid(order.event.title));
    }
    before.current = order.status;
  }, [order, t]);
  const active = order.status === "pending" || order.status === "paid";
  // Status baru dari server ditampilkan apa adanya, bukan merusak halaman.
  const status = (t.status as Record<string, string>)[order.status]
    ?? order.status;
  return (
    <article className="panel order">
      <h2 ref={title} tabIndex={-1}>{order.event.title}</h2>
      <p className="meta">
        <When iso={order.event.starts_at} /><br />{order.event.venue}
      </p>
      <p>
        {t.tickets.count(order.quantity, order.ticket_type)},{" "}
        {format.rupiah(order.total)}. <strong>{status}</strong>
      </p>
      {active && order.tickets.length > 0
        && <TicketCodes codes={order.tickets} passes={order.passes} />}
      {order.deadline && (
        <>
          <p>{t.tickets.payBefore(
            format.time(Date.parse(order.deadline.expires_at)))}</p>
          <PayButton order={order} />
        </>
      )}
      {(order.status === "pending" || active && order.total === 0)
        && <CancelButton order={order} onCancelled={focusTitle} />}
    </article>
  );
}

function PayButton({ order }: { order: Order }) {
  const { t } = useI18n();
  const pay = useMutation({
    mutationFn: () => payOrder(order.id),
    onSuccess: (url) => location.assign(url),
  });
  return (
    <>
      <BusyButton busy={pay.isPending} onClick={() => pay.mutate()}
        aria-label={`${t.tickets.pay}: ${order.event.title}`}>
        {t.tickets.pay}
      </BusyButton>{" "}
      {pay.error && <Failure error={pay.error} />}
    </>
  );
}

interface CancelButtonProps { order: Order; onCancelled: () => void }

function CancelButton({ order, onCancelled }: CancelButtonProps) {
  const { t } = useI18n();
  const dialog = useRef<HTMLDialogElement>(null);
  const id = useId();
  const cancel = useCancelOrder();

  function confirm() {
    dialog.current?.close();
    cancel.mutate(order.id, {
      onSuccess: () => {
        onCancelled(); // sebelum tombol ini hilang
        announce(t.tickets.cancelled(order.event.title));
      },
    });
  }

  return (
    <>
      <BusyButton className="secondary" busy={cancel.isPending}
        aria-label={`${t.tickets.cancel}: ${order.event.title}`}
        onClick={() => dialog.current?.showModal()}>
        {t.tickets.cancel}
      </BusyButton>
      {cancel.error && <Failure error={cancel.error} />}
      <dialog ref={dialog} aria-labelledby={`${id}-title`}
        aria-describedby={`${id}-warning`}>
        <h2 id={`${id}-title`}>{t.tickets.confirm(order.event.title)}</h2>
        <p id={`${id}-warning`}>{t.tickets.warning}</p>
        {/* showModal memfokus tombol pertama: pilih yang aman. Isinya
            ikut dibacakan bersama tombol itu. */}
        <button className="secondary"
          aria-describedby={`${id}-title ${id}-warning`}
          onClick={() => dialog.current?.close()}>{t.tickets.keep}</button>
        <button onClick={confirm}>{t.tickets.cancel}</button>
      </dialog>
    </>
  );
}
