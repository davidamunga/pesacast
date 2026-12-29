// Serves dist the way a host does: /docs/webhook is docs/webhook.html, with the headers from _headers.
import { existsSync, readFileSync, statSync } from "node:fs"
import { createServer } from "node:http"
import { extname } from "node:path"
import { fileURLToPath } from "node:url"

const dist = fileURLToPath(new URL("../dist", import.meta.url))
const types = { ".html": "text/html", ".css": "text/css", ".js": "text/javascript", ".svg": "image/svg+xml", ".png": "image/png", ".webp": "image/webp", ".ico": "image/x-icon", ".woff2": "font/woff2" }
const everyPage = readFileSync(`${dist}/_headers`, "utf8").split("\n/*\n")[1].split("\n\n")[0]
const headers = Object.fromEntries(everyPage.split("\n").map((line) => line.trim().split(/: (.*)/)))

createServer((request, response) => {
  const path = new URL(request.url, "http://localhost").pathname.replaceAll("..", "")
  const found = [path, `${path}.html`, `${path}/index.html`].map((p) => dist + p).find((p) => existsSync(p) && statSync(p).isFile())
  const file = found ?? `${dist}/404.html`
  response.writeHead(found ? 200 : 404, { ...headers, "Content-Type": `${types[extname(file)] ?? "text/plain"}; charset=utf-8` })
  response.end(readFileSync(file))
}).listen(4174)
