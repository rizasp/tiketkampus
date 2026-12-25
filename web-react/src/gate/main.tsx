// Halaman petugas pintu. Terpisah dari aplikasi pembeli karena hanya
// halaman ini yang boleh memakai kamera (gatePage di
// server/internal/web/security.go).
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "../../../web/style.css";
import { registerServiceWorker } from "../pwa.ts";
import "./gate.css";
import { GatePage } from "./GatePage.tsx";

if (import.meta.env.PROD) registerServiceWorker().catch(console.error);

const id = Number(location.pathname.split("/").pop());

createRoot(document.getElementById("root")!).render(
  <StrictMode><GatePage id={id} /></StrictMode>,
);
