import type { Page } from "@playwright/test"
import { expect, look, owner, test } from "./server"

const field = (page: Page, name: string) => page.getByLabel(name, { exact: true })
const press = (page: Page, name: string) => page.getByRole("button", { name, exact: true }).click()
const problem = (page: Page, text: RegExp) => expect(page.locator("[data-slot=field-error]").filter({ hasText: text })).toBeVisible()
const title = (page: Page, name: string) => expect(page.getByRole("heading", { level: 1, name })).toBeVisible()

async function signIn(page: Page, { email, password } = owner) {
  await field(page, "Email").fill(email)
  await field(page, "Password").fill(password)
  await press(page, "Sign in")
}

test("sets up from the printed link, signs out and signs in", async ({ page, server }) => {
  await page.goto(server.link("setup-link"))
  await title(page, "Welcome to PesaCast")
  await expect(field(page, "Name")).toBeFocused()
  await look(page, "setup-account")

  await press(page, "Create account")
  await problem(page, /Enter your name/)
  await field(page, "Name").fill(owner.name)
  await field(page, "Email").fill("njeri")
  await field(page, "Password").fill("password1234")
  await press(page, "Create account")
  await problem(page, /Enter an email address/)
  await field(page, "Email").fill(owner.email)
  await press(page, "Create account") // the server knows that password is too easy
  await expect(field(page, "Password")).toHaveAttribute("aria-invalid", "true")
  await expect(field(page, "Password")).toBeFocused()
  await look(page, "setup-weak-password")

  await field(page, "Password").fill(owner.password)
  await press(page, "Show password")
  await expect(field(page, "Password")).toHaveAttribute("type", "text")
  await press(page, "Create account")

  await title(page, "Name your business")
  await expect(page).toHaveURL(`${server.url}/setup/business`) // without the code
  await look(page, "setup-business")
  await field(page, "Business name").fill("Baraka Hardware")
  await field(page, "Business name").press("Enter")

  await title(page, "Connect a number")
  await expect(page.getByText("Baraka Hardware", { exact: true })).toBeVisible()
  await look(page, "home")
  await page.reload()
  await title(page, "Connect a number")

  await page.getByRole("link", { name: "Your account" }).click()
  await press(page, "Sign out this device")
  await title(page, "Sign in to PesaCast")
  await signIn(page)
  await title(page, "Connect a number")
})

test("asks for the setup code without a link", async ({ page, server }) => {
  await page.goto(server.url)
  await title(page, "Confirm it’s your server")
  await look(page, "setup-code")
  await field(page, "Setup code").fill("not-the-code")
  await press(page, "Continue")
  await expect(page.getByRole("alert")).toContainText(/\w/)
  await field(page, "Setup code").fill(server.link("setup-link")) // the whole link is fine
  await press(page, "Continue")
  await title(page, "Welcome to PesaCast")
})

test("says when a setup link has ended", async ({ page, server }) => {
  const old = server.link("setup-link")
  server.link("setup-link")
  await page.goto(old)
  await title(page, "Confirm it’s your server")
  await expect(page.getByText("That link has expired.")).toBeVisible()
})

test("refuses a wrong password, then slows down", async ({ page, server, signedUp }) => {
  await page.goto(server.url)
  await title(page, "Sign in to PesaCast")
  await expect(page).toHaveURL(`${server.url}/sign-in`)
  await look(page, "sign-in")
  await signIn(page, { ...signedUp, password: "wrong-password-1" })
  await expect(page.getByRole("alert")).toContainText(/\w/)
  await expect(field(page, "Password")).toBeFocused()
  await look(page, "sign-in-wrong")
  for (let i = 2; i < 20 && !(await page.getByText("Too many tries.").isVisible()); i++) {
    const answer = page.waitForResponse("**/api/session")
    await signIn(page, { ...signedUp, password: `wrong-password-${i}` })
    await answer
    await expect(page.getByRole("button", { name: "Sign in", exact: true })).not.toHaveAttribute("data-pending")
  }
  await expect(page.getByRole("alert")).toHaveText(/^Too many tries\. Try again in \d+ (seconds?|minutes)\.$/)
})

test("sets a new password with a link that works once", async ({ page, server, signedUp }) => {
  await page.goto(server.url)
  await page.getByRole("link", { name: "Can’t sign in?" }).click()
  await title(page, "Can’t sign in?")
  await look(page, "cant-sign-in")
  await page.getByRole("link", { name: "Back to sign in" }).click()
  await title(page, "Sign in to PesaCast")

  const link = server.link("reset-owner")
  await page.goto(link)
  await title(page, "Set a new password")
  await expect(page.getByText(`For ${signedUp.email}`)).toBeVisible()
  await look(page, "reset")
  await field(page, "New password").fill("another-long-secret-77")
  await press(page, "Save and sign in")
  await title(page, "Connect a number")
  await expect(page).toHaveURL(/\/b\/biz_\w+$/)

  await page.goto(link)
  await title(page, "This link has expired")
  await look(page, "reset-expired")
})

test("needs HTTPS", async ({ page, server, browserName }) => {
  test.skip(browserName === "webkit", "it cannot be told that a made-up name is this computer")
  await page.goto(server.direct.replace("127.0.0.1", "pesacast.example"))
  await title(page, "PesaCast needs HTTPS")
  await expect(page.getByRole("textbox")).toHaveCount(0)
  await look(page, "needs-https")
})

test("says when the server is away, and a second press sends nothing", async ({ page, server, signedUp }) => {
  await page.goto(server.url)
  let sent = 0
  let answer = () => {}
  const pressed = new Promise<void>((done) => (answer = done))
  await page.route("**/api/session", async (route) => {
    if (route.request().method() === "POST") {
      sent++
      await pressed
    }
    await route.continue()
  })
  await signIn(page, { ...signedUp, password: "wrong-password-1" })
  await page.getByRole("button", { name: "Sign in", exact: true }).click({ force: true })
  await field(page, "Password").press("Enter")
  answer()
  await expect(page.getByRole("alert")).toContainText(/\w/)
  expect(sent).toBe(1)
  await page.unroute("**/api/session")

  server.stop()
  await signIn(page, signedUp)
  await expect(page.getByRole("alert")).toContainText("Can’t reach your server.")
  await look(page, "away")
})

test("shows a page that does not exist", async ({ page, server }) => {
  await page.goto(`${server.url}/nothing-here`)
  await title(page, "This page does not exist")
  await look(page, "not-found")
})
