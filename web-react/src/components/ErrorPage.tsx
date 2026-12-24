import { Link, useRouteError } from "react-router";
import { useI18n } from "../i18n/index.ts";
import { PageTitle } from "./PageTitle.tsx";

function Message({ title }: { title: string }) {
  const { t } = useI18n();
  return (
    <>
      <PageTitle>{title}</PageTitle>
      <p><Link to="/">{t.missing.home}</Link></p>
    </>
  );
}

export function NotFound() {
  return <Message title={useI18n().t.missing.title} />;
}

// Bug di sebuah halaman tidak menghapus menu dan seluruh aplikasi.
export function ErrorPage() {
  console.error(useRouteError());
  return <Message title={useI18n().t.missing.failed} />;
}
