import type { Page } from "@playwright/test"
import { field, follow, pick, press, test, title, wrong, type Gateway, type Inbox } from "./providers"
import { enter, expect, look, owner } from "./server"

/** Connects the providers, and opens the page about alerts. */
async function begin(page: Page, url: string, { inbox, gateway }: { inbox?: Inbox; gateway?: Gateway }) {
  await enter(page, url)
  await expect(page.getByRole("navigation", { name: "Menu" })).toBeVisible()
  if (inbox) {
    const made = await page.request.post(`${url}/api/settings/email`, {
      data: { host: "127.0.0.1", port: inbox.port, security: "none", username: "", password: "", from_name: "Baraka", from: "pay@example.co.ke", to: owner.email, current: owner.password },
    })
    expect(await made.json()).toMatchObject({ ok: true })
  }
  if (gateway) {
    const made = await page.request.post(`${url}/api/settings/sms`, {
      data: {
        url: gateway.url, sign_in: "key", key: "made-up-key", username: "", password: "", key_in: "header", header: "Authorization", header_value: "Bearer {key}", format: "json",
        body: '{"phone": "{to}", "message": "{text}"}', sender: "BARAKA", success_field: "", success_is: "", numbers: "plain", daily_limit: 50, to: "0712 345 678", current: owner.password,
      },
    })
    expect(await made.json()).toMatchObject({ ok: true })
  }
  await page.getByRole("navigation", { name: "Menu" }).getByRole("link", { name: "Alerts" }).click()
  await title(page, "Alerts")
}

const start = (page: Page, name: string) => page.getByRole("main").getByRole("link", { name }).click()
const words = (page: Page, text: string) => expect(page.getByText(text, { exact: true })).toBeVisible()

test.beforeEach(({ signedUp }) => void signedUp)

test("asks for email or SMS before anything else", async ({ page, server }) => {
  await begin(page, server.url, {})
  await expect(page.getByRole("heading", { name: "First, connect email or SMS" })).toBeVisible()
  await look(page, "alerts-empty")
  await follow(page, "Set up email")
  await title(page, "Set up email")
})

test("makes an alert, tests it and sends a payment", async ({ page, server, inbox, gateway }) => {
  const till = server.addNumber("Shop till")
  await till.send({ ref: "TLA1000000", amount: 12_500, from: "OTIENO TRADERS", account: "till", at: new Date(Date.now() - 2 * 86_400_000) }, { ref: "TLA1000001", amount: 300, from: "FAITH CHEBET", account: "till", at: new Date(Date.now() - 86_400_000) })
  await begin(page, server.url, { inbox, gateway })
  await words(page, "SMS and email work. What do you want to know about?")
  await look(page, "alerts-first")
  await start(page, "Large payment")
  await title(page, "New alert")
  await words(page, "1 payment in the last 30 days")
  await words(page, "When KES 10,000 or more comes in, SMS someone new.")
  await press(page, "Show them")
  await expect(page.getByRole("list", { name: "The newest of them" }).getByText(/otieno traders/i)).toBeVisible()
  await look(page, "alert-new")

  await press(page, "Save and turn on")
  await wrong(page, "Enter who this is.")
  await expect(field(page, "Their name")).toBeFocused()
  await field(page, "Their name").fill("Amina")
  await field(page, "Phone number").fill("12")
  await wrong(page, "Enter a mobile number, like 0712 345 678.")
  await field(page, "Phone number").fill("0712 000 111")
  await field(page, "Lowest amount").fill("10k")
  await wrong(page, "Enter an amount, like 10,000.")
  await look(page, "alert-wrong")
  await field(page, "Lowest amount").fill("5,000")

  // A blank goes where the cursor is.
  await press(page, "Change the text of message 1")
  const message = field(page, "Message")
  await message.fill("Got  today")
  for (let i = 0; i < " today".length; i++) await message.press("ArrowLeft")
  await press(page, "Add amount to message 1")
  await expect(message).toHaveValue("Got [amount] today")
  await expect(message).toBeFocused()
  await message.fill("Got [sum]")
  await wrong(page, "[sum] can’t be filled in.")
  await message.fill("KES [amount] from [name]")
  await look(page, "alert-text")

  await press(page, "Add another message")
  await expect(field(page, "Email address")).toHaveValue(owner.email)
  await press(page, "Save and turn on")
  await title(page, "Send payment details to 2 new people?")
  await look(page, "alert-confirm")
  await field(page, "Your password").fill("not-the-one")
  await press(page, "Save and turn on")
  await wrong(page, "This is not your current password.")

  // Going back keeps what was written.
  await press(page, "New alert")
  await expect(field(page, "Their name").first()).toHaveValue("Amina")
  await press(page, "Save and turn on")
  await field(page, "Your password").fill(owner.password)
  await press(page, "Save and turn on")
  await title(page, "Large payment")
  await words(page, `Saved and on. The next payment that fits sends an SMS to Amina and an email to ${owner.name}.`)
  await look(page, "alert-saved")
  await press(page, "Send a test to Amina")
  await words(page, "Test sent to Amina")
  expect(gateway.got.at(-1)!.body.message).toContain("TEST. This is not a real payment.")

  await till.send({ ref: "TLA1000002", amount: 7_000, from: "HALIMA YUSUF", account: "till" }, { ref: "TLA1000003", amount: 40, from: "BRIAN MUTUA", account: "till" })
  await expect(page.getByText("SMS to Amina sent", { exact: true })).toBeVisible()
  await words(page, `Email to ${owner.name} sent`)
  expect(gateway.got.at(-1)!.body).toMatchObject({ phone: "254712000111" })
  expect(gateway.got.at(-1)!.body.message).toMatch(/^KES 7,000.00 from halima yusuf/i)
  await expect.poll(() => inbox.got.length).toBe(2)

  // One that came late sends nothing, and one that the provider refuses says what to do.
  gateway.status = 401
  await till.send({ ref: "TLA1000004", amount: 8_000, account: "till", at: new Date(Date.now() - 3 * 3_600_000) })
  await words(page, "Nothing sent")
  await till.send({ ref: "TLA1000005", amount: 9_000, account: "till" })
  await words(page, "SMS to Amina not sent")
  await expect(page.getByText("The last message did not go out.")).toBeVisible()
  await page.getByRole("radio", { name: "Problems" }).click()
  await expect(page.getByText("SMS to Amina sent", { exact: true })).toHaveCount(0)
  await words(page, "SMS to Amina not sent")
  await look(page, "alert-problems")
  await start(page, "See if the phone was offline")
  await title(page, "Shop till")
})

test("changes, stops and removes an alert", async ({ page, server, inbox }) => {
  await begin(page, server.url, { inbox })
  await words(page, "Email works. What do you want to know about?")
  await start(page, "Every till payment")
  await expect(page.getByText("By email. For SMS too, set it up in Settings first.")).toBeVisible()
  await press(page, "Save and turn on")
  await field(page, "Your password").fill(owner.password)
  await press(page, "Save and turn on")
  await title(page, "Every till payment")

  await follow(page, "Edit")
  await title(page, "Edit Every till payment")
  await press(page, "Add a condition")
  await press(page, "Time of day")
  await pick(page, "From", "06:00")
  await wrong(page, "Choose two different hours.")
  await page.getByRole("region", { name: "When" }).getByRole("combobox", { name: "To" }).click()
  await page.getByRole("option", { name: "09:00" }).click()
  await press(page, "Change the text of message 1")
  await field(page, "Message").fill("We got [amount]")
  await page.getByRole("radio", { name: "Money goes out" }).click()
  await expect(page.getByText("You wrote this for money coming in. Check the words.")).toBeVisible()
  await press(page, "It is right")
  await expect(page.getByText("You wrote this for money coming in.")).toHaveCount(0)
  await press(page, "Change name")
  await field(page, "Name of the alert").fill("Early costs")
  await look(page, "alert-edit")
  // Nobody is new, so no password.
  await press(page, "Save")
  await title(page, "Early costs")
  await words(page, "Saved.")
  await words(page, "Money goes out")

  await start(page, "Alerts")
  await title(page, "Alerts")
  const on = page.getByRole("switch", { name: "Early costs" })
  await expect(on).toBeChecked()
  await on.click()
  await expect(on).not.toBeChecked()
  await expect(page.getByText("1 of 200 emails")).toBeVisible()
  await look(page, "alerts")
  await on.click()
  await expect(on).toBeChecked()

  // Without anyone left, it is off, and only Edit helps.
  await page.getByRole("link", { name: `Remove ${owner.name}, email` }).click()
  await title(page, `Remove ${owner.name}?`)
  await words(page, "Is turned off, because nobody else gets it")
  await look(page, "recipient-remove")
  await press(page, `Remove ${owner.name}`)
  await words(page, `${owner.name} was removed.`)
  await start(page, "Early costs")
  await expect(page.getByText("Nobody is left to send to.")).toBeVisible()
  await expect(page.getByRole("button", { name: "Turn on" })).toHaveCount(0)
  await look(page, "alert-nobody")

  await follow(page, "Remove this alert")
  await title(page, "Remove Early costs?")
  await look(page, "alert-remove")
  await press(page, "Remove alert")
  await title(page, "Alerts")
  await words(page, "Early costs was removed.")
  await words(page, "Email works. What do you want to know about?")
})
