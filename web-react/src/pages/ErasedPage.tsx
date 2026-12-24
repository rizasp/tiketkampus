import { useEffect } from "react";
import { useLocation } from "react-router";
import { useForgetUser } from "../api/queries.ts";
import { PageTitle } from "../components/PageTitle.tsx";
import { useI18n } from "../i18n/index.ts";

// Di luar RequireUser: penggunanya sudah tidak ada, tetapi masih berhak
// membaca apa yang terjadi pada datanya.
export function ErasedPage() {
  const { t } = useI18n();
  const contact = useLocation().state as string | null;
  const forgetUser = useForgetUser();
  useEffect(forgetUser, [forgetUser]);
  return (
    <>
      <PageTitle>{t.account.erased}</PageTitle>
      <p>{t.account.erasedText}</p>
      {contact && <p><a href={`mailto:${contact}`}>{contact}</a></p>}
    </>
  );
}
