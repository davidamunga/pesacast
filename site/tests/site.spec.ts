import { expect, test as base, type Page } from "@playwright/test"
import { readdirSync, readFileSync } from "node:fs"
import { read } from "../src/scripts/setup-link"

const names = (folder: string) => readdirSync(new URL(`../src/content/${folder}`, import.meta.url)).map((f) => f.replace(".md", ""))
const docs = names("docs")
const setup = "#to=https://a-shop-with-quite-a-long-name.example.co.ke/pesacast/connect&code=K7QF2M9DX4TRB8WN3HPC"
const pages = ["/", "/connect", `/connect${setup}`, ...names("pages").map((p) => `/${p}`), "/docs/", ...docs.filter((d) => d !== "index").map((d) => `/docs/${d}`)]

// Every test fails on an error in the page. Something that the security policy blocks is one too.
const test = base.extend({
  page: async ({ page }, use) => {
    const errors: string[] = []
    page.on("pageerror", (e) => errors.push(e.message))
    page.on("console", (m) => m.type() === "error" && errors.push(m.text()))
    page.on("request", (r) => /^https?:\/\/(?!localhost)/.test(r.url()) && errors.push(`asks another website: ${r.url()}`))
    await use(page)
    expect(errors).toEqual([])
  },
})

for (const path of pages) {
  test(`${path} fits every width`, async ({ page, isMobile }, info) => {
    test.skip(info.project.name !== "wide" && !isMobile, "once is enough")
    for (const width of isMobile ? [390] : [320, 390, 768, 1024, 1280, 1440]) {
      await page.setViewportSize({ width, height: 844 })
      await page.goto(path)
      await page.evaluate(() => document.fonts.ready)
      const found = await page.evaluate(() => {
        const seen = (e: Element) => e.getClientRects().length > 0
        const targets = [...document.querySelectorAll("a, button, summary, input")].filter((e) => seen(e) && !e.closest("p, li, td, .skip"))
        return {
          tooWide: document.documentElement.scrollWidth - innerWidth,
          small: targets.filter((e) => e.getBoundingClientRect().height < 44).map((e) => e.textContent),
          noIcon: [...document.querySelectorAll("use")].filter((e) => seen(e) && !e.getBoundingClientRect().width).length,
        }
      })
      expect(found, `at ${width}`).toEqual({ tooWide: 0, small: [], noIcon: 0 })
    }
  })
}

test("Cloudflare can count visits, and no other website can run a script", async ({ browser, baseURL }) => {
  const page = await browser.newPage({ baseURL })
  const other = "https://example.com/other.js"
  const counter = "https://static.cloudflareinsights.com/beacon.min.js/v1"
  const asked: string[] = []
  // Stands in for Cloudflare: its script, and the address on our own site that it reports to.
  await page.route(/^https:/, (route) => route.fulfill({ contentType: "text/javascript", headers: { "Access-Control-Allow-Origin": "*" }, body: `window.ran = (window.ran ?? "") + "${new URL(route.request().url()).host} "; fetch("/cdn-cgi/rum", { method: "POST" })` }))
  await page.route("**/cdn-cgi/rum", (route) => {
    asked.push(route.request().method())
    return route.fulfill({ status: 204 })
  })
  await page.goto("/")
  await page.evaluate(async (scripts) => {
    for (const src of scripts) {
      const script = Object.assign(document.createElement("script"), { type: "module", src, crossOrigin: "anonymous" })
      const done = new Promise((r) => (script.onload = script.onerror = r))
      document.body.append(script)
      await done
    }
  }, [other, counter])
  await expect.poll(() => asked).toEqual(["POST"])
  expect(await page.evaluate(() => (window as unknown as { ran: string }).ran)).toBe("static.cloudflareinsights.com ")
  await page.close()
})

test("a page that isn't there says so", async ({ request }) => {
  const answer = await request.get("/docs/nothing")
  expect(answer.status()).toBe(404)
  expect(await answer.text()).toContain("That page isn’t here.")
})

test("only the pages are for search engines, not the plain-text copies", async ({ request }) => {
  expect((await request.get("/docs/webhook")).headers()["x-robots-tag"]).toBeUndefined()
  const copy = await request.get("/docs/webhook.md")
  expect(copy.headers()["x-robots-tag"]).toBe("noindex")
  expect(await copy.text()).toMatch(/^# Get payments by webhook/)
})

test.describe("the demo", () => {
  test("shows each payment everywhere, and starts again", async ({ page }) => {
    await page.goto("/")
    const demo = page.locator("[data-demo]")
    const next = page.locator("[data-next]")
    const list = demo.locator("[data-list] li")
    await expect(list.first()).toHaveText(/MARY ATIENO.*\+3,200/)
    await next.click()
    await expect(page.locator("[data-said]")).toHaveText("New payment: KES 350 from BRIAN OTIENO")
    await expect(list.first()).toHaveText(/BRIAN OTIENOTLT8K1X9PD at 8:24 PM\+350/)
    await expect(list.nth(1)).toHaveText(/MARY/)
    await expect(list).toHaveCount(4)
    await next.click()
    await expect(next).toHaveText("Start again")
    await demo.getByRole("button", { name: "Browser" }).click()
    await expect(demo.locator(".today")).toHaveText("Received today KES 7,240")
    await expect(demo.locator("[data-list]")).toBeHidden()
    await demo.getByRole("button", { name: "Your software" }).click()
    await expect(demo.locator(".sample")).toContainText('"amount": 1200.00')
    await next.click()
    await expect(demo.locator(".sms-text")).toContainText("Ksh3,200.00 from MARY ATIENO")
  })

  test("shows the message, its button and the result together, in the order that Tab follows", async ({ page, viewport, browserName }) => {
    await page.goto("/")
    const next = page.locator("[data-next]")
    const parts = [page.locator(".sms-text"), next, page.locator("[data-demo] .tab-list"), page.locator(".toast")]
    const places = await Promise.all(parts.map(async (p) => (await p.boundingBox())!))
    if (viewport!.width < 900) {
      const tops = places.map((b) => b.y)
      expect(tops).toEqual([...tops].sort((a, b) => a - b))
      expect(places[3].y + places[3].height - places[0].y).toBeLessThan(480)
    }
    // Pressing it again and again must not need a second aim.
    const before = await next.evaluate((e) => (e as HTMLElement).offsetTop)
    for (let i = 0; i < 3; i++) {
      await next.click()
      expect(await next.evaluate((e) => (e as HTMLElement).offsetTop)).toBe(before)
    }
    if (browserName === "webkit") return // its Tab key leaves some controls out
    await next.focus()
    await page.keyboard.press("Tab")
    await expect(page.getByRole("button", { name: "Shop computer" })).toBeFocused()
  })

  test("leads developers on to both ways of getting payments", async ({ page }) => {
    await page.goto("/")
    const demo = page.locator("[data-demo]")
    await demo.getByRole("button", { name: "Your software" }).click()
    await expect(demo.getByRole("link", { name: "Straight from the phone" })).toHaveAttribute("href", "/docs/from-the-phone")
    await demo.getByRole("link", { name: "your server" }).click()
    await expect(page.locator("h1")).toHaveText("Get payments by webhook")
  })

  test("keeps its height, so nothing below it moves", async ({ page }) => {
    await page.goto("/")
    const heights = new Set<number>()
    for (const name of ["Shop computer", "Browser", "Your software"]) {
      await page.locator("[data-demo]").getByRole("button", { name }).click()
      heights.add(await page.locator("[data-demo]").evaluate((e) => (e as HTMLElement).offsetHeight))
    }
    expect(heights.size).toBe(1)
  })
})

/** Stands in for the clipboard: browsers differ in when they allow it. */
const clipboard = (page: Page, works: boolean) =>
  page.addInitScript((ok) => {
    const writeText = (text: string) => (ok ? ((window as never as { got: string }).got = text, Promise.resolve()) : Promise.reject(new Error()))
    Object.defineProperty(navigator, "clipboard", { value: { writeText } })
  }, works)
const got = (page: Page) => page.evaluate(() => (window as never as { got: string }).got)

test.describe("a setup link", () => {
  type Case = { after: string; host: string; to: string; why: string }
  const cases = JSON.parse(readFileSync(new URL("../../docs/setup-link-cases.json", import.meta.url), "utf8")) as { works: Case[]; refused: Case[] }
  const good = "#to=https://shop.example.com/pesacast/connect&code=K7QF2M9DX4TRB8WN3HPC"
  const android = "Mozilla/5.0 (Linux; Android 14; A666L) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Mobile Safari/537.36"

  test("is read as the app reads it", () => {
    for (const { after, host, to } of cases.works) {
      const link = read(after)
      expect(link, after).toMatchObject({ host, to })
      // The code on a computer's screen leads the phone to the same place.
      expect(read(new URL(link!.link).hash), link!.link).toMatchObject({ host, to })
    }
    for (const { after, why } of cases.refused.filter((c) => !c.after.startsWith("?"))) expect(read(after), why).toBeUndefined()
  })

  test("opens the app on a phone", async ({ browser, baseURL }) => {
    const page = await browser.newPage({ baseURL, userAgent: android })
    const asked: string[] = []
    page.on("request", (r) => asked.push(r.url()))
    await page.goto(`/connect${good}`)
    await expect(page.locator("h1")).toHaveText("Connect PesaCast")
    await expect(page.getByText("Connects this phone to shop.example.com")).toBeVisible()
    await expect(page.getByText("PesaCast didn’t make this link")).toBeVisible()
    const open = (await page.getByRole("link", { name: "Open in PesaCast" }).getAttribute("href"))!
    expect(open).toMatch(/^intent:\/\/pesacast\.com\/connect#to=https%3A%2F%2Fshop\.example\.com%2Fpesacast%2Fconnect&code=K7QF2M9DX4TRB8WN3HPC#Intent;scheme=https;package=com\.pesacast\.android;S\.browser_fallback_url=http[^;]*%2Fdocs%2Fphone;end$/)
    await expect(page.getByRole("link", { name: "Download for Android" })).toHaveAttribute("href", /\.apk$/)
    expect(asked.filter((url) => url.includes("K7QF2M9DX4") || url.includes("shop.example"))).toEqual([])
    await page.close()
  })

  test("shows a code on a computer, which the phone's camera reads", async ({ page }) => {
    await page.goto(`/connect${good}`)
    await expect(page.locator("h1")).toHaveText("Open this on the phone")
    await expect(page.getByRole("img", { name: "Setup link to scan with the phone" })).toBeVisible()
    await expect(page.getByText("Connects the phone to shop.example.com")).toBeVisible()
    await page.getByRole("button", { name: "This is that phone" }).click()
    await expect(page.getByRole("link", { name: "Open in PesaCast" })).toBeVisible()
    // Another link in the same tab.
    await page.evaluate(() => (location.hash = "#to=https://other.example.com/c&code=AAAAAAAAAAAAAAAAAAAA"))
    await expect(page.getByText("Connects the phone to other.example.com")).toBeVisible()
  })

  test("says when it isn't complete, and shows nothing from it", async ({ page }) => {
    for (const after of ["", "#to=https://shop.example.com/c", "#to=https://<img src=x onerror=alert(1)>.example/c&code=K7QF2M9DX4TRB8WN3HPC"]) {
      await page.goto("/docs/")
      await page.goto(`/connect${after}`)
      await expect(page.locator("h1")).toHaveText("This link isn’t complete")
      await expect(page.getByText("PesaCast didn’t make this link")).toBeHidden()
      await expect(page.locator("main img")).toHaveCount(0)
    }
    await page.getByRole("link", { name: "How setup links work" }).click()
    await expect(page.locator("h1")).toHaveText("Setup link")
  })

  test("has a page that cannot send anything, and names the app that may open it", async ({ request }) => {
    const policy = (await request.get("/connect")).headers()["content-security-policy"]
    expect(policy).toContain("script-src 'self'; connect-src 'none'")
    const names = await request.get("/.well-known/assetlinks.json")
    expect(names.headers()["content-type"]).toContain("application/json")
    expect((await names.json())[0].target.package_name).toBe("com.pesacast.android")
  })
})

test.describe("the docs", () => {
  test("copy the code that shows, and the whole page", async ({ page }) => {
    await clipboard(page, true)
    await page.goto("/docs/webhook")
    await page.getByRole("button", { name: "PHP" }).click()
    const php = page.locator("[data-on] [data-copy]")
    await php.click()
    await expect(php).toHaveText("Copied")
    expect(await got(page)).toMatch(/^<\?php\n/)
    await page.locator("[data-copy-page]:visible").click()
    const text = await got(page)
    expect(text).toMatch(/^# Get payments by webhook\n/)
    expect(text).toContain("import hashlib")
    expect(text).toContain("](https://pesacast.com/docs/api.md)")
  })

  test("select the code when copying is blocked, and never say Copied", async ({ page }) => {
    await clipboard(page, false)
    await page.goto("/docs/webhook")
    const copy = page.locator("[data-copy]").first()
    const width = (await copy.boundingBox())!.width
    await copy.click()
    await expect(copy).toHaveText(/^Press/)
    await expect(page.locator("[data-said]")).toContainText("The text is selected")
    expect(await page.evaluate(() => getSelection()!.toString())).toContain("X-PesaCast-Signature")
    expect((await copy.boundingBox())!.width).toBe(width)
    const whole = page.locator("[data-copy-page]:visible")
    await whole.click()
    await expect(whole).toHaveText("Can’t copy here")
  })

  test("find a page by its title", async ({ page }) => {
    await page.goto("/docs/")
    const shown = page.locator(".menu a:visible")
    await page.getByLabel("Find a page").fill("api")
    await expect(shown).toHaveText(["Ask with the API", "API reference"])
    await page.getByLabel("Find a page").fill("zzz")
    await expect(page.getByText("No page has that in its title.").locator("visible=true")).toBeVisible()
    await page.getByLabel("Find a page").fill("")
    await expect(shown).toHaveCount(docs.length)
  })

  test("keep the menu and the contents in view", async ({ page, viewport }) => {
    test.skip(viewport!.width < 1081)
    await page.goto("/docs/webhook")
    await page.evaluate(() => scrollTo(0, 2000))
    for (const part of [".side", ".toc"]) await expect.poll(() => page.locator(part).evaluate((e) => e.getBoundingClientRect().top)).toBe(0)
  })

  test("follow each other with Next", async ({ page }) => {
    await page.goto("/docs/")
    for (let i = 1; i < docs.length; i++) await page.locator(".near a").last().click()
    await expect(page.locator("h1")).toHaveText("When something is wrong")
  })
})

test("the phone guide downloads the app itself, not a list of files", async ({ page, request }) => {
  await page.goto("/docs/phone")
  const button = page.getByRole("link", { name: "Download for Android" })
  await expect(button).toBeInViewport()
  const file = /\/releases\/download\/pesacast@(\d+\.\d+\.\d+)\/pesacast-\1\.apk$/
  await expect(button).toHaveAttribute("href", file)
  expect(await (await request.get("/docs/phone.md")).text()).toMatch(/\[Download for Android[^\]]*\]\(https:[^)]+\.apk\)/)
})

test("only a phone offers to email the steps for the computer", async ({ page, viewport }) => {
  await page.goto("/")
  const link = page.getByText("Email the computer steps to yourself")
  await expect(link).toBeVisible({ visible: viewport!.width < 768 })
  expect(decodeURIComponent((await link.getAttribute("href"))!)).toContain("https://pesacast.com/docs/desktop")
})

test("the keyboard can skip the menu", async ({ page, browserName }) => {
  test.skip(browserName === "webkit", "Safari's Tab key leaves links out unless you turn that on")
  await page.goto("/docs/webhook")
  await page.keyboard.press("Tab")
  await expect(page.getByRole("link", { name: "Skip to the content" })).toBeFocused()
  await page.keyboard.press("Enter")
  await page.keyboard.press("Tab")
  expect(await page.evaluate(() => !!document.activeElement!.closest("main"))).toBe(true)
})

test.describe("without scripts", () => {
  test.use({ javaScriptEnabled: false })
  test("every sample shows, and no button that does nothing", async ({ page }) => {
    await page.goto("/docs/webhook")
    for (const start of ["node:crypto", "import hashlib", "<?php"]) await expect(page.locator("pre", { hasText: start })).toBeVisible()
    await expect(page.locator("button:visible")).toHaveCount(0)
    await page.goto("/")
    await expect(page.locator("button:visible")).toHaveCount(0)
    await expect(page.locator("[data-list]")).toBeVisible()
    await page.goto(`/connect${setup}`)
    await expect(page.locator("button:visible")).toHaveCount(0)
    await expect(page.getByText("Open your link on the Android phone")).toBeVisible()
  })
})
