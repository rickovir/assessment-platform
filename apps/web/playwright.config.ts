import { defineConfig, devices } from "@playwright/test";

// End-to-end tests of the candidate runner (M5), results (M7) and integrity (M8). `pnpm --filter web e2e`
// starts the Go API and worker (e2e/backend.sh, fake code runner) and the
// web app, then drives a candidate through a test. Postgres must be running
// (`make up`).
const apiPort = process.env.E2E_API_PORT ?? "8181";
const webPort = process.env.E2E_WEB_PORT ?? "3100";
export const e2eEnv = {
  apiUrl: `http://localhost:${apiPort}`,
  webUrl: `http://localhost:${webPort}`,
  email: process.env.E2E_EMAIL ?? "e2e-recruiter@example.test",
  password: process.env.E2E_PASSWORD ?? "e2e-password-not-secret",
};

export default defineConfig({
  testDir: "./e2e",
  timeout: 120_000,
  expect: { timeout: 15_000 },
  fullyParallel: false,
  workers: 1,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }]] : "list",
  use: {
    baseURL: e2eEnv.webUrl,
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
  projects: [
    { name: "chromium", use: { ...devices["Desktop Chrome"] }, testIgnore: /marketing-shots/ },
    // Landing page screenshots (apps/web/public/marketing/README.md): only with SHOTS=1.
    ...(process.env.SHOTS
      ? [{ name: "shots", testMatch: /marketing-shots/, use: { ...devices["Desktop Chrome"], viewport: { width: 1440, height: 900 }, deviceScaleFactor: 2 } }]
      : []),
  ],
  webServer: [
    {
      command: "bash e2e/backend.sh",
      url: `${e2eEnv.apiUrl}/healthz`,
      timeout: 180_000,
      reuseExistingServer: !process.env.CI,
      stdout: "pipe",
      env: {
        E2E_API_ADDR: `:${apiPort}`,
        E2E_WEB_URL: e2eEnv.webUrl,
        E2E_EMAIL: e2eEnv.email,
        E2E_PASSWORD: e2eEnv.password,
        ...(process.env.E2E_COMPANY ? { E2E_COMPANY: process.env.E2E_COMPANY } : {}),
      },
    },
    {
      // The dev server: rewrites read API_INTERNAL_URL at start, and the
      // standalone production build is exercised by ci-web's build step.
      command: `node node_modules/next/dist/bin/next dev -p ${webPort}`,
      url: e2eEnv.webUrl,
      timeout: 300_000,
      reuseExistingServer: !process.env.CI,
      env: { API_INTERNAL_URL: e2eEnv.apiUrl },
    },
  ],
});
