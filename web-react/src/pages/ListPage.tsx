import { useQuery } from "@tanstack/react-query";
import { Link, useSearchParams } from "react-router";
import type { EventItem } from "../api/client.ts";
import { eventsQuery } from "../api/queries.ts";
import { PageTitle } from "../components/PageTitle.tsx";
import { Poster } from "../components/Poster.tsx";
import { Failure, Loading } from "../components/Status.tsx";
import { When } from "../components/When.tsx";
import { categories, filterEvents, lowestPrice } from "../events.ts";
import { useI18n } from "../i18n/index.ts";

export function ListPage() {
  const { t } = useI18n();
  const { data: events, error, refetch } = useQuery(eventsQuery);
  return (
    <>
      <PageTitle>{t.list.title}</PageTitle>
      {events ? <EventList events={events} />
        : error ? <Failure error={error} onRetry={refetch} />
        : <Loading />}
    </>
  );
}

function EventList({ events }: { events: readonly EventItem[] }) {
  const { t } = useI18n();
  const [params, setParams] = useSearchParams();
  const q = params.get("q") ?? "";
  const category = params.get("category") ?? "";
  const found = filterEvents(events, { q, category });

  function change(name: string, value: string) {
    setParams((old) => {
      const next = new URLSearchParams(old);
      if (value) next.set(name, value);
      else next.delete(name);
      return next;
    }, { replace: true }); // tidak setiap ketikan masuk riwayat
  }

  return (
    <>
      <form className="filters" role="search"
        onSubmit={(e) => e.preventDefault()}>
        <div className="field">
          <label htmlFor="q">{t.list.search}</label>
          <input id="q" type="search" value={q} autoComplete="off"
            onChange={(e) => change("q", e.target.value)} />
        </div>
        <div className="field">
          <label htmlFor="category">{t.list.category}</label>
          <select id="category" value={category}
            onChange={(e) => change("category", e.target.value)}>
            <option value="">{t.list.all}</option>
            {categories(events).map((name) =>
              <option key={name}>{name}</option>)}
          </select>
        </div>
      </form>
      <p role="status">
        {found.length > 0 ? t.list.found(found.length) : t.list.none}
      </p>
      <ul className="events">
        {found.map((event) =>
          <li key={event.id}><EventCard event={event} /></li>)}
      </ul>
    </>
  );
}

function EventCard({ event }: { event: EventItem }) {
  const { format } = useI18n();
  return (
    <article className="card">
      <Poster event={event} alt="" />
      <div className="card-body">
        <h2><Link to={`/events/${event.id}`}>{event.title}</Link></h2>
        <p className="meta">
          <When iso={event.starts_at} /><br />{event.venue}
        </p>
        <p className="price">
          {format.price(lowestPrice(event.ticket_types))}
        </p>
      </div>
    </article>
  );
}
