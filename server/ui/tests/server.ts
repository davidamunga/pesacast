import AxeBuilder from "@axe-core/playwright"
import { test as base, expect, type Page } from "@playwright/test"
import { execFileSync, spawn } from "node:child_process"
import { mkdtempSync, rmSync } from "node:fs"
import { tmpdir } from "node:os"
import path from "node:path"
import { binary } from "./build"
import { withHttps } from "./https"

export { expect }

export const owner = { name: "Njeri Wambui", email: "njeri@example.com", password: "maize-kettle-42-river" }

export type Server = {
  url: string
  /** Without HTTPS. */
  direct: string
  /** Runs a command on the server's computer and gives back the link in the answer. */
  link: (command: "setup-link" | "reset-owner") => string
  /** Adds a number to the business, and gives back its phone. */
  addNumber: (name: string) => Phone
  /** The phone that was given this path and token. */
  phone: (to: string, token: string) => Phone
  stop: () => void
  /** Starts it again at the same address. */
  start: () => Promise<void>
}

export type Sent = { ref: string; amount: number; from?: string; direction?: string; account?: string; at?: Date; balance?: number }
export type State = { battery?: number; charging?: boolean; reads_messages?: boolean; waiting?: number; app_version?: string }
export type Phone = { test: () => Promise<void>; checkIn: (state?: State) => Promise<void>; send: (...payments: Sent[]) => Promise<void> }

export const business = "Baraka Hardware"

/** Each test has its own server, with an empty database. */
export const test = base.extend<{ server: Server; signedUp: typeof owner }>({
  server: async ({ page, browserName }, use) => {
    const data = mkdtempSync(path.join(tmpdir(), "pesacast-ui-"))
    const env = { PATH: process.env.PATH, HOME: data, PESACAST_DATA_DIR: data, PESACAST_LISTEN: "127.0.0.1:0", PESACAST_ALLOW_PRIVATE_WEBHOOKS: "true" }
    let running: ReturnType<typeof serve>
    const serve = () => {
      const child = spawn(binary, ["serve"], { env })
      const gone = new Promise((done) => child.on("exit", done))
      const address = new Promise<string>((found, failed) => {
        let out = ""
        const read = (chunk: Buffer) => {
          out += chunk
          const m = /listen=(127\.0\.0\.1:\d+)/.exec(out)
          if (m?.[1]) found(m[1])
        }
        child.stdout.on("data", read)
        child.stderr.on("data", read)
        child.on("exit", () => failed(new Error(`the server stopped: ${out}`)))
      })
      return { child, gone, address }
    }
    running = serve()
    env.PESACAST_LISTEN = await running.address
    const direct = `http://${env.PESACAST_LISTEN}`
    // Only Chromium keeps the session cookie without HTTPS on its own computer.
    const front = browserName === "chromium" ? undefined : await withHttps(direct)
    const url = front?.url ?? direct
    if (browserName === "webkit") await page.addInitScript(withoutDownload)

    // The policy must not get in the way, and nothing may crash quietly.
    const problems: string[] = []
    page.on("pageerror", (e) => problems.push(e.message))
    page.on("console", (m) => {
      if (m.type() !== "error" || m.text().startsWith("Failed to load resource")) return
      // Playwright adds a style of its own when it takes a picture in WebKit.
      if (process.env.PICTURES && browserName === "webkit" && m.text().startsWith("Refused to apply a stylesheet")) return
      problems.push(m.text())
    })

    const phone = (to: string, token: string): Phone => {
      const post = async (body: object) => {
        const answer = await fetch(direct + to, { method: "POST", headers: { Authorization: `Bearer ${token}` }, body: JSON.stringify(body) })
        expect(answer.ok, await answer.text()).toBe(true)
      }
      return {
        test: () => post({ schema_version: 1, test: true }),
        checkIn: (state) => post({ schema_version: 1, test: true, transactions: [], count: 0, phone: { battery: 64, charging: true, reads_messages: true, waiting: 0, app_version: "0.16.0", ...state } }),
        send: (...payments) =>
          post({
            schema_version: 1,
            transactions: payments.map(({ at = new Date(), from = "TEST SENDER", direction = "received", balance = 1000, ...p }) => ({ type: "mpesa_txn", direction, currency: "KES", from, time: at.toISOString(), balance, ...p })),
          }),
      }
    }

    await use({
      url,
      direct,
      stop: () => running.child.kill(),
      start: async () => {
        await running.gone
        running = serve()
        await running.address
      },
      addNumber: (name) => {
        const out = execFileSync(binary, ["number", "add", "--business", business, "--name", name, "--phone", "0712345678"], { env, encoding: "utf8" })
        return phone(/\/in\/\S+/.exec(out)?.[0] ?? "", /pct_\S+/.exec(out)?.[0] ?? "")
      },
      phone,
      link: (command) => {
        const out = execFileSync(binary, [command], { env, encoding: "utf8" })
        const m = /\/(setup|reset)#\S+/.exec(out)
        if (!m) throw new Error("the command gave no link")
        return url + m[0]
      },
    })
    front?.close()
    running.child.kill()
    await running.gone
    rmSync(data, { recursive: true })
    expect(problems).toEqual([])
  },

  /** An owner who has a business, and is not signed in. */
  signedUp: async ({ server, playwright }, use) => {
    const code = server.link("setup-link").split("#")[1]
    const api = await playwright.request.newContext({ baseURL: server.direct })
    const made = await api.post("/api/setup", { data: { code, ...owner } })
    expect(made.ok()).toBe(true)
    // The cookie is for HTTPS only, and this client has no exception for its own computer.
    const cookie = made.headersArray().filter((h) => h.name.toLowerCase() === "set-cookie").map((h) => h.value.split(";")[0]).join("; ")
    expect((await api.post("/api/businesses", { data: { name: business }, headers: { cookie } })).ok()).toBe(true)
    await api.dispose()
    await use(owner)
  },
})

/**
 * WebKit refuses our made-up certificate for links marked as downloads, before it asks the server.
 * Without the mark, the server's answer still makes it a download.
 */
function withoutDownload() {
  Object.defineProperty(HTMLAnchorElement.prototype, "download", { set() {} })
  const set = Element.prototype.setAttribute
  Element.prototype.setAttribute = function (name, value) {
    if (name !== "download") set.call(this, name, value)
  }
}

export async function enter(page: Page, url: string) {
  await page.goto(url)
  await page.getByLabel("Email", { exact: true }).fill(owner.email)
  await page.getByLabel("Password", { exact: true }).fill(owner.password)
  await page.getByRole("button", { name: "Sign in", exact: true }).click()
}

/** Opens the page's three values for the phone. Without HTTPS there is no setup link, and they are there at once. */
export async function byHand(page: Page, server: Server) {
  const safe = server.url.startsWith("https://")
  await expect(page.getByRole("heading", { level: 1, name: safe ? "Scan this with the phone" : "Enter this on the phone" })).toBeVisible()
  if (safe) await page.getByRole("button", { name: "Show", exact: true }).click()
}

/** Checks how a screen is built, and keeps a picture of it when PICTURES is a folder. */
export async function look(page: Page, name: string) {
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible()
  const { violations } = await new AxeBuilder({ page }).analyze()
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`)).toEqual([])
  const size = page.viewportSize()!
  for (const width of [size.width, 320]) {
    await page.setViewportSize({ ...size, width })
    expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), `${name} is too wide at ${width}`).toBeLessThanOrEqual(0)
  }
  await page.setViewportSize(size)
  if (process.env.PICTURES) await page.screenshot({ path: path.join(process.env.PICTURES, `${name}-${test.info().project.name}.png`), fullPage: true })
}
