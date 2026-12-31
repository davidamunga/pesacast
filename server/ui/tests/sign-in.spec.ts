import type { Browser, Page } from "@playwright/test"
import { createHmac } from "node:crypto"
import { readFileSync } from "node:fs"
import { withHttps } from "./https"
import { business, enter, expect, look, owner, test } from "./server"

const title = (page: Page, name: string | RegExp) => expect(page.getByRole("heading", { level: 1, name, exact: true })).toBeVisible()
const press = (page: Page, name: string) => page.getByRole("button", { name, exact: true }).click()
const follow = (page: Page, name: string | RegExp) => page.getByRole("link", { name, exact: true }).click()
const field = (page: Page, name: string) => page.getByLabel(name, { exact: true })
const wrong = (page: Page, text: string) => expect(page.locator("[data-slot=field-error]").filter({ hasText: text })).toBeVisible()
const inside = (page: Page) => expect(page.getByRole("navigation", { name: "Menu" })).toBeVisible()
const password = "a-long-enough-password"

/** What an authenticator app shows. Each code works once, so a test takes the last one, this one, and the next. */
async function code(secret: string, which: -1 | 0 | 1) {
  const left = 30_000 - (Date.now() % 30_000)
  if (left < 4_000) await new Promise((done) => setTimeout(done, left + 100))
  const bits = [...secret].map((c) => "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567".indexOf(c).toString(2).padStart(5, "0")).join("")
  const key = Buffer.from(bits.match(/.{8}/g)!.map((b) => parseInt(b, 2)))
  const step = Buffer.alloc(8)
  step.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30_000) + which))
  const sum = createHmac("sha1", key).update(step).digest()
  return String((sum.readUInt32BE(sum.at(-1)! & 15) & 0x7fffffff) % 1e6).padStart(6, "0")
}

/** Scans the picture and types the code, up to where the recovery codes are. */
async function scan(page: Page, button: string) {
  await title(page, "Scan this with your phone")
  await expect(page.getByRole("img", { name: "Code to scan with your authenticator app" })).toBeVisible()
  const secret = ((await page.getByText(/^([A-Z2-7]{4} ){7}[A-Z2-7]{4}$/).textContent()) ?? "").replaceAll(" ", "")
  await field(page, "6-digit code the app shows").fill(await code(secret, -1))
  await press(page, button)
  await title(page, "Save your recovery codes")
  const codes = await page.getByRole("list", { name: "Recovery codes" }).getByRole("listitem").allTextContents()
  expect(new Set(codes).size).toBe(10)
  return { secret, codes }
}

async function saved(page: Page) {
  await expect(page.getByRole("button", { name: "Done" })).toBeDisabled()
  await page.getByRole("checkbox", { name: "I saved these somewhere safe" }).click()
  await press(page, "Done")
}

async function turnOn(page: Page) {
  await follow(page, "Turn on two-step sign-in")
  await field(page, "Your password").fill(owner.password)
  await press(page, "Continue")
  const made = await scan(page, "Turn on")
  await saved(page)
  await title(page, "Your account")
  return made
}

async function signOut(page: Page) {
  await page.request.delete(new URL("/api/session", page.url()).href, { headers: { Origin: new URL(page.url()).origin } })
  await page.goto("about:blank")
}

/** Someone new, with a browser of their own. */
async function join(page: Page, browser: Browser, url: string, name: string, role: string) {
  await page.goto(`${url}/settings/staff/new`)
  await field(page, "Name").fill(name)
  await page.getByRole("radio", { name: role, exact: true }).click()
  const some = page.getByRole("checkbox", { name: business })
  if ((await some.count()) > 0 && !(await some.isChecked())) await some.click()
  await field(page, "Your password").fill(owner.password)
  await press(page, "Make link")
  const link = (await page.getByText(/\/join#join_/).textContent()) ?? ""
  const theirs = await (await browser.newContext(test.info().project.use)).newPage()
  await theirs.goto(url + new URL(link).pathname + new URL(link).hash)
  await field(theirs, "Email").fill(`${name.split(" ")[0]!.toLowerCase()}@example.com`)
  await field(theirs, "Password").fill(password)
  await press(theirs, "Create account")
  await expect(theirs).not.toHaveURL(/join/)
  return theirs
}

test.beforeEach(({ signedUp }) => void signedUp)

test("asks for a code from an app after the password", async ({ page, server }) => {
  await enter(page, server.url)
  await inside(page)
  await page.goto(`${server.url}/account`)
  await expect(page.getByText("Off. Also ask for a code from your phone")).toBeVisible()
  await expect(page.getByText(/Passkeys need your server’s own web address/)).toBeVisible()
  await look(page, "account")
  await follow(page, "Turn on two-step sign-in")
  await look(page, "two-step-password")
  await field(page, "Your password").fill("not this one at all")
  await press(page, "Continue")
  await wrong(page, "password")
  await field(page, "Your password").fill(owner.password)
  await press(page, "Continue")
  await title(page, "Scan this with your phone")
  await field(page, "6-digit code the app shows").fill("000000")
  await press(page, "Turn on")
  await wrong(page, "")
  await look(page, "two-step-scan")
  const { secret, codes } = await scan(page, "Turn on")
  await look(page, "two-step-codes")
  const file = page.waitForEvent("download")
  if (test.info().project.use.browserName !== "webkit") {
    await press(page, "Download")
    const text = readFileSync(await (await file).path(), "utf8")
    for (const c of codes) expect(text).toContain(c)
  } else file.catch(() => undefined)
  await saved(page)
  await expect(page.getByText("On · 10 recovery codes left")).toBeVisible()
  await look(page, "account-on")

  await signOut(page)
  await enter(page, server.url)
  await title(page, "Enter your code")
  await field(page, "6-digit code").fill("000000")
  await press(page, "Sign in")
  await wrong(page, "")
  await look(page, "sign-in-code")
  await field(page, "6-digit code").fill(await code(secret, 0))
  await press(page, "Sign in")
  await inside(page)
  await expect(page.getByText("You used a recovery code")).toHaveCount(0)
})

test("signs in with a recovery code, and moves to another phone", async ({ page, server }) => {
  await enter(page, server.url)
  await inside(page)
  await page.goto(`${server.url}/account`)
  const { codes } = await turnOn(page)
  await signOut(page)
  await enter(page, server.url)
  await press(page, "Lost your phone? Use a recovery code")
  await title(page, "Use a recovery code")
  await look(page, "sign-in-recovery")
  await field(page, "Recovery code").fill(codes[0]!.toLowerCase().replace("-", " "))
  await press(page, "Sign in")
  await expect(page.getByText("You used a recovery code. 9 are left.")).toBeVisible()
  await look(page, "used-recovery")
  await follow(page, "Set up on another phone")

  await title(page, "Move to another app")
  await field(page, "Your password").fill(owner.password)
  await field(page, "Code from the app").fill(codes[0]!)
  await press(page, "Continue")
  await wrong(page, "") // each works once
  await look(page, "two-step-move")
  await field(page, "Code from the app").fill(codes[1]!)
  await press(page, "Continue")
  const moved = await scan(page, "Use this app")
  await saved(page)
  await expect(page.getByText("On · 10 recovery codes left")).toBeVisible()
  await follow(page, "Payments")
  await inside(page)
  await expect(page.getByText("You used a recovery code")).toHaveCount(0)

  await page.goto(`${server.url}/account`)
  await follow(page, "Manage two-step sign-in")
  await look(page, "two-step-manage")
  await follow(page, "Turn off two-step sign-in")
  await field(page, "Your password").fill(owner.password)
  await field(page, "Code from the app").fill(await code(moved.secret, 0))
  await look(page, "two-step-off")
  await press(page, "Turn off")
  await expect(page.getByText("Two-step sign-in is off.")).toBeVisible()
  await expect(page.getByText("Off. Also ask for a code from your phone")).toBeVisible()
})

test("asks for a code before a change, and with a link for a new password", async ({ page, server }) => {
  await enter(page, server.url)
  await inside(page)
  await page.goto(`${server.url}/account`)
  const { secret, codes } = await turnOn(page)
  await follow(page, "Edit email")
  await field(page, "New email").fill("wambui@example.com")
  await field(page, "Current password").fill(owner.password)
  await press(page, "Save")
  await wrong(page, "Enter the code from your authenticator app.")
  await field(page, "Code from the app").fill(await code(secret, 0))
  await press(page, "Save")
  await expect(page.getByText("wambui@example.com")).toBeVisible()

  await page.goto(`${server.url}/settings/staff/new`)
  await field(page, "Name").fill("Faith Njoroge")
  await expect(field(page, "Code from the app")).toBeVisible()
  await look(page, "invite-with-code")

  // One made on the server also turns two-step sign-in off, for an owner who lost everything.
  await signOut(page)
  await page.goto(server.link("reset-owner"))
  await title(page, "Set a new password")
  await expect(field(page, "Code from the app")).toHaveCount(0)
  await field(page, "New password").fill(password)
  await press(page, "Save and sign in")
  await inside(page)
  await page.goto(`${server.url}/account`)
  await expect(page.getByText("Off. Also ask for a code from your phone")).toBeVisible()
  expect(codes).toHaveLength(10)
})

test("an owner asks for more than a password, and resets it for someone", async ({ page, server, browser }) => {
  test.slow() // three people
  await enter(page, server.url)
  await inside(page)
  const brian = await join(page, browser, server.url, "Brian Otieno", "Manager")
  const faith = await join(page, browser, server.url, "Faith Njoroge", "Viewer")
  await inside(brian)

  await page.goto(`${server.url}/settings/staff`)
  await follow(page, "Turn on asking for more than a password")
  await expect(page.getByText(/for yourself first/)).toBeVisible()
  await look(page, "rule-first")
  await follow(page, "Go to your account")
  const { codes } = await turnOn(page)
  await page.goto(`${server.url}/settings/staff/rule`)
  await expect(page.getByRole("list", { name: "Not set up yet" }).getByRole("listitem")).toHaveText(/Brian Otieno/)
  await look(page, "rule-on")
  await field(page, "Your password").fill(owner.password)
  await field(page, "Code from the app").fill(codes[0]!)
  await press(page, "Turn on")
  await expect(page.getByText("Owners and managers now need more than a password.")).toBeVisible()
  await expect(page.getByText(/Brian has not set it up yet/)).toBeVisible()
  await look(page, "staff-rule")

  // Brian sees nothing else until it is done.
  await brian.reload()
  await title(brian, "One more thing")
  await look(brian, "must-set-up")
  await brian.goto(`${server.url}/account`)
  await title(brian, "One more thing")
  await follow(brian, "Use an authenticator app")
  await field(brian, "Your password").fill(password)
  await press(brian, "Continue")
  await scan(brian, "Turn on")
  // The codes stay, also when the page looks again who this is.
  await brian.evaluate(() => window.dispatchEvent(new Event("visibilitychange")))
  await look(brian, "must-codes")
  await saved(brian)
  await title(brian, "Your account")
  await brian.goto(server.url)
  await inside(brian)
  await faith.reload()
  await expect(faith.getByRole("heading", { name: "One more thing" })).toHaveCount(0)

  await page.goto(`${server.url}/settings/staff`)
  await page.getByRole("link", { name: /Brian Otieno/ }).click()
  await expect(page.getByText("Two-step on", { exact: true })).toBeVisible()
  await look(page, "person-second")
  await follow(page, "Reset how they sign in")
  await look(page, "person-reset-second")
  await field(page, "Your password").fill(owner.password)
  await field(page, "Code from the app").fill(codes[1]!)
  await press(page, "Reset")
  await expect(page.getByText("Brian can sign in with a password alone.")).toBeVisible()
  await expect(page.getByText(/Brian has not set it up yet/)).toBeVisible()
  await brian.reload()
  await title(brian, "Sign in to PesaCast")

  await follow(page, "Turn off asking for more than a password")
  await look(page, "rule-off")
  await field(page, "Your password").fill(owner.password)
  await field(page, "Code from the app").fill(codes[2]!)
  await press(page, "Turn off")
  await expect(page.getByText("A password is enough again.")).toBeVisible()

  await page.goto(`${server.url}/settings/activity`)
  for (const said of ["Turned on two-step sign-in", "Made owners and managers use more than a password", "Reset how Brian Otieno signs in", "Used a recovery code"]) await expect(page.getByText(said, { exact: true }).first()).toBeVisible()
  await look(page, "activity-second")
})

test("an owner decides how long sign-ins last", async ({ page, server }) => {
  await enter(page, server.url)
  await inside(page)
  await page.goto(`${server.url}/settings/staff`)
  await expect(page.getByText("90 days. On shared devices, 12 hours")).toBeVisible()
  await follow(page, "Change how long sign-ins last")
  await title(page, "How long sign-ins last")
  await page.getByRole("combobox", { name: "On people’s own devices" }).click()
  await page.getByRole("option", { name: "7 days" }).click()
  await page.getByRole("combobox", { name: "On shared devices" }).click()
  await page.getByRole("option", { name: "1 hour" }).click()
  await look(page, "how-long")
  await field(page, "Your password").fill(owner.password)
  await press(page, "Save")
  await expect(page.getByText("7 days. On shared devices, 1 hour")).toBeVisible()
  await look(page, "staff-how-long")
  await page.goto(`${server.url}/settings/activity`)
  await expect(page.getByText("Made sign-ins last 7 days, or 1 hour on shared devices")).toBeVisible()
  await signOut(page)
  await page.goto(server.url)
  await expect(page.getByText("Signs you out after 1 hour")).toBeVisible()
})

// Only Chromium has a made-up fingerprint reader for tests.
test.describe("passkeys", () => {
  test.skip(({ browserName }) => browserName !== "chromium")
  // They need https, and the test's own certificate is one that no browser knows.
  test.use({ ignoreHTTPSErrors: true })

  async function reader(page: Page) {
    const cdp = await page.context().newCDPSession(page)
    await cdp.send("WebAuthn.enable")
    const { authenticatorId } = await cdp.send("WebAuthn.addVirtualAuthenticator", {
      options: { protocol: "ctap2", transport: "internal", hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true },
    })
    return { finger: (right: boolean) => cdp.send("WebAuthn.setUserVerified", { authenticatorId, isUserVerified: right }) }
  }

  test("adds one, signs in with it, and confirms with it", async ({ page, server, browser }) => {
    test.setTimeout(40_000)
    const front = await withHttps(server.direct)
    const url = front.url.replace("127.0.0.1", "localhost")
    try {
      const { finger } = await reader(page)
      await enter(page, url)
      await inside(page)
      await page.goto(`${url}/settings/address`)
      await field(page, "Address").fill(url)
      await field(page, "Current password").fill(owner.password)
      await press(page, "Save")
      await expect(page.getByText("Address saved.")).toBeVisible()

      await page.goto(`${url}/account`)
      await expect(page.getByText("No passkeys yet")).toBeVisible()
      await follow(page, "Add a passkey")
      await field(page, "Your password").fill(owner.password)
      await look(page, "passkey-add")
      await press(page, "Continue")
      await expect(page.getByText("Passkey added.")).toBeVisible()
      await expect(page.getByRole("list", { name: "Passkeys" }).getByRole("listitem")).toHaveText(/Added today · Not used yet/)
      await look(page, "account-passkey")

      await signOut(page)
      await page.goto(url)
      await title(page, "Sign in to PesaCast")
      await look(page, "sign-in-passkey")
      await finger(false)
      await press(page, "Sign in with a passkey")
      await expect(page.getByRole("alert").filter({ hasText: "No passkey was used. Try again." })).toBeVisible()
      await finger(true)
      await press(page, "Sign in with a passkey")
      await inside(page)

      // In place of the password. What is missing in the form is asked for after it.
      await page.goto(`${url}/settings/staff/new`)
      await look(page, "invite-with-passkey")
      await press(page, "Confirm with a passkey")
      await expect(page.getByText("Confirmed with your passkey.")).toBeVisible()
      await expect(field(page, "Your password")).toHaveCount(0)
      await field(page, "Name").fill("Brian Otieno")
      await page.getByRole("radio", { name: "Manager", exact: true }).click()
      const some = page.getByRole("checkbox", { name: business })
      if (!(await some.isChecked())) await some.click()
      await press(page, "Make link")
      await title(page, "Send this link to Brian")

      await page.goto(`${url}/settings/staff/rule`)
      await press(page, "Confirm with a passkey")
      await expect(page.getByText("Owners and managers now need more than a password.")).toBeVisible()

      // The password alone is then not enough, here or in a browser without the passkey.
      await signOut(page)
      await enter(page, url)
      await title(page, "Now use your passkey")
      await look(page, "passkey-needed")
      await press(page, "Use your passkey")
      await inside(page)
      const other = await (await browser.newContext(test.info().project.use)).newPage()
      await enter(other, server.url)
      await expect(other.getByText(`Your passkey works only at ${url}. Open PesaCast there.`)).toBeVisible()

      await page.goto(`${url}/settings/address`)
      await expect(page.getByText(/Passkeys work only at the old address/)).toBeVisible()
      await page.goto(`${url}/account`)
      await page.getByRole("link", { name: /^Remove the passkey from/ }).click()
      await title(page, "Remove this passkey?")
      await look(page, "passkey-remove")
      await press(page, "Confirm with a passkey")
      await expect(page.getByRole("alert").filter({ hasText: "Add the other one first." })).toBeVisible()
    } finally {
      front.close()
    }
  })
})
