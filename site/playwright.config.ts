import { defineConfig } from "@playwright/test"

const wide = { width: 1280, height: 844 }
const phone = { width: 390, height: 844 }

// Tests the built site, sent with the headers from public/_headers. Build it first: pnpm build
export default defineConfig({
  testDir: "tests",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  use: { baseURL: "http://localhost:4174", trace: "retain-on-failure" },
  webServer: { command: "node tests/serve.mjs", url: "http://localhost:4174", reuseExistingServer: !process.env.CI },
  projects: [
    { name: "wide", use: { browserName: "chromium", viewport: wide } },
    { name: "phone", use: { browserName: "chromium", viewport: phone, hasTouch: true } },
    { name: "firefox", use: { browserName: "firefox", viewport: wide } },
    { name: "safari", use: { browserName: "webkit", viewport: wide } },
    { name: "iphone", use: { browserName: "webkit", viewport: phone, hasTouch: true, isMobile: true } },
  ],
})
