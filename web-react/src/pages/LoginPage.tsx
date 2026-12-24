import { useQuery } from "@tanstack/react-query";
import { useRef, useState, type SubmitEvent } from "react";
import { Navigate, useSearchParams } from "react-router";
import { ApiError } from "../api/client.ts";
import { meQuery, useLogin } from "../api/queries.ts";
import { BusyButton } from "../components/BusyButton.tsx";
import { PageTitle } from "../components/PageTitle.tsx";
import { TextField } from "../components/TextField.tsx";
import { errorText, useI18n } from "../i18n/index.ts";
import { safeNext } from "../safeNext.ts";

export function LoginPage() {
  const { t } = useI18n();
  const [params] = useSearchParams();
  const { data: user } = useQuery(meQuery);
  const login = useLogin();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [checked, setChecked] = useState(false);
  const form = useRef<HTMLFormElement>(null);

  // Berlaku setelah berhasil masuk, juga bila sudah masuk sebelumnya.
  if (user) return <Navigate to={safeNext(params.get("next"))} replace />;

  function submit(event: SubmitEvent) {
    event.preventDefault();
    setChecked(true);
    if (email && password) return login.mutate({ email, password });
    const empty = email ? "password" : "email";
    form.current?.querySelector<HTMLElement>(`[name=${empty}]`)?.focus();
  }

  const required = (value: string) =>
    checked && !value ? t.login.required : undefined;
  const wrong = login.error instanceof ApiError
    && login.error.kind === "unauthenticated";
  return (
    <>
      <PageTitle>{t.login.title}</PageTitle>
      <form ref={form} className="narrow" onSubmit={submit} noValidate>
        <TextField label={t.login.email} type="email" name="email" required
          autoComplete="username" value={email} error={required(email)}
          onChange={(e) => setEmail(e.target.value)} />
        <TextField label={t.login.password} type="password"
          name="password" required autoComplete="current-password"
          value={password} error={required(password)}
          onChange={(e) => setPassword(e.target.value)} />
        {login.error && (
          <p className="error" role="alert">
            {wrong ? t.login.wrong : errorText(t, login.error)}
          </p>
        )}
        <BusyButton busy={login.isPending}>{t.login.submit}</BusyButton>
      </form>
    </>
  );
}
