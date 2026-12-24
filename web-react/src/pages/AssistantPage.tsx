import { useMutation } from "@tanstack/react-query";
import { useRef, useState, type SubmitEvent } from "react";
import { Link, useNavigate } from "react-router";
import { announce } from "../announce.ts";
import type { AssistantOffer } from "../api/client.ts";
import { useAssistant, type Turn } from "../assistant.ts";
import { useCart } from "../cart.ts";
import { BusyButton } from "../components/BusyButton.tsx";
import { PageTitle } from "../components/PageTitle.tsx";
import { Failure } from "../components/Status.tsx";
import { When } from "../components/When.tsx";
import { useI18n } from "../i18n/index.ts";

const MAX_QUESTION = 500;

export function AssistantPage() {
  const { t } = useI18n();
  const [question, setQuestion] = useState("");
  const input = useRef<HTMLInputElement>(null);
  // Dibacakan sekali setelah lengkap, bukan sepotong demi sepotong.
  const chat = useAssistant((turn) => announce(turn.state === "failed"
    ? t.assistant.failed : turn.text || t.assistant.fallback));
  const forget = useMutation({ mutationFn: chat.forget,
    onSuccess: () => {
      announce(t.assistant.forgotten);
      input.current?.focus(); // tombolnya ikut hilang
    } });

  function submit(event: SubmitEvent) {
    event.preventDefault();
    const text = question.trim();
    if (!text || chat.busy) return;
    announce(t.assistant.thinking);
    chat.ask(text);
    setQuestion("");
  }

  return (
    <>
      <PageTitle>{t.assistant.title}</PageTitle>
      <p>{t.assistant.intro}</p>
      <p className="hint">{t.assistant.privacy}</p>
      {chat.turns.map((turn, i) => (
        <Exchange key={i} turn={turn}
          onRate={(rating) => chat.rate(i, rating)} />
      ))}
      <form className="ask" onSubmit={submit}>
        <label htmlFor="question">{t.assistant.question}</label>
        <input id="question" ref={input} value={question} required
          maxLength={MAX_QUESTION} autoComplete="off"
          onChange={(event) => setQuestion(event.target.value)} />
        {chat.busy
          ? <button key="stop" type="button" onClick={() => {
              chat.stop();
              input.current?.focus();
            }}>{t.assistant.stop}</button>
          : <button key="send">{t.assistant.send}</button>}
      </form>
      {chat.turns.length > 0 && !chat.busy && (
        <BusyButton className="secondary" busy={forget.isPending}
          onClick={() => forget.mutate()}>{t.assistant.forget}</BusyButton>
      )}
      {forget.error && <Failure error={forget.error} />}
    </>
  );
}

interface ExchangeProps { turn: Turn; onRate: (rating: 1 | -1) => void }

function Exchange({ turn, onRate }: ExchangeProps) {
  const { t } = useI18n();
  const { text, state, results } = turn;
  return (
    <article className="panel exchange">
      <h2>{turn.question}</h2>
      {state === "writing" && !text && (
        <p className="meta">{turn.searching
          ? t.assistant.searching[turn.searching] : t.assistant.thinking}</p>
      )}
      {/* React menulisnya sebagai teks. Markdown dan HTML buatan model
          tidak pernah menjadi elemen. */}
      {text && <p className="answer">{text}</p>}
      {turn.offers.map((offer) =>
        <OfferCard key={offer.ticket_type_id} offer={offer} />)}
      {turn.sources.length > 0 && (
        <p>{t.assistant.sources}{" "}
          {turn.sources.map(({ event_id, title }, i) => (
            <span key={event_id}>{i > 0 && ", "}
              <Link to={`/events/${event_id}`}>{title}</Link></span>
          ))}</p>
      )}
      {results && (
        <>
          <p>{results.length ? t.assistant.fallback : t.assistant.nothing}</p>
          <ul>
            {results.map((event) => (
              <li key={event.id}>
                <Link to={`/events/${event.id}`}>{event.title}</Link>,{" "}
                <When iso={event.starts_at} />
              </li>
            ))}
          </ul>
        </>
      )}
      {state === "stopped" && <p className="meta">{t.assistant.stopped}</p>}
      {state === "cut" && <p className="meta">{t.assistant.cut}</p>}
      {state === "failed" && (turn.error
        ? <Failure error={turn.error} />
        : <p className="error">{t.assistant.failed}</p>)}
      {turn.id && (
        <p className="rating">
          <small>{t.assistant.notice}</small>
          <RateButton turn={turn} value={1} onRate={onRate} />
          <RateButton turn={turn} value={-1} onRate={onRate} />
        </p>
      )}
    </article>
  );
}

function RateButton({ turn, value, onRate }:
  ExchangeProps & { value: 1 | -1 }) {
  const { t } = useI18n();
  return (
    <button className="secondary" aria-pressed={turn.rating === value}
      onClick={() => onRate(value)}>
      {value === 1 ? t.assistant.helpful : t.assistant.unhelpful}
    </button>
  );
}

// Model hanya mengusulkan. Yang mengisi keranjang adalah ketukan ini,
// dan yang memesan tetap tombol di halaman pemesanan.
function OfferCard({ offer }: { offer: AssistantOffer }) {
  const { t, format } = useI18n();
  const add = useCart((cart) => cart.add);
  const navigate = useNavigate();
  return (
    <div className="panel offer">
      <p><strong>{offer.event_title}</strong><br />
        {t.tickets.count(offer.quantity, offer.name)},{" "}
        {format.rupiah(offer.price * offer.quantity)}</p>
      <button onClick={() => {
        add(offer.event_id, offer.ticket_type_id, offer.quantity);
        navigate("/cart");
      }}>{t.event.add}</button>
    </div>
  );
}
