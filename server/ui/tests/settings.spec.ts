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

test("shows earlier backups, a failed one, and Postgres", async ({ page, server }) => {
  const at = (day: number) => ({ name: `pesacast-2026-12-${day}-0300.db`, at: `2026-12-${day}T03:00:00+03:00`, size: 2_400_000 })
  const settings = { version: "1.0.0", database: "sqlite", address: "https://pay.example.co.ke", address_fixed: true, backups: [28, 27, 26, 25, 24, 23, 22].map(at), backup_problem: "no_space" }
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

  Object.assign(settings, { database: "postgres", backups: [], backup_problem: undefined })
  await page.reload()
  await expect(page.getByText("PesaCast does not back up a Postgres database.")).toBeVisible()
  await expect(page.getByRole("button", { name: "Back up now" })).toHaveCount(0)
  await look(page, "settings-postgres")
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
  await expect(page.getByText(/^https:\/\/pay\.example\.co\.ke\/in\/num_/)).toBeVisible()
})
