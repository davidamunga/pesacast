import type { Page } from "@playwright/test"
import { createHmac } from "node:crypto"
import { createServer } from "node:http"
import type { AddressInfo } from "node:net"
import { business, enter, expect, look, owner, test as base } from "./server"

type Got = { body: string; ref?: string; good: boolean }
type Shop = { url: string; secret: string; status: number; got: Got[] }

/** Someone's own software. It checks signatures as docs/server/integrate.md says. */
const test = base.extend<{ shop: Shop }>({
  // eslint-disable-next-line no-empty-pattern -- Playwright reads the pattern
  shop: async ({}, use) => {
    const shop: Shop = { url: "", secret: "", status: 200, got: [] }
    const server = createServer((request, answer) => {
      let body = ""
      request.on("data", (chunk: Buffer) => (body += chunk.toString()))
      request.on("end", () => {
        const signature = createHmac("sha256", shop.secret).update(`${request.headers["x-pesacast-timestamp"]}.${body}`).digest("hex")
        const good = request.headers["x-pesacast-signature"] === `v1=${signature}`
        shop.got.push({ body, good, ref: (JSON.parse(body) as { transactions: { ref: string }[] }).transactions[0]?.ref })
        answer.writeHead(good ? shop.status : 401).end()
      })
    })
    await new Promise<void>((ready) => server.listen(0, "127.0.0.1", ready))
    shop.url = `http://127.0.0.1:${(server.address() as AddressInfo).port}/payments`
    await use(shop)
    server.closeAllConnections()
    server.close()
  },
})

const title = (page: Page, name: string) => expect(page.getByRole("heading", { level: 1, name, exact: true })).toBeVisible()
const press = (page: Page, name: string) => page.getByRole("button", { name, exact: true }).click()
const follow = (page: Page, name: string) => page.getByRole("main").getByRole("link", { name, exact: true }).click()
const field = (page: Page, name: string) => page.getByLabel(name, { exact: true })
const tab = (page: Page, name: string) => page.getByRole("navigation", { name: "Menu" }).getByRole("link", { name })
const shown = (page: Page, name: string) => page.getByRole("term").filter({ hasText: name }).locator("xpath=following-sibling::dd")

async function addWebhook(page: Page, shop: Shop, name = "Online shop") {
  await tab(page, "Integrations").click()
  await follow(page, "Add webhook")
  await field(page, "Name").fill(name)
  await field(page, "Address").fill(shop.url)
  await field(page, "Current password").fill(owner.password)
  await press(page, "Continue")
  await title(page, "Copy the signing secret")
  shop.secret = (await shown(page, "Signing secret").textContent())!
}

test.beforeEach(({ signedUp }) => void signedUp)

test("sends payments to a shop's software, from nothing", async ({ page, server, shop }) => {
  const till = server.addNumber("Till A")
  server.addNumber("Deliveries")
  await enter(page, server.url)
  await tab(page, "Integrations").click()
  await title(page, "Integrations")
  await expect(tab(page, "Integrations")).toHaveAttribute("aria-current", "page")
  await expect(page.getByText("No webhooks yet")).toBeVisible()
  await look(page, "integrations-empty")

  await follow(page, "Add webhook")
  await title(page, "Add a webhook")
  await field(page, "Name").fill("Online shop")
  await field(page, "Address").fill("shop.example")
  await page.getByRole("checkbox", { name: "Every number" }).click()
  await field(page, "Current password").fill(owner.password)
  await press(page, "Continue")
  await expect(page.getByText("Enter an address that starts with https://")).toBeVisible()
  await field(page, "Address").fill(shop.url)
  await press(page, "Continue")
  await expect(page.getByRole("alert").filter({ hasText: "Choose at least one number." })).toBeVisible()
  await page.getByText("Till A", { exact: true }).click({ force: true }) // the whole line can be pressed
  await expect(page.getByText("Choose at least one number.")).toHaveCount(0)
  await look(page, "webhook-add")
  await press(page, "Continue")

  await title(page, "Copy the signing secret")
  await press(page, "Send a test and start") // before the shop knows the secret
  await expect(page.getByRole("alert").filter({ hasText: "It refused the signature (401)" })).toBeVisible()
  await look(page, "webhook-secret")
  await till.send({ ref: "TLT8M3C7RK", amount: 250, from: "Esther Nyambura" })
  shop.secret = (await shown(page, "Signing secret").textContent())!
  await press(page, "Send a test and start")
  await title(page, "Online shop")
  await expect(page.getByText("The test arrived.")).toBeVisible()

  const sent = page.getByRole("list", { name: "Payments sent" }).getByRole("listitem")
  await expect(sent).toContainText(/Esther Nyambura.*Sent today/s) // it waited
  await till.send({ ref: "TLT8M3C7RL", amount: 1850, from: "Brian Otieno" }, { ref: "TLT8M3C7RM", amount: 90, direction: "sent" })
  await expect(sent.first()).toContainText(/Brian Otieno.*Sent today/s)
  await expect(sent).toHaveCount(2)
  await expect(page.getByText("Working", { exact: true })).toBeVisible()
  await look(page, "webhook")
  expect(shop.got.filter((g) => g.good).map((g) => g.ref)).toEqual([undefined, "TLT8M3C7RK", "TLT8M3C7RL"])
  expect(shop.got.at(-1)?.body).toContain(business)
  expect(shop.got.at(-1)?.body).not.toContain("balance")
})

test("says when the software stops taking payments, and carries on after", async ({ page, server, shop }) => {
  const till = server.addNumber("Till A")
  await enter(page, server.url)
  await till.send({ ref: "TLT8M3C7RA", amount: 10 })
  await addWebhook(page, shop)
  await press(page, "Send a test and start")
  await title(page, "Online shop")
  const sent = page.getByRole("list", { name: "Payments sent" }).getByRole("listitem")

  shop.status = 422
  await till.send({ ref: "TLT8M3C7RK", amount: 250, from: "Esther Nyambura" })
  await expect(page.getByText("1 payment was refused and will not be sent again by itself.")).toBeVisible()
  shop.status = 500
  await till.send({ ref: "TLT8M3C7RL", amount: 1850, from: "Brian Otieno" })
  await expect(page.getByText("Not getting through", { exact: true })).toBeVisible()
  await expect(sent.first()).toContainText("Waiting. It had a problem of its own (500).")
  await look(page, "webhook-failing")
  await page.getByRole("radio", { name: "Refused" }).click()
  await expect(sent).toHaveCount(1)
  await tab(page, "Integrations").click()
  await expect(page.getByRole("list", { name: "Webhooks" })).toContainText("Not getting through")

  shop.secret = "another"
  await page.getByRole("list", { name: "Webhooks" }).getByRole("link").click()
  await expect(page.getByText("Stopped: it refused a payment")).toBeVisible({ timeout: 12_000 }) // at the next try
  await tab(page, "Payments").click()
  await expect(page.getByText("Online shop no longer gets your payments.")).toBeVisible()
  await look(page, "payments-webhook-stopped")
  await follow(page, "See why")

  await follow(page, "Replace")
  await title(page, "Replace the signing secret?")
  await look(page, "webhook-replace-secret")
  await field(page, "Current password").fill(owner.password)
  await press(page, "Replace secret")
  await title(page, "Copy the signing secret")
  shop.secret = (await shown(page, "Signing secret").textContent())!
  shop.status = 200
  await press(page, "Send a test and start again")
  await title(page, "Online shop")
  await press(page, "Send refused payments again")
  await expect(sent.filter({ hasText: "Sent today" })).toHaveCount(2)
  expect(shop.got.slice(-2).map((g) => g.ref).sort()).toEqual(["TLT8M3C7RK", "TLT8M3C7RL"])
})

test("changes, pauses and removes a webhook", async ({ page, server, shop }) => {
  const till = server.addNumber("Till A")
  await enter(page, server.url)
  await till.send({ ref: "TLT8M3C7RA", amount: 10 })
  await addWebhook(page, shop)
  await follow(page, "Start it later")
  await title(page, "Online shop")
  await expect(page.getByText("Not started yet")).toBeVisible()
  await look(page, "webhook-new")
  await press(page, "Send a test and start")
  await expect(page.getByText("Working", { exact: true })).toBeVisible()

  await press(page, "Pause")
  await expect(page.getByText("Paused", { exact: true })).toBeVisible()
  await till.send({ ref: "TLT8M3C7RK", amount: 250 })
  await expect(page.getByText("1 payment is waiting.")).toBeVisible()

  await follow(page, "Edit")
  await field(page, "Name").fill("Accounts")
  const losing = page.getByText("1 payment has not been taken yet.")
  await expect(losing).toBeHidden()
  await page.getByRole("checkbox", { name: "Every number" }).click()
  await expect(losing).toBeVisible()
  await look(page, "webhook-edit-less")
  await page.getByRole("checkbox", { name: "Every number" }).click()
  await expect(losing).toBeHidden()
  await page.getByRole("checkbox", { name: "Balances" }).click()
  await field(page, "Current password").fill("not this")
  await press(page, "Save")
  await expect(page.getByText("This is not your current password.").first()).toBeVisible()
  await look(page, "webhook-edit")
  await field(page, "Current password").fill(owner.password)
  await press(page, "Save")
  await title(page, "Accounts")
  await expect(page.getByText("Money received, with balances")).toBeVisible()

  await follow(page, "Remove")
  await expect(page.getByText("1 payment will not be sent to it")).toBeVisible()
  await look(page, "webhook-remove")
  await press(page, "Remove webhook")
  await title(page, "Integrations")
  await expect(page.getByRole("status").filter({ hasText: "Accounts was removed." })).toBeVisible()
  await page.goBack()
})

test("makes an API key, uses it, and removes it", async ({ page, server }) => {
  const till = server.addNumber("Till A")
  await till.send({ ref: "TLT8M3C7RK", amount: 250.5, from: "Esther Nyambura" })
  await enter(page, server.url)
  await tab(page, "Integrations").click()
  await follow(page, "Add key")
  await title(page, "Add an API key")
  await field(page, "Name").fill("Bookkeeping")
  await field(page, "Current password").fill(owner.password)
  await look(page, "key-add")
  await press(page, "Make key")
  await title(page, "Copy your key")
  await look(page, "key-made")
  const key = (await shown(page, "API key").textContent())!
  const get = (path: string) => fetch(server.direct + path, { headers: { Authorization: `Bearer ${key}` } })
  const answer = (await (await get("/v1/payments?ref=TLT8M3C7RK")).json()) as { payments: { amount: number }[] }
  expect(answer.payments.map((p) => p.amount)).toEqual([250.5])

  await follow(page, "I’ve saved it")
  const keys = page.getByRole("list", { name: "API keys" })
  await expect(keys).toContainText(`Ends in ${key.slice(-4)}. Used today`)
  await look(page, "integrations")
  await follow(page, "Remove Bookkeeping")
  await title(page, "Remove Bookkeeping?")
  await look(page, "key-remove")
  await press(page, "Remove key")
  await title(page, "Integrations")
  await expect(keys).toBeHidden()
  expect((await get("/v1/payments")).status).toBe(401)
})
