import { useRef } from "react";
import { Link } from "react-router";
import { announce } from "../announce.ts";
import { MAX_PER_ORDER, useCart } from "../cart.ts";
import { PageTitle } from "../components/PageTitle.tsx";
import { QuantitySelect } from "../components/QuantitySelect.tsx";
import { Loading } from "../components/Status.tsx";
import { useCartLines, type CartLine } from "../components/useCartLines.ts";
import { useI18n } from "../i18n/index.ts";

export function CartPage() {
  const { t, format } = useI18n();
  const { lines, total, pending } = useCartLines();
  const { setQuantity, remove } = useCart();
  const title = useRef<HTMLHeadingElement>(null);

  function changeQuantity({ item, type }: CartLine, quantity: number) {
    setQuantity(item.key, quantity);
    const change = (quantity - item.quantity) * (type?.price ?? 0);
    announce(t.cart.newTotal(format.rupiah(total + change)));
  }

  // Tombol yang ditekan ikut hilang bersama barisnya, jadi fokusnya
  // dipindahkan ke tempat yang pasti ada.
  function removeLine({ item, type }: CartLine, name: string) {
    remove(item.key);
    title.current?.focus();
    const rest = total - item.quantity * (type?.price ?? 0);
    announce(t.cart.removed(name, format.rupiah(rest)));
  }

  return (
    <>
      <PageTitle ref={title}>{t.cart.title}</PageTitle>
      {lines.length === 0 ? (
        <p>{t.cart.empty} <Link to="/">{t.cart.browse}</Link></p>
      ) : pending ? <Loading /> : (
        <>
          <ul className="lines">
            {lines.map((line) =>
              <Line key={line.item.ticketTypeId} line={line}
                onQuantity={changeQuantity} onRemove={removeLine} />)}
          </ul>
          <p className="total">
            {t.cart.total}: <strong>{format.rupiah(total)}</strong>
          </p>
          <Link className="button" to="/checkout">{t.cart.next}</Link>
        </>
      )}
    </>
  );
}

interface LineProps {
  line: CartLine;
  onQuantity: (line: CartLine, quantity: number) => void;
  onRemove: (line: CartLine, name: string) => void;
}

function Line({ line, onQuantity, onRemove }: LineProps) {
  const { t, format } = useI18n();
  const { item, event, type } = line;
  const name = `${event?.title ?? "?"}, ${type?.name ?? "?"}`;
  return (
    <li>
      <div className="name">
        <Link to={`/events/${item.eventId}`}>{event?.title ?? "?"}</Link>
        <br />{type?.name}
        {!type && <p className="error">{t.cart.gone}</p>}
      </div>
      {type && (
        <>
          <QuantitySelect value={item.quantity} max={MAX_PER_ORDER}
            aria-label={t.cart.quantityOf(name)}
            onChange={(quantity) => onQuantity(line, quantity)} />
          <span>{format.rupiah(type.price * item.quantity)}</span>
        </>
      )}
      <button className="link" onClick={() => onRemove(line, name)}
        aria-label={t.cart.removeItem(name)}>{t.cart.remove}</button>
    </li>
  );
}
