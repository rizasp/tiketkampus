import { defineConfig, devices } from "@playwright/test";

const visual = /tampilan/;

export default defineConfig({
  testDir: ".",
  fullyParallel: true,
  forbidOnly: !!process.env.CI, // test.only yang tertinggal = gagal
  retries: 0, // yang rapuh diperbaiki, bukan diulang (Subbab 17.10)
  reporter: [["list"], ["html", { open: "never" }]],
  use: {
    baseURL: "http://localhost:8180",
    locale: "id-ID",
    timezoneId: "Asia/Jakarta",
    trace: "retain-on-failure",
  },
  projects: [
    { name: "chromium", use: devices["Desktop Chrome"], testIgnore: visual },
    { name: "firefox", use: devices["Desktop Firefox"], testIgnore: visual },
    { name: "webkit", use: devices["iPhone 15"], testIgnore: visual },
    { name: "tampilan", use: devices["Desktop Chrome"], testMatch: visual },
  ],
  // Di CI panggungnya sudah dinyalakan di luar container (ci.yml).
  webServer: process.env.PANGGUNG === "luar" ? undefined : {
    command: "go run ./cmd/panggung",
    cwd: "../server",
    url: "http://localhost:8180/healthz",
    reuseExistingServer: !process.env.CI,
    timeout: 180_000,
    gracefulShutdown: { signal: "SIGTERM", timeout: 5000 },
  },
});
