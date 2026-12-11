import { defineConfig } from "@playwright/test";

import { SITE_URL } from "./config.ts";

export default defineConfig({
  testDir: "./src/site",
  fullyParallel: true,
  timeout: 120_000,
  expect: { timeout: 10_000 },
  retries: 0,
  reporter: "list",
  use: {
    baseURL: SITE_URL,
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
  projects: [{ name: "chromium", use: { browserName: "chromium" } }],
});
