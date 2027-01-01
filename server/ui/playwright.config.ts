import { defineConfig, type ViewportSize } from "@playwright/test"

const wide: ViewportSize = { width: 1280, height: 800 }
const phone: ViewportSize = { width: 390, height: 844 }

// A name that is not this computer's own, so that plain HTTP counts as unsafe.
const chromium = { browserName: "chromium" as const, launchOptions: { args: ["--host-resolver-rules=MAP pesacast.example 127.0.0.1"] } }
// Firefox suggests what earlier tests typed. While that list opens, it can take the next press of the mouse.
const firefox = { browserName: "firefox" as const, launchOptions: { firefoxUserPrefs: { "network.dns.localDomains": "pesacast.example", "browser.formfill.enable": false } } }

// These engines start slowly.
const slower = 45_000

// Tests the real server, with the pages inside it. Build them first: pnpm build:ui
export default defineConfig({
  testDir: "tests",
  outputDir: "../bin/test-results",
  globalSetup: "./tests/build.ts",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  timeout: 20_000,
  // Each worker has a browser and a server. Leave room for what else runs on your computer.
  workers: process.env.CI ? undefined : "33%",
  use: {
    trace: "retain-on-failure",
  },
  projects: [
    { name: "wide", use: { ...chromium, viewport: wide, colorScheme: "light" } },
    { name: "wide-dark", use: { ...chromium, viewport: wide, colorScheme: "dark" } },
    { name: "phone", use: { ...chromium, viewport: phone, colorScheme: "light", hasTouch: true } },
    { name: "phone-dark", use: { ...chromium, viewport: phone, colorScheme: "dark", hasTouch: true } },
    { name: "firefox", timeout: slower, use: { ...firefox, ignoreHTTPSErrors: true, viewport: wide, colorScheme: "light" } },
    { name: "safari", timeout: slower, use: { browserName: "webkit", ignoreHTTPSErrors: true, viewport: wide, colorScheme: "light" } },
    { name: "iphone", timeout: slower, use: { browserName: "webkit", ignoreHTTPSErrors: true, viewport: phone, colorScheme: "dark", hasTouch: true, isMobile: true } },
  ],
})
