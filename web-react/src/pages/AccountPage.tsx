import { useMutation, useQuery } from "@tanstack/react-query";
import { useId, useRef, useState, type SubmitEvent } from "react";
import { useNavigate } from "react-router";
import { announce } from "../announce.ts";
import { ApiError, exportMyData } from "../api/client.ts";
import {
  meQuery, newsletterQuery, useErase, useNewsletter, useRename,
} from "../api/queries.ts";
import { BusyButton } from "../components/BusyButton.tsx";
import { PageTitle } from "../components/PageTitle.tsx";
import { Failure } from "../components/Status.tsx";
import { TextField } from "../components/TextField.tsx";
import { errorText, useI18n } from "../i18n/index.ts";
import { saveFile } from "../saveFile.ts";

export function AccountPage() {
  const { t } = useI18n();
  return (
    <>
      <PageTitle>{t.account.title}</PageTitle>
      <Name />
      <Newsletter />
      <Download />
      <Erase />
    </>
  );
}

function Name() {
  const { t } = useI18n();
  const { data: user } = useQuery(meQuery);
  const [name, setName] = useState(user?.name ?? "");
  const rename = useRename();
  function submit(event: SubmitEvent) {
    event.preventDefault();
    rename.mutate(name, { onSuccess: () => announce(t.account.saved) });
  }
  return (
    <form className="narrow" onSubmit={submit}>
      <p className="meta">{user?.email}</p>
      <TextField label={t.account.name} name="name" autoComplete="name"
        required maxLength={100} value={name}
        onChange={(e) => setName(e.target.value)} />
      <BusyButton busy={rename.isPending}>{t.account.save}</BusyButton>
      {rename.error && <Failure error={rename.error} />}
    </form>
  );
}

// Kotaknya kosong sampai pengguna sendiri yang mencentangnya, dan
// mencabutnya semudah memberinya.
function Newsletter() {
  const { t } = useI18n();
  const help = useId();
  const { data: consent } = useQuery(newsletterQuery);
  const change = useNewsletter();
  const [asked, setAsked] = useState<boolean>(); // selama menunggu server
  return (
    <section aria-label={t.account.newsletter}>
      <h2>{t.account.newsletter}</h2>
      <label className="option">
        <input type="checkbox" checked={asked ?? consent?.granted ?? false}
          disabled={!consent} aria-describedby={help}
          onChange={(e) => {
            setAsked(e.target.checked);
            change.mutate(
              { granted: e.target.checked, notice: consent!.notice },
              { onSuccess: ({ granted }) =>
                announce(granted ? t.account.on : t.account.off),
              onSettled: () => setAsked(undefined) });
          }} />
        <span className="name">{t.account.newsletterAsk}</span>
      </label>
      <p id={help} className="hint">{t.account.newsletterHelp}{" "}
        <a href="/privasi">{t.app.privacy}</a></p>
      {change.error && <Failure error={change.error} />}
    </section>
  );
}

// Kata sandi diminta sekali lagi: sesi yang ditinggal terbuka tidak
// cukup untuk mengunduh atau menghapus segalanya.
interface PasswordProps {
  value: string; onChange: (value: string) => void; error: unknown;
}

function Password({ value, onChange, error }: PasswordProps) {
  const { t } = useI18n();
  const wrong = error instanceof ApiError && error.kind === "validation";
  const text = wrong ? t.account.wrong
    : error ? errorText(t, error) : undefined;
  return (
    <TextField label={t.account.password} type="password" required
      autoComplete="current-password" value={value}
      error={text}
      onChange={(e) => onChange(e.target.value)} />
  );
}

function Download() {
  const { t } = useI18n();
  const [password, setPassword] = useState("");
  const get = useMutation({
    mutationFn: exportMyData,
    onSuccess: (data) => {
      saveFile("data-tiketkampus.json", data);
      setPassword("");
      announce(t.account.downloaded);
    },
  });
  return (
    <form className="narrow" aria-label={t.account.data}
      onSubmit={(e) => { e.preventDefault(); get.mutate(password); }}>
      <h2>{t.account.data}</h2>
      <p>{t.account.dataHelp}</p>
      <Password value={password} onChange={setPassword}
        error={get.error} />
      <BusyButton busy={get.isPending}>{t.account.download}</BusyButton>
    </form>
  );
}

function Erase() {
  const { t } = useI18n();
  const id = useId();
  const ask = useRef<HTMLDialogElement>(null);
  const [password, setPassword] = useState("");
  const erase = useErase();
  const navigate = useNavigate();
  function submit(event: SubmitEvent) {
    event.preventDefault();
    erase.mutate(password, { onSuccess: ({ contact }) =>
      navigate("/erased", { replace: true, state: contact }) });
  }
  return (
    <section>
      <h2>{t.account.erase}</h2>
      <p>{t.account.eraseHelp}</p>
      <button className="secondary"
        onClick={() => ask.current?.showModal()}>{t.account.erase}</button>
      <dialog ref={ask} aria-labelledby={`${id}-ask`}>
        <form onSubmit={submit}>
          <h2 id={`${id}-ask`}>{t.account.erase}</h2>
          <p>{t.account.eraseTickets}</p>
          <Password value={password} onChange={setPassword}
            error={erase.error} />
          <button type="button" className="secondary"
            onClick={() => ask.current?.close()}>{t.account.keep}</button>
          {" "}
          <BusyButton busy={erase.isPending}>
            {t.account.eraseConfirm}
          </BusyButton>
        </form>
      </dialog>
    </section>
  );
}
