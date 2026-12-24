import { defineConfig } from "vite";

export default defineConfig({
  base: "./", // URL relatif, agar dapat disajikan di / maupun /app/
  build: {
    rolldownOptions: { input: ["index.html", "event.html"] },
  },
  server: {
    // Saat pengembangan, API tetap dilayani server Go.
    proxy: {
      "/api": "http://localhost:8080",
      "/orders": "http://localhost:8080",
    },
  },
});
