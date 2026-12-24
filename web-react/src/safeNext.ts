// Tujuan setelah masuk berasal dari URL, jadi dapat ditulis siapa saja.
// Hanya path di dalam aplikasi yang diterima.
export function safeNext(next: string | null): string {
  if (!next?.startsWith("/")) return "/";
  const url = new URL(next, "http://app.invalid");
  return url.host === "app.invalid" ? url.pathname + url.search : "/";
}
