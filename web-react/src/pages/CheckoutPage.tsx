import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import { announce } from "../announce.ts";
import { ApiError } from "../api/client.ts";
import { ordersQuery } from "../api/queries.ts";
import { useCart } from "../cart.ts";
import { placeAll } from "../checkout.ts";
import { BusyButton } from "../components/BusyButton.tsx";
import { PageTitle } from "../components/PageTitle.tsx";
import { useUser } from "../components/RequireUser.tsx";
import { Loading } from "../components/Status.tsx";
import { useCartLines } from "../components/useCartLines.ts";
import { errorText, useI18n } from "../i18n/index.ts";

export function CheckoutPage() {
  const { t, format } = useI18n();
  const user = useUser();
  const client = useQueryClient();
  const { items, remove } = useCart();
  const { lines, total, pending } = useCartLines();
  const [placed, setPlaced] = useState(0);
  const [errors, setErrors] = useState<Record<string, unknown>>({});

  const [position, setPosition] = useState(0); // 0 = tidak mengantre

  const order = useMutation({
    mutationFn: () => {
      let waiting = false;
      return placeAll(items, (n) => {
        setPosition(n);
        // Dibacakan sekali; angka yang turun terus hanya ditampilkan.
        if (!waiting) announce(t.checkout.queued(n));
        waiting = true;
      });
    },
    onSettled: () => setPosition(0),
    onSuccess: async (outcomes) => {
      const failed: Record<string, unknown> = {};
      for (const outcome of outcomes) {
        if ("error" in outcome) failed[outcome.item.key] = outcome.error;
        else remove(outcome.item.key);
      }
      const failures = Object.values(failed);
      setErrors(failed);
      setPlaced((n) => n + outcomes.length - failures.length);
      if (failures.some((error) => error instanceof ApiError
        && error.kind === "unauthenticated")) {
        client.setQueryData(["me"], null); // RequireUser mengambil alih
      }
      await Promise.all([
        client.invalidateQueries({ queryKey: ordersQuery.queryKey }),
        client.invalidateQueries({ queryKey: ["events"] }),
      ]);
    },
  });

  const done = placed > 0 && lines.length === 0;
  const title = useRef<HTMLHeadingElement>(null);
  // Semua berhasil: tombolnya hilang, dan judulnya memuat kabar baiknya.
  useEffect(() => { if (done) title.current?.focus(); }, [done]);
  return (
    <>
      <PageTitle ref={title}>
        {done ? t.checkout.done : t.checkout.title}
      </PageTitle>
      <div role="status">
        {placed > 0 && (
          <p>{t.checkout.success(placed)}{" "}
            <Link to="/tickets">{t.checkout.toTickets}</Link></p>
        )}
        {Object.keys(errors).length > 0 && (
          <p className="error">
            {t.checkout.partial(Object.keys(errors).length)}
          </p>
        )}
      </div>
      {lines.length === 0 ? (
        !done && <p>{t.cart.empty} <Link to="/">{t.cart.browse}</Link></p>
      ) : pending ? <Loading /> : (
        <>
          <p>{t.checkout.as(user.name)}</p>
          <ul className="lines">
            {lines.map(({ item, event, type }) => (
              <li key={item.key}>
                <div className="name">
                  {event?.title}<br />
                  {type ? t.tickets.count(item.quantity, type.name)
                    : t.cart.gone}
                  {errors[item.key] !== undefined && (
                    <p className="error">
                      {errorText(t, errors[item.key])}
                    </p>
                  )}
                </div>
                <span>{type && format.rupiah(type.price * item.quantity)}</span>
              </li>
            ))}
          </ul>
          <p className="total">
            {t.cart.total}: <strong>{format.rupiah(total)}</strong>
          </p>
          {position > 0 && (
            <div className="panel notice">
              <p><strong>{t.checkout.queued(position)}</strong></p>
              <p>{t.checkout.queueHelp}</p>
            </div>
          )}
          <BusyButton busy={order.isPending} onClick={() => order.mutate()}>
            {order.isPending ? t.checkout.sending : t.checkout.submit}
          </BusyButton>
        </>
      )}
    </>
  );
}
