import { defineConfig, type ViewportSize } from "@playwright/test"

const wide: ViewportSize = { width: 1280, height: 800 }
const phone: ViewportSize = { width: 390, height: 844 }

// Tests the real server, with the pages inside it. Build them first: pnpm build:ui
export default defineConfig({
  testDir: "tests",
  outputDir: "../bin/test-results",
  globalSetup: "./tests/build.ts",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  timeout: 20_000,
  use: {
    trace: "retain-on-failure",
    // A name that is not this computer's own, so that plain HTTP counts as unsafe.
    launchOptions: { args: ["--host-resolver-rules=MAP pesacast.example 127.0.0.1"] },
  },
  projects: [
    { name: "wide", use: { viewport: wide, colorScheme: "light" } },
    { name: "wide-dark", use: { viewport: wide, colorScheme: "dark" } },
    { name: "phone", use: { viewport: phone, colorScheme: "light", hasTouch: true } },
    { name: "phone-dark", use: { viewport: phone, colorScheme: "dark", hasTouch: true } },
  ],
})
