import { QueryClientProvider } from "@tanstack/react-query";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createBrowserRouter } from "react-router";
import { RouterProvider } from "react-router/dom";
import "../../web/style.css";
import { createQueryClient } from "./api/queries.ts";
import { registerServiceWorker } from "./pwa.ts";
import { routes } from "./routes.tsx";

const router = createBrowserRouter(routes, { basename: "/app" });

if (import.meta.env.PROD) registerServiceWorker().catch(console.error);

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <QueryClientProvider client={createQueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </StrictMode>,
);
