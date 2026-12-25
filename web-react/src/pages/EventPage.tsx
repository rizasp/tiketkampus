import { useQuery } from "@tanstack/react-query";
import { useEffect, useState, type SubmitEvent } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { ApiError, type Event, type TicketType } from "../api/client.ts";
import { eventInfoQuery, eventQuery, meQuery } from "../api/queries.ts";
import { useStock } from "../api/stock.ts";
import { MAX_PER_ORDER, useCart } from "../cart.ts";
import { NotFound } from "../components/ErrorPage.tsx";
import { PageTitle } from "../components/PageTitle.tsx";
import { Poster } from "../components/Poster.tsx";
import { QuantitySelect } from "../components/QuantitySelect.tsx";
import { Failure, Loading } from "../components/Status.tsx";
import { When } from "../components/When.tsx";
import { useI18n } from "../i18n/index.ts";
import { countVisit } from "../visits.ts";

export function EventPage() {
  const id = Number(useParams().id);
  if (!Number.isSafeInteger(id) || id < 1) return <NotFound />;
  return <EventDetail key={id} id={id} />;
}

function EventDetail({ id }: { id: number }) {
  const { t } = useI18n();
  const { data: event, error, refetch } = useQuery(eventQuery(id));
  const tickets = useStock(id); // berubah sendiri saat kuota berubah
  useEffect(() => countVisit(`/app/events/${id}`), [id]);

  if (error instanceof ApiError && error.kind === "not-found") {
    return <NotFound />;
  }
  if (!event) {
    return error ? <Failure error={error} onRetry={refetch} />
      : <Loading />;
  }
  return (
    <>
      <p>
        <Link to="/"><span aria-hidden="true">← </span>{t.event.back}</Link>
      </p>
      <div className="event-page">
        <article>
          <PageTitle>{event.title}</PageTitle>
          <p className="meta">
            <When iso={event.starts_at} /><br />{event.venue}
          </p>
          <GateLink event={event} />
          <Poster event={event} alt={t.event.poster(event.title)} />
          <h2>{t.event.about}</h2>
          <p>{event.description}</p>
        </article>
        <section className="panel" aria-labelledby="order-title">
          <h2 id="order-title">{t.event.order}</h2>
          {tickets.data
            ? <TicketForm eventId={id} types={tickets.data} />
            : tickets.error
              ? <Failure error={tickets.error} onRetry={tickets.refetch} />
              : <Loading />}
        </section>
        {/* Datang belakangan, jadi di bawah: tidak menggeser yang lain. */}
        <PracticalInfo eventId={id} />
      </div>
    </>
  );
}

// Izin kamera melekat pada dokumennya, jadi halaman pintu dibuka sebagai
// dokumen baru, bukan lewat <Link>.
function GateLink({ event }: { event: Event }) {
  const { t } = useI18n();
  const { data: user } = useQuery(meQuery);
  if (user?.role !== "admin" && user?.id !== event.organizer_id) return null;
  return <p><a href={`/app/gate/${event.id}`}>{t.gate.open}</a></p>;
}

// Tanya-jawab panitia, terbaca tanpa bertanya kepada asisten. Bila
// gagal dimuat, halaman ini tetap berguna tanpanya.
function PracticalInfo({ eventId }: { eventId: number }) {
  const { t } = useI18n();
  const { data: info } = useQuery(eventInfoQuery(eventId));
  if (!info?.length) return null;
  return (
    <section aria-labelledby="info-title">
      <h2 id="info-title">{t.event.info}</h2>
      <dl className="info">
        {info.map(({ question, answer }) => (
          <div key={question}><dt>{question}</dt><dd>{answer}</dd></div>
        ))}
      </dl>
    </section>
  );
}

interface TicketFormProps {
  eventId: number;
  types: readonly TicketType[];
}

function TicketForm({ eventId, types }: TicketFormProps) {
  const { t, format } = useI18n();
  const add = useCart((cart) => cart.add);
  const navigate = useNavigate();
  const [chosen, setChosen] = useState<number>();
  const [quantity, setQuantity] = useState(1);

  if (types.length === 0) return <p>{t.event.closed}</p>;
  // Kuota dapat habis setelah dipilih, jadi dihitung setiap render.
  const type = types.find((tt) => tt.id === chosen && tt.left > 0);
  const max = Math.min(MAX_PER_ORDER, type?.left ?? MAX_PER_ORDER);
  // Hanya perubahan yang mengenai pilihan pengguna yang diumumkan.
  const picked = types.find((tt) => tt.id === chosen);
  const notice = picked && picked.left < quantity
    ? t.event.changed(picked.name, picked.left) : "";

  function submit(event: SubmitEvent) {
    event.preventDefault();
    if (!type) return;
    add(eventId, type.id, Math.min(quantity, max));
    navigate("/cart");
  }

  return (
    <form onSubmit={submit}>
      <fieldset>
        <legend>{t.event.types}</legend>
        {types.map(({ id, name, price, left }) => (
          <label key={id} className="option">
            <input type="radio" name="type" required
              disabled={left === 0 && id !== chosen}
              checked={type?.id === id}
              onChange={() => setChosen(id)} />
            <span className="name">{name}</span>
            <span className="price">{format.rupiah(price)}</span>{" "}
            <span className="left">{t.event.left(left)}</span>
          </label>
        ))}
      </fieldset>
      <div className="field">
        <label htmlFor="quantity">{t.event.quantity}</label>
        <QuantitySelect id="quantity" value={Math.min(quantity, max)}
          max={max} onChange={setQuantity}
          aria-describedby="quantity-hint" />
        <p className="hint" id="quantity-hint">
          {t.event.limit(MAX_PER_ORDER)}
        </p>
      </div>
      <p role="status" className="error">{notice}</p>
      <button disabled={types.every((tt) => tt.left === 0)}>
        {t.event.add}
      </button>
    </form>
  );
}
