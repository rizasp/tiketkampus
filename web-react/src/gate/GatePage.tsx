import { useCallback, useEffect, useRef, useState } from "react";
import { PageTitle } from "../components/PageTitle.tsx";
import { Failure, Loading } from "../components/Status.tsx";
import { useDocumentLanguage, useI18n } from "../i18n/index.ts";
import { saveGatePage } from "../pwa.ts";
import { startMachine } from "./machine.ts";
import { Session, type Decision } from "./session.ts";
import { loadScans } from "./store.ts";
import { pixels, useCamera } from "./useCamera.ts";

const RETRY = 10_000; // selama masih ada yang belum terkirim
const REFRESH = 60_000;
const SAME = 3000; // QR yang masih di depan kamera tidak dibaca ulang

interface Shown extends Decision { key: number }

export function GatePage({ id }: { id: number }) {
  const { t } = useI18n();
  useDocumentLanguage();
  const { session, error, waiting, trouble, refresh } = useSession(id);
  const [saved, setSaved] = useState(false);
  useEffect(() => {
    if (import.meta.env.PROD) saveGatePage().then(setSaved, console.error);
  }, []);
  if (!session?.gate) {
    return (
      <main id="content">
        <h1>{t.gate.title}</h1>
        {error ? <Failure error={error} onRetry={() => location.reload()} />
          : <Loading />}
      </main>
    );
  }
  return (
    <main id="content" className="gate">
      <PageTitle>{`${t.gate.title}: ${session.gate.event.title}`}</PageTitle>
      <Scanner session={session} onScan={refresh} />
      <Tally session={session} waiting={waiting} trouble={trouble} />
      <p>{saved ? t.gate.saved : t.gate.unsaved}</p>
      <p><a href={`/app/events/${id}`}>{t.gate.back}</a></p>
    </main>
  );
}

function useSession(id: number) {
  const [session, setSession] = useState<Session>();
  const [error, setError] = useState<unknown>();
  const [trouble, setTrouble] = useState<unknown>();
  const [waiting, setWaiting] = useState(0);

  const count = useCallback(async () =>
    setWaiting((await loadScans(id)).length), [id]);

  const refresh = useCallback(async (current: Session) => {
    try {
      await current.refresh();
      setTrouble(undefined);
    } catch (err) {
      setTrouble(err);
      if (!current.gate) setError(err); // belum pernah punya bekal
    }
    await count();
  }, [count]);

  useEffect(() => {
    let current: Session;
    const again = () => { if (current) refresh(current); };
    (async () => {
      current = new Session(id, startMachine());
      if (await current.restore()) setSession(current);
      await refresh(current);
      if (current.gate) setSession(current);
    })().catch(setError);
    // Event "online" hanya berarti ada antarmuka jaringan, bukan bahwa
    // servernya terjangkau. Yang pasti hanyalah mencobanya.
    const timer = setInterval(async () => {
      if (!current) return;
      const old = Date.now() - current.savedAt > REFRESH;
      if (old || (await loadScans(id)).length > 0) again();
    }, RETRY);
    window.addEventListener("online", again);
    return () => {
      clearInterval(timer);
      window.removeEventListener("online", again);
    };
  }, [id, refresh]);
  return { session, error, waiting, trouble, refresh: count };
}

interface TallyProps {
  session: Session; waiting: number; trouble: unknown;
}

function Tally({ session, waiting, trouble }: TallyProps) {
  const { t, format } = useI18n();
  const { issued, entered } = session.gate!;
  const inside = new Set(entered.map((one) => one.code)).size;
  return (
    <section aria-label={t.gate.tally}>
      <p className="total">{t.gate.inside(inside, issued)}</p>
      <p>{waiting > 0 ? t.gate.waiting(waiting) : t.gate.sent}{" "}
        {t.gate.updated(format.time(session.savedAt))}</p>
      {trouble !== undefined && (
        <div className="panel notice"><p>{t.gate.offline}</p></div>
      )}
      {trouble !== undefined && navigator.onLine
        && <Failure error={trouble} />}
    </section>
  );
}

interface ScannerProps { session: Session; onScan: () => void }

function Scanner({ session, onScan }: ScannerProps) {
  const { t } = useI18n();
  const [name, setName] = useState(() =>
    localStorage.getItem("tiketkampus-gate") ?? t.gate.main);
  const [on, setOn] = useState(false);
  const [busy, setBusy] = useState(false);
  const [shown, setShown] = useState<Shown>();
  const [error, setError] = useState<unknown>();
  const last = useRef({ text: "", at: 0 });

  async function decide(text: string) {
    setBusy(true);
    setError(undefined);
    try {
      const gate = name.trim() || t.gate.main;
      const decision = await session.decide(text, gate);
      setShown({ ...decision, key: Date.now() });
      navigator.vibrate?.(decision.verdict === "welcome" ? 80
        : [200, 100, 200]);
    } catch (err) {
      setShown(undefined);
      setError(err);
    } finally {
      setBusy(false);
      onScan();
    }
  }

  async function read(image: ImageData) {
    const text = await session.machine.read(image);
    const now = Date.now();
    if (!text) return;
    const same = text === last.current.text && now - last.current.at < SAME;
    last.current = { text, at: now };
    if (!same) await decide(text);
  }

  const { video, error: cameraError } = useCamera(on, read);

  async function photo(file: File | undefined) {
    if (!file) return;
    const bitmap = await createImageBitmap(file);
    const text = await session.machine.read(
      pixels(bitmap, bitmap.width, bitmap.height, 1280));
    if (text) await decide(text);
    else setShown({ verdict: "not_ticket", sure: true, key: Date.now() });
  }

  return (
    <>
      <video ref={video} hidden={!on} muted playsInline
        aria-label={t.gate.camera} />
      <Answer shown={shown} session={session} busy={busy} />
      {error !== undefined && <Failure error={error} />}
      {on && cameraError !== undefined
        && <p role="alert" className="error">{t.gate.noCamera}</p>}
      <button onClick={() => setOn(!on)}>
        {on ? t.gate.stop : t.gate.start}
      </button>
      <form className="ask" onSubmit={(event) => {
        event.preventDefault();
        const form = event.currentTarget;
        const code = new FormData(form).get("code");
        if (busy || typeof code !== "string" || !code.trim()) return;
        decide(code).then(() => form.reset());
      }}>
        <label htmlFor="code">{t.gate.typed}</label>
        <input id="code" name="code" autoComplete="off"
          autoCapitalize="characters" spellCheck={false} />
        <button className="secondary">{t.gate.check}</button>
      </form>
      <div className="field">
        <label htmlFor="photo">{t.gate.photo}</label>
        <input id="photo" type="file" accept="image/*" capture="environment"
          onChange={(event) => {
            const input = event.currentTarget;
            photo(input.files?.[0]).catch(setError)
              .finally(() => { input.value = ""; });
          }} />
      </div>
      <div className="field">
        <label htmlFor="gate-name">{t.gate.name}</label>
        <input id="gate-name" value={name} maxLength={40}
          onChange={(event) => {
            setName(event.target.value);
            localStorage.setItem("tiketkampus-gate", event.target.value);
          }} />
      </div>
    </>
  );
}

interface AnswerProps { shown?: Shown; session: Session; busy: boolean }

// Keputusannya terbaca dari warna, dari tulisan besar, dan dari suara
// pembaca layar. Warna saja tidak cukup.
function Answer({ shown, session, busy }: AnswerProps) {
  const { t, format } = useI18n();
  const type = session.gate?.ticket_types.find((one) =>
    one.id === shown?.ticket_type_id)?.name;
  const good = shown?.verdict === "welcome";
  return (
    <div role="status" aria-busy={busy}
      className={`verdict ${shown ? good ? "good" : "bad" : ""}`}>
      {shown ? (
        <div key={shown.key}>
          <p className="word">{t.gate.verdict[shown.verdict]}</p>
          <p>{[type, shown.code].filter(Boolean).join(", ")}</p>
          {shown.first && <p>{t.gate.first(shown.first.gate,
            format.time(Date.parse(shown.first.at)))}</p>}
          {!shown.sure && <p>{t.gate.unsure}</p>}
        </div>
      ) : <p>{t.gate.ready}</p>}
    </div>
  );
}
