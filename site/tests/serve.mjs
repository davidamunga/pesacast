// Serves dist the way a host does: /docs/webhook is docs/webhook.html, with the headers from _headers.
import { existsSync, readFileSync, statSync } from "node:fs"
import { createServer } from "node:http"
import { extname } from "node:path"
import { fileURLToPath } from "node:url"

const dist = fileURLToPath(new URL("../dist", import.meta.url))
const types = { ".html": "text/html", ".css": "text/css", ".js": "text/javascript", ".svg": "image/svg+xml", ".png": "image/png", ".webp": "image/webp", ".ico": "image/x-icon", ".woff2": "font/woff2" }

// Each block is a path, where * is anything, and its headers. Every block that matches counts.
const rules = readFileSync(`${dist}/_headers`, "utf8").replace(/^#.*\n/gm, "").trim().split("\n\n").map((block) => {
  const [path, ...lines] = block.trim().split("\n")
  const pattern = new RegExp(`^${path.replaceAll(".", "\\.").split("*").join(".*")}$`)
  return { pattern, headers: Object.fromEntries(lines.map((line) => line.trim().split(/: (.*)/).slice(0, 2))) }
})

createServer((request, response) => {
  const path = new URL(request.url, "http://localhost").pathname.replaceAll("..", "")
  const found = [path, `${path}.html`, `${path}/index.html`].map((p) => dist + p).find((p) => existsSync(p) && statSync(p).isFile())
  const headers = Object.assign({}, ...rules.filter((r) => r.pattern.test(path)).map((r) => r.headers))
  const file = found ?? `${dist}/404.html`
  response.writeHead(found ? 200 : 404, { ...headers, "Content-Type": `${types[extname(file)] ?? "text/plain"}; charset=utf-8` })
  response.end(readFileSync(file))
}).listen(4174)
