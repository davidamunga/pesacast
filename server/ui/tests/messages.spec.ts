import type { Page } from "@playwright/test"
import { createServer } from "node:http"
import { createServer as createSocketServer, type AddressInfo, type Socket } from "node:net"
import { business, enter, expect, look, owner, test as base } from "./server"

type Inbox = { port: number; got: string[] }
type Gateway = { url: string; status: number; got: { body: Record<string, string>; auth?: string }[] }

const test = base.extend<{ inbox: Inbox; gateway: Gateway }>({
  /** An email server on this computer, without encryption. The Go tests cover the rest. */
  // eslint-disable-next-line no-empty-pattern -- Playwright reads the pattern
  inbox: async ({}, use) => {
    const inbox: Inbox = { port: 0, got: [] }
    const open = new Set<Socket>()
    const server = createSocketServer((socket) => {
      open.add(socket)
      let rest = ""
      let mail: string | undefined
      socket.on("error", () => {})
      socket.write("220 hello\r\n")
      socket.on("data", (chunk) => {
        rest += chunk.toString()
        for (let end = rest.indexOf("\r\n"); end >= 0; end = rest.indexOf("\r\n")) {
          const line = rest.slice(0, end)
          rest = rest.slice(end + 2)
          if (mail !== undefined) {
            if (line === ".") {
              inbox.got.push(mail)
              mail = undefined
              socket.write("250 taken\r\n")
            } else mail += line + "\n"
          } else if (line === "DATA") {
            mail = ""
            socket.write("354 go\r\n")
          } else if (line === "QUIT") socket.end("221 bye\r\n")
          else socket.write("250 ok\r\n")
        }
      })
    })
    await new Promise<void>((ready) => server.listen(0, "127.0.0.1", ready))
    inbox.port = (server.address() as AddressInfo).port
    await use(inbox)
    open.forEach((s) => s.destroy())
    server.close()
  },
  /** An SMS provider. */
  // eslint-disable-next-line no-empty-pattern -- Playwright reads the pattern
  gateway: async ({}, use) => {
    const gateway: Gateway = { url: "", status: 200, got: [] }
    const server = createServer((request, answer) => {
      let body = ""
      request.on("data", (chunk: Buffer) => (body += chunk.toString()))
      request.on("end", () => {
        gateway.got.push({ body: JSON.parse(body) as Record<string, string>, auth: request.headers.authorization })
        answer.writeHead(gateway.status).end()
      })
    })
    await new Promise<void>((ready) => server.listen(0, "127.0.0.1", ready))
    gateway.url = `http://127.0.0.1:${(server.address() as AddressInfo).port}/send`
    await use(gateway)
    server.closeAllConnections()
    server.close()
  },
})

const title = (page: Page, name: string) => expect(page.getByRole("heading", { level: 1, name, exact: true })).toBeVisible()
const press = (page: Page, name: string) => page.getByRole("button", { name, exact: true }).click()
const follow = (page: Page, name: string) => page.getByRole("main").getByRole("link", { name, exact: true }).click()
const field = (page: Page, name: string) => page.getByLabel(name, { exact: true })
const wrong = (page: Page, text: string) => expect(page.locator("[data-slot=field-error]").filter({ hasText: text })).toBeVisible()
const pick = async (page: Page, name: string, item: string) => {
  await page.getByRole("combobox", { name, exact: true }).click()
  await page.getByRole("option", { name: item, exact: true }).click()
}
const settings = async (page: Page, url: string) => {
  await enter(page, url)
  await page.getByRole("navigation", { name: "Menu" }).getByRole("link", { name: "Settings" }).click()
  await title(page, "Settings")
}

test.beforeEach(({ signedUp }) => void signedUp)

test("sets up email, and invites someone with it", async ({ page, server, inbox }) => {
  await settings(page, server.url)
  await expect(page.getByText("Not set up. Can send staff invites")).toBeVisible()
  await follow(page, "Set up email")
  await title(page, "Set up email")
  await expect(field(page, "Mail server")).toBeFocused()
  await expect(field(page, "Send a test to")).toHaveValue(owner.email)
  await look(page, "email-set-up")

  // Our own email server has no encryption, so no password goes to it. The answer here is made up.
  await page.route("**/api/settings/email", (route) => route.fulfill({ json: { ok: false, problem: "sign_in", status: 535 } }), { times: 1 })
  await field(page, "Mail server").fill("127.0.0.1")
  await field(page, "Username").fill("pay@example.co.ke")
  await field(page, "Password").fill("not-the-one")
  await field(page, "Name people see").fill("Baraka Hardware")
  await field(page, "Send from").fill("pay@example.co.ke")
  await field(page, "Your PesaCast password").fill(owner.password)
  await press(page, "Send a test and save")
  await expect(page.getByText("The test failed, so nothing was saved.")).toBeVisible()
  await wrong(page, "Your provider refused the username or password (code 535)")
  await expect(field(page, "Password")).toBeFocused()
  await look(page, "email-failed")

  await pick(page, "Port", "Other")
  await field(page, "Port number").fill(String(inbox.port))
  await pick(page, "Encryption", "None, on your own network")
  await expect(field(page, "Password")).toHaveCount(0)
  await look(page, "email-other-port")
  await press(page, "Send a test and save")
  await title(page, "Email")
  await expect(page.getByText(`Test sent to ${owner.email}.`)).toBeVisible()
  expect(inbox.got[0]).toContain("This is a test from PesaCast.")
  await look(page, "email-on")
  await press(page, "Send a test")
  await expect.poll(() => inbox.got.length).toBe(2)
  await expect(page.getByRole("term").filter({ hasText: "Sent today" }).locator("xpath=following-sibling::dd")).toHaveText("2")

  // Without its own address, the server cannot put a link in an email.
  await follow(page, "Invite")
  await title(page, "Invite someone")
  await expect(field(page, "Email (optional)")).toHaveCount(0)
  await page.goto(`${server.url}/settings/address`)
  await field(page, "Address").fill("https://pay.example.co.ke")
  await field(page, "Current password").fill(owner.password)
  await press(page, "Save")
  await title(page, "Settings")
  await expect(page.getByText("From pay@example.co.ke")).toBeVisible()
  await page.goto(`${server.url}/settings/staff/new`)
  await field(page, "Name").fill("Faith Njoroge")
  await expect(page.getByRole("button", { name: "Make link" })).toBeVisible()
  await field(page, "Email (optional)").fill("faith@example.com")
  await field(page, "Your password").fill(owner.password)
  await look(page, "invite-email")
  await press(page, "Send invite")
  await title(page, "Faith’s invite")
  await expect(page.getByText("Invite sent to faith@example.com.")).toBeVisible()
  const link = (await page.getByText(/\/join#join_/).textContent())!
  expect(inbox.got[2]!.replace(/=\n/g, "").replace(/=3D/g, "=")).toContain(link)
  await look(page, "invite-emailed")

  await page.goto(`${server.url}/settings/email`)
  await follow(page, "Turn off")
  await title(page, "Turn off email?")
  await press(page, "Turn off email")
  await title(page, "Settings")
  await expect(page.getByText("Email is off.")).toBeVisible()
  await expect(page.getByText("Not set up. Can send staff invites")).toBeVisible()
})

test("gives the link when the email does not go out", async ({ page, server }) => {
  const email = { host: "smtp.example.com", port: 587, security: "starttls", username: "x", from_name: "", from: "pay@example.co.ke", tested_at: "2026-12-28T03:00:00+03:00", paused: false, sent_today: 0 }
  await page.route("**/api/settings/messages", (route) => route.fulfill({ json: { email, senders: [], private_allowed: false } }))
  await page.route("**/api/settings", (route) => route.fulfill({ json: { version: "1.0.0", database: "sqlite", address: "https://pay.example.co.ke", address_fixed: true, backups: [], updates: { automatic: true, newer: false, failed: false }, sign_ins: { days: 30, shared_hours: 12 }, passkeys: 0 } }))
  await page.route("**/api/invites", (route) => route.fulfill({ json: { address: "https://pay.example.co.ke", path: "/join#join_x", ends_at: new Date(Date.now() + 86_400_000).toISOString(), emailed: { ok: false, problem: "unreachable" } } }))
  await enter(page, server.url)
  await expect(page.getByRole("navigation", { name: "Menu" })).toBeVisible()
  await page.goto(`${server.url}/settings/staff/new`)
  await field(page, "Name").fill("Faith Njoroge")
  await field(page, "Email (optional)").fill("faith@example.com")
  await field(page, "Your password").fill(owner.password)
  await press(page, "Send invite")
  await title(page, "Send this link to Faith")
  await expect(page.getByText("The email was not sent.")).toBeVisible()
  await look(page, "invite-not-emailed")
})

test("sets up SMS, with a limit and a sender name", async ({ page, server, gateway }) => {
  await settings(page, server.url)
  await follow(page, "Set up SMS")
  await title(page, "Set up SMS")
  await look(page, "sms-set-up")
  gateway.status = 401
  await field(page, "Address").fill(gateway.url)
  await field(page, "Key").fill("made-up-key")
  await field(page, "Sender name").fill("BARAKA")
  await field(page, "Send a test to").fill("0712 345 678")
  await field(page, "Your PesaCast password").fill(owner.password)
  await press(page, "Send a test and save")
  await wrong(page, "Your provider refused this key (code 401)")
  await page.getByRole("button", { name: /^See what your server sent/ }).click()
  await expect(page.getByText("Authorization: Bearer [hidden]")).toBeVisible()
  await look(page, "sms-failed")

  // A mistake in a part that is closed opens it.
  await page.getByRole("button", { name: /^More options/ }).click()
  await field(page, "Most messages in a day").fill("0")
  await page.getByRole("button", { name: /^More options/ }).click()
  await press(page, "Send a test and save")
  await wrong(page, "Enter how many, from 1 to 100,000.")
  await expect(field(page, "Most messages in a day")).toBeFocused()
  await field(page, "Most messages in a day").fill("3")
  await page.getByRole("radio", { name: "A value in its answer" }).click()
  await page.getByRole("radio", { name: "In the message itself" }).click()
  await look(page, "sms-more")
  await page.getByRole("radio", { name: "Any success code" }).click()
  await press(page, "Send a test and save")
  await wrong(page, "Put {key} where the key goes.")
  await field(page, "What to send").fill('{"apikey": "{key}", "phone": "{to}", "message": "{text}", "sender": "{sender}"}')
  await pick(page, "How it writes numbers", "0712345678")
  gateway.status = 200
  await press(page, "Send a test and save")
  await title(page, "SMS")
  await expect(page.getByText("Your provider accepted the test to 0712 345 678.")).toBeVisible()
  expect(gateway.got.at(-1)!.body).toEqual({ apikey: "made-up-key", phone: "0712345678", message: "This is a test from PesaCast.", sender: "BARAKA" })
  await look(page, "sms-on")

  await follow(page, `Change the sender name of ${business}`)
  await field(page, "Sender name").fill("HARDWARE")
  await press(page, "Save")
  await expect(page.getByText("HARDWARE", { exact: true })).toBeVisible()

  // Only the key that is kept is not shown.
  await follow(page, "Change provider or details")
  await title(page, "Change SMS")
  await expect(page.getByText("Saved", { exact: true })).toBeVisible()
  await expect(field(page, "What to send")).toHaveValue(/apikey/)
  await look(page, "sms-change")
  await field(page, "Send a test to").fill("0712345678")
  await field(page, "Your PesaCast password").fill(owner.password)
  await press(page, "Send a test and save")
  await title(page, "SMS")
  expect(gateway.got.at(-1)!.body.apikey).toBe("made-up-key")

  await follow(page, "Send a test")
  await title(page, "Send a test SMS")
  await field(page, "Send a test to").fill("0712345678")
  await look(page, "sms-test")
  await press(page, "Send")
  await title(page, "SMS")
  expect(gateway.got.at(-1)!.body.sender).toBe("HARDWARE")
  await expect(page.getByText("Today’s limit of 3 is reached.")).toBeVisible()
  await look(page, "sms-limit-reached")
  await follow(page, "Send a test")
  await field(page, "Send a test to").fill("0712345678")
  await press(page, "Send")
  await expect(page.getByRole("alert").filter({ hasText: "As many SMS as you allow went out today." })).toBeVisible()
  await follow(page, "Cancel")
  await follow(page, "Change the daily limit")
  await field(page, "Most messages in a day").fill("100")
  await press(page, "Save")
  await expect(page.getByText("3, with a limit of 100")).toBeVisible()
  await expect(page.getByText("Today’s limit")).toHaveCount(0)

  await follow(page, "Turn off")
  await press(page, "Turn off SMS")
  await expect(page.getByText("SMS is off.")).toBeVisible()
})
