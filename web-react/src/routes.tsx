import type { RouteObject } from "react-router";
import { ErrorPage, NotFound } from "./components/ErrorPage.tsx";
import { Layout } from "./components/Layout.tsx";
import { RequireUser } from "./components/RequireUser.tsx";
import { AccountPage } from "./pages/AccountPage.tsx";
import { AssistantPage } from "./pages/AssistantPage.tsx";
import { CartPage } from "./pages/CartPage.tsx";
import { CheckoutPage } from "./pages/CheckoutPage.tsx";
import { ErasedPage } from "./pages/ErasedPage.tsx";
import { EventPage } from "./pages/EventPage.tsx";
import { ListPage } from "./pages/ListPage.tsx";
import { LoginPage } from "./pages/LoginPage.tsx";
import { TicketsPage } from "./pages/TicketsPage.tsx";

// Tambahkan rute baru juga ke server/internal/web/spa.go.
export const routes: RouteObject[] = [{
  element: <Layout />,
  children: [{
    ErrorBoundary: ErrorPage,
    children: [
      { index: true, element: <ListPage /> },
      { path: "events/:id", element: <EventPage /> },
      { path: "cart", element: <CartPage /> },
      { path: "erased", element: <ErasedPage /> },
      { path: "login", element: <LoginPage /> },
      {
        element: <RequireUser />,
        children: [
          { path: "account", element: <AccountPage /> },
          { path: "assistant", element: <AssistantPage /> },
          { path: "checkout", element: <CheckoutPage /> },
          { path: "tickets", element: <TicketsPage /> },
        ],
      },
      { path: "*", element: <NotFound /> },
    ],
  }],
}];
