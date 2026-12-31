import type { Page } from "@playwright/test"
import { readFileSync } from "node:fs"
import { enter, expect, look, owner, test } from "./server"

const title = (page: Page, name: string) => expect(page.getByRole("heading", { level: 1, name, exact: true })).toBeVisible()
const press = (page: Page, name: string) => page.getByRole("button", { name, exact: true }).click()
const field = (page: Page, name: string) => page.getByLabel(name, { exact: true })
const open = async (page: Page, url: string) => {
  await enter(page, url)
  const tab = page.getByRole("navigation", { name: "Menu" }).getByRole("link", { name: "Settings" })
  await tab.click()
  await title(page, "Settings")
  await expect(tab).toHaveAttribute("aria-current", "page")
}

test.beforeEach(({ signedUp }) => void signedUp)

test("makes and downloads a backup", async ({ page, server }) => {
  await server.addNumber("Till").send({ ref: "TLT8M3C7RK", amount: 250 })
  await open(page, server.url)
  const backups = page.getByRole("list", { name: "Backups" }).getByRole("listitem")
  await expect(async () => {
    await page.reload()
    await expect(backups).toHaveCount(1, { timeout: 1000 }) // the server made one when it started
  }).toPass()
  await press(page, "Back up now")
  await expect(page.getByText("Backup made.")).toBeVisible()
  await expect(backups).toHaveCount(1) // one a day
  await expect(backups).toContainText(/Today, \d+:\d\d [AP]M\d+ KB/)
  await look(page, "settings")

  await backups.getByRole("link").click()
  await title(page, "Download a backup")
  await page.reload()
  await title(page, "Download a backup")
  await expect(field(page, "Current password")).toBeFocused()
  await field(page, "Current password").fill("not this one at all")
  await press(page, "Download")
  await expect(page.locator("[data-slot=field-error]").filter({ hasText: "This is not your current password." })).toBeVisible()
  await look(page, "settings-download")
  await field(page, "Current password").fill(owner.password)
  const [file] = await Promise.all([page.waitForEvent("download"), press(page, "Download")])
  expect(file.suggestedFilename()).toMatch(/^pesacast-\d{4}-\d\d-\d\d-\d{4}\.db$/)
  const saved = readFileSync(await file.path())
  expect(saved.subarray(0, 15).toString()).toBe("SQLite format 3")
  expect(saved.includes("TLT8M3C7RK")).toBe(true)
  await title(page, "Settings")
  await expect(page.getByRole("status").filter({ hasText: "Download started." })).toBeVisible()

  await page.goto(`${server.url}/settings/backups/pesacast-2020-01-01-0300`)
  await title(page, "This backup is gone")
})

test("shows earlier backups, and a failed one", async ({ page, server }) => {
  const at = (day: number) => ({ name: `pesacast-2026-12-${day}-0300.db`, at: `2026-12-${day}T03:00:00+03:00`, size: 2_400_000 })
  const settings = { version: "1.0.0", database: "sqlite", address: "https://pay.example.co.ke", address_fixed: true, backups: [28, 27, 26, 25, 24, 23, 22].map(at), backup_problem: "no_space", updates: { automatic: true, latest: "1.1.0", newer: true, checked_at: `2026-12-28T03:00:00+03:00`, failed: false } }
  await page.route("**/api/settings", (route) => route.fulfill({ json: settings }))
  await open(page, server.url)
  const backups = page.getByRole("list", { name: "Backups" }).getByRole("listitem")
  await expect(backups).toHaveCount(1)
  await expect(page.getByText("The last backup failed. The server does not have enough free space.")).toBeVisible()
  await expect(page.getByText("PESACAST_DOMAIN")).toBeVisible()
  await expect(page.getByRole("link", { name: /address/ })).toHaveCount(0)
  await press(page, "Show earlier backups")
  await expect(backups).toHaveCount(7)
  await expect(backups.last()).toContainText("2.4 MB")
  await look(page, "settings-problem")
})

test("sets the address that phones use", async ({ page, server }) => {
  await open(page, server.url)
  await page.getByRole("link", { name: "Add address" }).click()
  await title(page, "Add the address")
  await field(page, "Address").fill("http://pay.example.co.ke")
  await field(page, "Current password").fill(owner.password)
  await press(page, "Save")
  await expect(page.locator("[data-slot=field-error]").filter({ hasText: "starts with https://" })).toBeVisible()
  await expect(field(page, "Address")).toBeFocused()
  await field(page, "Address").fill("https://pay.example.co.ke/")
  await press(page, "Save")
  await title(page, "Settings")
  await expect(page.getByText("https://pay.example.co.ke", { exact: true })).toBeVisible()

  await page.getByRole("link", { name: "Change address" }).click()
  await expect(page.getByText("Connected phones keep using the old address.")).toBeVisible()
  await look(page, "settings-address")

  await page.getByRole("navigation", { name: "Menu" }).getByRole("link", { name: "Numbers" }).click()
  await page.getByRole("main").getByRole("link", { name: "Add number" }).first().click()
  await field(page, "Name").fill("Till")
  await field(page, "M-PESA number or till").fill("0712 345 678")
  await press(page, "Continue")
  await page.getByRole("button", { name: "Show", exact: true }).click()
  await expect(page.getByText(/^https:\/\/pay\.example\.co\.ke\/in\/num_/)).toBeVisible()
})

test("changes the theme of this browser", async ({ page, server }) => {
  await open(page, server.url)
  const isDark = () => page.evaluate(() => getComputedStyle(document.body).backgroundColor === "rgb(11, 11, 13)")
  const device = await isDark()
  const themes = page.getByRole("radiogroup", { name: "Theme" }).or(page.getByRole("group", { name: "Theme" }))
  for (const [name, dark] of [["Light", false], ["Dark", true]] as const) {
    await themes.getByText(name, { exact: true }).click()
    await expect.poll(isDark).toBe(dark)
    await page.reload()
    await title(page, "Settings")
    expect(await isDark()).toBe(dark)
    await look(page, `settings-${name.toLowerCase()}`)
  }
  await themes.getByText("Automatic", { exact: true }).click()
  await expect.poll(isDark).toBe(device)
})

test("gives a business its own logo and color", async ({ page, server }) => {
  await open(page, server.url)
  const logo = page.getByRole("banner").getByRole("img", { includeHidden: true }).or(page.getByRole("banner").locator("img"))
  const accent = () => page.evaluate(() => document.documentElement.style.getPropertyValue("--button-top"))
  await page.getByRole("link", { name: "Change the logo and color of Baraka Hardware" }).click()
  await title(page, "Logo and color of Baraka Hardware")

  const file = page.locator("input[type=file]")
  await file.setInputFiles({ name: "notes.png", mimeType: "image/png", buffer: Buffer.from("not a picture") })
  await expect(page.getByRole("alert").filter({ hasText: "This picture can’t be used." })).toBeVisible()
  await file.setInputFiles("ui/src/logo.png")
  await expect(page.getByText("Logo saved.")).toBeVisible()
  await expect(logo.first()).toHaveAttribute("src", /\/api\/businesses\/.+\/logo\?v=logo_/)
  await expect.poll(() => logo.first().evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(192)

  // Every color must be readable, also a bad choice. look checks that.
  await page.getByText("Purple", { exact: true }).locator("xpath=..").click()
  await press(page, "Save color")
  await expect(page.getByText("Color saved.")).toBeVisible()
  expect(await accent()).toBe("#7e22ce")
  await look(page, "look-purple")
  await field(page, "Another color").fill("#ffff66")
  await press(page, "Save color")
  await expect.poll(accent).not.toBe("#7e22ce")
  await look(page, "look-yellow")
  await page.reload()
  await title(page, "Logo and color of Baraka Hardware")
  expect(await accent()).not.toBe("")

  await page.getByRole("main").getByRole("link", { name: "Settings" }).click()
  await look(page, "settings-look")
  // A page about all of them has PesaCast's own.
  await page.goto(`${server.url}/businesses`)
  await title(page, "Businesses")
  expect(await accent()).toBe("")

  await page.goBack()
  await page.getByRole("link", { name: "Change the logo and color of Baraka Hardware" }).click()
  await press(page, "Remove")
  await expect(page.getByText("Logo removed.")).toBeVisible()
  await page.getByText("PesaCast green", { exact: true }).locator("xpath=..").click()
  await press(page, "Save color")
  await expect.poll(accent).toBe("")
})

test("checks for updates, and can stop doing that", async ({ page, server }) => {
  // The real check asks GitHub, which a test must not need.
  const updates = { automatic: true, newer: false, failed: false } as Record<string, unknown>
  await page.route("**/api/settings", async (route) => {
    const answer = await route.fetch()
    const all = await answer.json()
    await route.fulfill({ json: { ...all, version: "0.3.0", updates: { ...updates, automatic: all.updates.automatic } } })
  })
  let next: Record<string, unknown> = { failed: true }
  await page.route("**/api/settings/updates/check", (route) => {
    Object.assign(updates, { checked_at: new Date().toISOString(), failed: false, ...next })
    return route.fulfill({ json: updates })
  })
  await open(page, server.url)
  await expect(page.getByText("Not checked yet")).toBeVisible()
  await press(page, "Check now")
  await expect(page.getByText(/^GitHub did not answer. Checked today/)).toBeVisible()
  next = { latest: "0.3.0" }
  await press(page, "Check now")
  await expect(page.getByText(/^This is the newest version. Checked today/)).toBeVisible()
  next = { latest: "0.4.0", newer: true }
  await press(page, "Check now")
  await expect(page.getByText("PesaCast 0.4.0 is out")).toBeVisible()
  await look(page, "settings-update")

  const box = page.getByRole("checkbox", { name: "Check automatically" })
  await expect(box).toBeChecked()
  const saved = page.waitForResponse("**/api/settings/updates")
  await box.click()
  expect((await saved).status()).toBe(204)
  await page.reload()
  await expect(box).not.toBeChecked()
})

test("shows who did what", async ({ page, server }) => {
  await server.addNumber("Till").test()
  await page.goto(server.url)
  await field(page, "Email").fill(owner.email)
  await field(page, "Password").fill("not this one at all")
  await press(page, "Sign in")
  await expect(page.getByText("The email or password is wrong.").first()).toBeVisible()
  await open(page, server.url)
  await page.getByRole("link", { name: "View the activity log" }).click()
  await title(page, "Activity")
  const today = page.getByRole("region", { name: "Today" }).getByRole("listitem")
  await expect(today.first()).toContainText("Signed in")
  await expect(today.first()).toContainText(owner.name)
  await expect(today.nth(1)).toContainText(`Wrong password for ${owner.name}`)
  await expect(today.filter({ hasText: "Added the number Till" })).toContainText("A command on the server")
  await expect(today.filter({ hasText: "Set up PesaCast" })).toHaveCount(1)
  await expect(page.getByRole("button", { name: "Show more" })).toHaveCount(0)
  await look(page, "activity")
})

test("shows older activity when asked", async ({ page, server }) => {
  const entry = (n: number) => ({ id: `act_${n}`, at: `2026-12-${28 - Math.floor(n / 20)}T09:00:00Z`, action: "person.sign_in_failed", item: "Njeri Wambui", times: n + 1, ...(n && { last_at: `2026-12-${28 - Math.floor(n / 20)}T09:42:00Z` }) })
  await page.route("**/api/activity*", (route) => {
    const from = route.request().url().includes("before=act_24") ? 25 : 0
    return route.fulfill({ json: { entries: Array.from({ length: from ? 5 : 25 }, (_, i) => entry(from + i)), more: !from } })
  })
  await open(page, server.url)
  await page.getByRole("link", { name: "View the activity log" }).click()
  const all = page.getByRole("main").getByRole("listitem")
  await expect(all).toHaveCount(25)
  await expect(all.nth(1)).toContainText("Not signed in · 2 times · 12:00 PM to 12:42 PM")
  await press(page, "Show more")
  await expect(all).toHaveCount(30)
  await expect(page.getByRole("button", { name: "Show more" })).toHaveCount(0)
})

test("says what a key can see, and what was changed", async ({ page, server }) => {
  const entry = (id: string, more: object) => ({ id, at: "2026-12-28T09:00:00Z", by: { id: "per_1", name: "Njeri Wambui" }, business: { id: "biz_1", name: "New name" }, times: 1, ...more })
  const entries = [
    entry("act_1", { action: "business.renamed", item: "Old name", detail: "New name" }),
    entry("act_2", { action: "key.added", item: "Online shop", changes: ["every_number", "money_out_on", "balances_on"] }),
    entry("act_3", { action: "webhook.redirected", item: "Till system", detail: "Stock", changes: ["till_only", "name"] }),
    entry("act_4", { action: "person.sign_in_failed", by: undefined, business: undefined, times: 3, at: "2026-12-28T20:50:00Z", last_at: "2026-12-28T21:10:00Z" }),
  ]
  await page.route("**/api/activity", (route) => route.fulfill({ json: { entries, more: false } }))
  await open(page, server.url)
  await page.getByRole("link", { name: "View the activity log" }).click()
  const all = page.getByRole("main").getByRole("listitem")
  await expect(all.nth(0)).toHaveText("Renamed Old name to New nameNjeri Wambui · 12:00 PM")
  await expect(all.nth(1)).toContainText("Every number, sees money out, sees balances")
  await expect(all.nth(2)).toContainText("Changed the address of the webhook Till systemOnly the till, new name Stock")
  await expect(all.nth(3)).toContainText(/3 times · 11:50 PM to .+, 12:10 AM/)
  await look(page, "activity-changes")
})
