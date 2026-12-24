import { useQuery } from "@tanstack/react-query";
import { useEffect, useRef } from "react";
import {
  Link, NavLink, Outlet, ScrollRestoration, useLocation,
} from "react-router";
import { meQuery, useLogout } from "../api/queries.ts";
import { useCart } from "../cart.ts";
import { setLanguage, useDocumentLanguage, useI18n } from "../i18n/index.ts";
import { Announcer } from "./Announcer.tsx";
import { PaymentDeadline } from "./PaymentDeadline.tsx";
import { UpdateNotice } from "./UpdateNotice.tsx";
import { useSaveTickets } from "./useSaveTickets.ts";

export function Layout() {
  const { t } = useI18n();
  const main = useRef<HTMLElement>(null);
  const { pathname } = useLocation();
  const previous = useRef(pathname);
  useDocumentLanguage();
  useSaveTickets();

  // Halaman berganti tanpa dimuat: fokus dipindahkan ke judulnya. Bila
  // judul belum ada, <main> menampungnya sampai PageTitle mengambilnya.
  useEffect(() => {
    if (previous.current === pathname) return;
    previous.current = pathname;
    const title = main.current?.querySelector("h1");
    (title ?? main.current)?.focus({ preventScroll: true });
  }, [pathname]);

  return (
    <>
      <a className="skip-link" href="#content">{t.app.skip}</a>
      <header className="site-header app-header">
        <Link to="/" className="brand">TiketKampus</Link>
        <Navigation />
      </header>
      <main id="content" ref={main} tabIndex={-1}>
        <UpdateNotice />
        <Outlet />
      </main>
      <footer className="site-footer">
        <p className="meta">{t.app.footer} ·{" "}
          <a href="/privasi">{t.app.privacy}</a></p>
      </footer>
      <PaymentDeadline />
      <Announcer />
      <ScrollRestoration />
    </>
  );
}

function Navigation() {
  const { t, lang } = useI18n();
  const { data: user } = useQuery(meQuery);
  const logout = useLogout();
  const count = useCart((cart) =>
    cart.items.reduce((sum, item) => sum + item.quantity, 0));
  const other = lang === "id" ? "en" : "id";

  return (
    <nav aria-label={t.app.nav}>
      <NavLink to="/" end>{t.app.events}</NavLink>
      <NavLink to="/assistant">{t.app.assistant}</NavLink>
      <NavLink to="/cart">{t.app.cart(count)}</NavLink>
      <NavLink to="/tickets">{t.app.tickets}</NavLink>
      {user && <NavLink to="/account">{t.app.account}</NavLink>}
      {user
        ? <button className="link" onClick={() => logout.mutate()}
            disabled={logout.isPending}>{t.app.logout}</button>
        : <NavLink to="/login">{t.app.login}</NavLink>}
      <button className="link" lang={other}
        onClick={() => setLanguage(other)}>
        {other === "en" ? "English" : "Bahasa Indonesia"}
      </button>
    </nav>
  );
}
