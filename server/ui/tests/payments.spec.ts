import type { Page } from "@playwright/test"
import { readFileSync } from "node:fs"
import { enter, expect, look, test, type Sent } from "./server"

const title = (page: Page, name: string) => expect(page.getByRole("heading", { level: 1, name })).toBeAttached()
const minutes = (n: number) => new Date(Date.now() - n * 60_000)
const search = (page: Page) => page.getByRole("textbox", { name: "Search by code, name or amount" })
const latest = (page: Page) => page.getByRole("region", { name: "Latest payment" })
const listed = (page: Page) => page.getByRole("region", { name: "Payments", exact: true })
const some: Sent[] = [
  { ref: "TLT8K2M4QA", amount: 1200, from: "Grace Achieng", at: minutes(1) },
  { ref: "TLT8K1X9PD", amount: 350, from: "Brian Otieno", at: minutes(5) },
  { ref: "TLT8J7R2WE", amount: 3200.5, from: "Mwangaza  Wholesalers Limited", at: minutes(13), balance: 48310 },
  { ref: "TLT8H9C3VK", amount: 2000, from: "KPLC Prepaid", direction: "paid", at: minutes(31) },
]

test.use({ timezoneId: "America/New_York" }) // the page must show Kenya's time all the same
test.beforeEach(({ signedUp }) => void signedUp)

test("goes from an empty business to its first payments without a reload", async ({ page, server }) => {
  await enter(page, server.url)
  await title(page, "Connect a number")
  await look(page, "payments-empty")

  const phone = server.addNumber("Moi Avenue till")
  await title(page, "Set up the phone for Moi Avenue till")
  await look(page, "payments-set-up-phone")
  await phone.test()
  await title(page, "Moi Avenue till is connected")
  await look(page, "payments-connected")

  await phone.send({ ref: "TLT8M3C7RK", amount: 250, from: "Esther Nyambura" })
  await title(page, "Your first payment is here")
  await expect(page.getByText("KES 250")).toBeVisible()
  await look(page, "payments-first")

  await phone.send({ ref: "TLT8M3C7RL", amount: 1000.5, from: "Peter Kamau" })
  await expect(latest(page)).toContainText("KES 1,000.50")
  await expect(latest(page)).toContainText("Received todayM-PESAKES 1,250.502 payments")
  await expect(listed(page)).toContainText("Esther Nyambura")
  await expect(listed(page)).not.toContainText("Peter Kamau")

  // One that arrives is pointed out for a moment. One that a filter brings up is not.
  const washed = () => page.evaluate(() => document.getAnimations().some((a) => a instanceof CSSTransition && a.transitionProperty === "background-color" && (a.effect as KeyframeEffect).target?.classList.contains("row")))
  await page.getByRole("radio", { name: "In", exact: true }).click()
  await expect(listed(page)).toContainText("Peter Kamau")
  expect(await washed()).toBe(false)
  await phone.send({ ref: "TLT8M3C7RM", amount: 5, from: "Alice Nduta" })
  await expect.poll(washed).toBe(true)
})

test("keeps a till and M-PESA apart", async ({ page, server }) => {
  const till = { account: "till", at: minutes(3) }
  await server.addNumber("Moi Avenue").send(
    { ref: "TLT8K2M4QA", amount: 1200, from: "Grace Achieng", ...till },
    { ref: "TLT8K2M4QB", amount: 1200, from: "MAMA NJERI STORES", direction: "settlement_in", ...till },
    { ref: "TLT8K2M4QB", amount: 1200, from: "Head office", direction: "settlement_out", ...till },
    { ref: "TLT8K1X9PD", amount: 350, from: "Brian Otieno", at: minutes(5) },
    { ref: "TLT8K1X9PE", amount: 500, from: "Agent Moi Avenue", direction: "deposited", at: minutes(6) },
  )
  await enter(page, server.url)
  await expect(latest(page)).toContainText("TillKES 1,2001 payment")
  await expect(latest(page)).toContainText("M-PESAKES 3501 payment")
  await expect(latest(page)).toContainText("M-PESA can include money you took out of the till.")
  const rows = listed(page).getByRole("listitem")
  await expect(rows).toHaveCount(4)
  await expect(rows.filter({ hasText: "Settled to head office · Till" })).toContainText("−1,200")
  await expect(rows.filter({ hasText: "Settlement in · Till" })).toContainText("+1,200")
  await expect(rows.filter({ hasText: "Cash deposited · M-PESA" })).toContainText("+500")
  await look(page, "payments-two-accounts")

  // One choice is about the list and the charts, and both charts say what they are about.
  const over = page.getByRole("region", { name: "Received over time" })
  const charts = over.getByRole("heading", { level: 2 })
  await expect(charts).toHaveText(["Till · KES 1,200", "M-PESA · KES 350"])
  await over.getByRole("radio", { name: "7 days" }).click()
  await expect(over.getByRole("list", { name: "Till: received each day" })).toBeVisible()
  const account = page.getByRole("radiogroup", { name: "Account" })
  await account.getByRole("radio", { name: "M-PESA" }).click()
  await expect(charts).toHaveText(["M-PESA · KES 350"])
  await expect(rows).toHaveCount(2)

  const show = page.getByRole("radiogroup", { name: "Show" })
  await show.getByRole("radio", { name: "Out" }).click()
  await expect(listed(page)).toContainText("No payments like this.")
  await page.getByRole("button", { name: "Clear filters" }).click()
  await expect(charts).toHaveCount(2)
  await show.getByRole("radio", { name: "Moved" }).click()
  await expect(rows).toHaveCount(3)
  await account.getByRole("radio", { name: "Till", exact: true }).click()
  await expect(rows).toHaveCount(2)
  await rows.filter({ hasText: "Settled to head office" }).click()
  await title(page, "KES 1,200")
  await expect(page.getByText("Not counted as received. Customers had already paid this money.")).toBeVisible()
  await expect(page.getByRole("definition").filter({ hasText: "Till" })).toBeVisible()
  await look(page, "payment-settlement")
  await page.goBack()
  await expect(rows).toHaveCount(2)
  await expect(over.getByRole("radio", { name: "7 days" })).toBeChecked() // what was chosen is still there

  await search(page).fill("TLT8K2M4QA")
  await expect(page.getByRole("heading", { name: "Message received" })).toBeVisible()
  await expect(page.getByRole("definition").filter({ hasText: "Till" })).toBeVisible()
})

test("keeps large amounts whole on a narrow phone", async ({ page, server }) => {
  const large = 1_234_567.5
  await server.addNumber("Kimathi Street").send({ ref: "TLT8K2M4QC", amount: large, from: "Grace Achieng", account: "till" }, { ref: "TLT8K2M4QD", amount: 640, from: "Brian Otieno", at: minutes(5) })
  await server.addNumber("Moi Avenue").send({ ref: "TLT8K2M4QE", amount: 90, from: "Faith Wanjiku", at: minutes(9) })
  await enter(page, server.url)
  await expect(latest(page)).toContainText("1,234,567.50")
  await page.setViewportSize({ width: 320, height: 700 })
  const lines = (text: string) => page.getByRole("main").getByText(text, { exact: true }).evaluateAll((all) => all.map((e) => Math.round(e.getBoundingClientRect().height / parseFloat(getComputedStyle(e).lineHeight))))
  expect(new Set(await lines("1,234,567.50"))).toEqual(new Set([1]))
  if (process.env.PICTURES) await page.screenshot({ path: `${process.env.PICTURES}/payments-large-${test.info().project.name}.png`, fullPage: true })
  await page.getByRole("link", { name: "Numbers" }).click()
  const row = page.getByRole("list", { name: "Numbers" }).getByRole("listitem")
  await expect(row.first()).toContainText("Till 1,234,567.50")
  await expect(row.last()).toContainText("M-PESA 90") // named, because another number has a till
  for (const box of [await row.first().boundingBox(), await row.last().boundingBox()]) expect(box!.height).toBeLessThan(200)
  await look(page, "numbers-large")
})

test("shows, filters and opens payments", async ({ page, server }) => {
  const till = server.addNumber("Kimathi Street till")
  await till.send(...some, { ref: "TLL0000001", amount: 900, from: "Last Week", at: new Date(Date.now() - 7 * 86_400_000 - 60_000) })
  await server.addNumber("A till with quite a long name, Tom Mboya Street").send({ ref: "TLT8J4B8ZN", amount: 640, from: "Faith Wanjiku", at: minutes(9) })
  await enter(page, server.url)
  await title(page, "Payments")
  await expect(latest(page)).toContainText("Grace Achieng")
  const total = await latest(page).getByRole("definition").first().textContent()
  expect(total).toMatch(/^KES [\d,.]+$/)
  const kenya = new Intl.DateTimeFormat("en-US", { timeZone: "Africa/Nairobi", hour: "numeric", minute: "2-digit" }).format(some[0]!.at)
  await expect(latest(page)).toContainText(kenya)
  await expect(page.getByRole("region", { name: "Received over time" })).toBeVisible()
  await look(page, "payments")

  const rows = listed(page).getByRole("listitem")
  await expect(rows).toHaveCount(5)
  await page.getByRole("radio", { name: "Out" }).click()
  await expect(rows).toHaveCount(1)
  await expect(rows).toContainText("−2,000")
  await page.getByRole("radio", { name: "In", exact: true }).click()
  await expect(rows).toHaveCount(5) // now with the latest
  await page.getByRole("combobox", { name: "Number" }).or(page.getByRole("button", { name: "Number" })).first().click()
  await look(page, "payments-pick-number")
  await page.getByRole("option", { name: /A till with/ }).click()
  await expect(rows).toHaveCount(1)
  await expect(rows).toContainText("Faith Wanjiku")
  await expect(page).toHaveURL(/show=in&number=num_/)
  await page.reload()
  await expect(rows).toHaveCount(1)

  await rows.getByRole("link").click()
  await title(page, "KES 640")
  await look(page, "payment")
  await page.getByRole("main").getByRole("link", { name: "Payments" }).click()
  await expect(rows).toHaveCount(1) // the filter is still there
  await page.getByRole("radio", { name: "Out" }).click()
  await expect(listed(page)).toContainText("No payments like this.")
  await look(page, "payments-none-like-this")
})

test("searches", async ({ page, server }) => {
  const till = server.addNumber("Kimathi Street till")
  await till.send(...some)
  await enter(page, server.url)
  await title(page, "Payments")

  await search(page).fill("tlt8j7r2we ")
  await expect(page.getByRole("heading", { name: "Message received" })).toBeVisible()
  await expect(page.getByText("KES 3,200.50")).toBeVisible()
  await expect(page).not.toHaveURL(/tlt8/i) // what people search for stays out of the address
  await look(page, "search-code")
  await page.getByRole("link", { name: "View payment" }).click()
  await title(page, "KES 3,200.50")
  await expect(page.getByText("KES 48,310")).toBeVisible()
  await page.goBack()
  await expect(search(page)).toHaveValue("tlt8j7r2we")

  await search(page).fill("TLT8H9C3VK") // money that went out was not received
  await expect(page.getByRole("heading", { name: "1 payment" })).toBeVisible()
  await expect(page.getByText("Message received")).toHaveCount(0)

  await search(page).fill("wholesalers mwangaza")
  await expect(page.getByRole("listitem")).toHaveCount(1)
  await search(page).fill("1,200")
  await expect(page.getByRole("listitem")).toContainText("Grace Achieng")
  await search(page).fill("tlt8")
  await expect(page.getByRole("heading", { name: "4 payments" })).toBeVisible()
  await look(page, "search-several")

  await search(page).fill("TLT8K9Z1AB")
  await expect(page.getByText("TLT8K9Z1AB hasn’t arrived.")).toBeVisible()
  await look(page, "search-none")
  await till.send({ ref: "TLT8K9Z1AB", amount: 75 }) // the customer waits at the counter
  await expect(page.getByRole("heading", { name: "Message received" })).toBeVisible()

  await search(page).fill("nobody <b>")
  await expect(page.getByText("Nothing matches “nobody <b>”.")).toBeVisible()
  await page.getByRole("button", { name: "Clear search" }).last().click()
  await expect(latest(page)).toBeVisible()
  await expect(search(page)).toHaveValue("")
})

test("pages through a long list and exports it", async ({ page, server }) => {
  const till = server.addNumber("Kimathi Street till")
  const many = Array.from({ length: 30 }, (_, i) => ({ ref: `TLT${1000 + i}`, amount: i + 1, from: i ? "Jane" : "=SUM(A1)", at: new Date(Date.now() - i * 3_600_000) }))
  await till.send(...many)
  await enter(page, server.url)
  const rows = listed(page).getByRole("listitem")
  await expect(rows).toHaveCount(24)
  await page.getByRole("button", { name: "Show more" }).click()
  await expect(rows).toHaveCount(29)
  await expect(page.getByRole("button", { name: "Show more" })).toHaveCount(0)
  await expect(listed(page).getByRole("heading").last()).toHaveText(/Yesterday|\w{3},? \d+ \w{3}/)

  const download = page.waitForEvent("download")
  await page.getByRole("link", { name: "Export all" }).click()
  const file = await download
  expect(file.suggestedFilename()).toBe("pesacast-payments-all.csv")
  const text = readFileSync(await file.path(), "utf8")
  expect(text.trim().split("\r\n")).toHaveLength(31)
  expect(text).toContain("'=SUM(A1)")
})

test("says when the connection is lost, and catches up", async ({ page, server }) => {
  const till = server.addNumber("Kimathi Street till")
  await till.send(...some)
  await enter(page, server.url)
  await expect(latest(page)).toContainText("Grace Achieng")
  server.stop()
  await expect(page.getByText("Reconnecting…")).toBeVisible()
  await expect(latest(page)).toContainText(/up to \d+:\d\d [AP]M/)
  await expect(latest(page)).toContainText("Grace Achieng")
  await look(page, "payments-reconnecting")
  await server.start()
  await till.send({ ref: "TLT8M0A1BC", amount: 99, from: "Alice Nduta" })
  await expect(latest(page)).toContainText("Alice Nduta", { timeout: 15_000 })
  await expect(page.getByText("Reconnecting…")).toHaveCount(0)
})

test("shows that it is loading, and a failure that can be tried again", async ({ page, server }) => {
  await server.addNumber("Kimathi Street till").send(...some)
  let broken = true
  let waiting = true
  await page.route("**/totals*", async (route) => {
    while (waiting) await new Promise((r) => setTimeout(r, 50))
    if (broken) return route.fulfill({ status: 503, json: { code: "busy", message: "The server is busy. Try again in a moment." } })
    return route.continue()
  })
  await enter(page, server.url)
  await expect(page.getByRole("status", { name: "Loading payments" })).toBeVisible()
  if (process.env.PICTURES) await page.screenshot({ path: `${process.env.PICTURES}/payments-loading-${test.info().project.name}.png` })
  waiting = false
  await expect(page.getByRole("alert")).toContainText("The server is busy.")
  await look(page, "payments-failed")
  broken = false
  await page.getByRole("button", { name: "Try again" }).click()
  await expect(latest(page)).toContainText("Grace Achieng")
})

test("switches business, and follows a sign-out elsewhere", async ({ page, server, context }) => {
  await server.addNumber("Kimathi Street till").send(...some)
  await enter(page, server.url)
  await expect(latest(page)).toBeVisible()
  expect((await page.request.post(`${server.url}/api/businesses`, { data: { name: "Mama Njeri Stores" }, headers: { cookie: (await context.cookies()).map((c) => `${c.name}=${c.value}`).join("; ") } })).ok()).toBe(true)
  await page.reload()
  await page.getByRole("combobox", { name: "Business" }).or(page.getByRole("button", { name: "Business" })).first().click()
  await page.getByRole("option", { name: "Mama Njeri Stores" }).click()
  await title(page, "Connect a number")
  await page.goto(server.url)
  await title(page, "Connect a number") // it remembers
  await page.goto(`${server.url}/b/biz_none`)
  await title(page, "This page does not exist")
  await page.goto(server.url)
  await page.getByRole("link", { name: "Your account" }).click()
  await page.getByRole("button", { name: "Sign out this device" }).click()
  await title(page, "Sign in to PesaCast")
})
