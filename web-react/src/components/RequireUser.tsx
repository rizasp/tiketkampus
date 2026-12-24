import { useQuery } from "@tanstack/react-query";
import { Navigate, Outlet, useLocation, useOutletContext } from "react-router";
import type { User } from "../api/client.ts";
import { meQuery } from "../api/queries.ts";
import { useI18n } from "../i18n/index.ts";
import { PageTitle } from "./PageTitle.tsx";
import { SavedTickets } from "./SavedTickets.tsx";
import { Failure, Loading } from "./Status.tsx";

// Hanya kenyamanan. Yang menjaga data tetap requireUser di server.
export function RequireUser() {
  const me = useQuery(meQuery);
  const { data: user, error, refetch } = me;
  const { pathname } = useLocation();
  const { t } = useI18n();

  if (user) return <Outlet context={user} />;
  if (user === null) {
    const next = encodeURIComponent(pathname);
    return <Navigate to={`/login?next=${next}`} replace />;
  }
  if (pathname === "/tickets") { // dapat dibuka tanpa jaringan
    return (
      <>
        <PageTitle>{t.tickets.title}</PageTitle>
        <SavedTickets query={me} />
      </>
    );
  }
  if (error) return <Failure error={error} onRetry={refetch} />;
  return <Loading />;
}

export const useUser = () => useOutletContext<User>();
