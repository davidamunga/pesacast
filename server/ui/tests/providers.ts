import type { Page } from "@playwright/test"
import { createServer } from "node:http"
import { createServer as createSocketServer, type AddressInfo, type Socket } from "node:net"
import { expect, test as base } from "./server"

export type Inbox = { port: number; got: string[] }
export type Gateway = { url: string; status: number; got: { body: Record<string, string>; auth?: string }[] }

export const test = base.extend<{ inbox: Inbox; gateway: Gateway }>({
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

export const title = (page: Page, name: string) => expect(page.getByRole("heading", { level: 1, name, exact: true })).toBeVisible()
export const press = (page: Page, name: string) => page.getByRole("button", { name, exact: true }).click()
export const follow = (page: Page, name: string) => page.getByRole("main").getByRole("link", { name, exact: true }).click()
export const field = (page: Page, name: string) => page.getByLabel(name, { exact: true })
export const wrong = (page: Page, text: string) => expect(page.locator("[data-slot=field-error]").filter({ hasText: text })).toBeVisible()
export const pick = async (page: Page, name: string, item: string) => {
  await page.getByRole("combobox", { name, exact: true }).click()
  await page.getByRole("option", { name: item, exact: true }).click()
}
