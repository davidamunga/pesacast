import { readFileSync } from "node:fs"
import http from "node:http"
import https from "node:https"
import type { AddressInfo } from "node:net"
import { certFile, keyFile } from "./build"

/** Adds HTTPS in front of a server, as Caddy does. While the server is stopped, nothing answers. */
export async function withHttps(to: string) {
  const { hostname, port } = new URL(to)
  const front = https.createServer({ key: readFileSync(keyFile), cert: readFileSync(certFile) }, (req, res) => {
    const ask = http.request({ hostname, port, method: req.method, path: req.url, headers: req.headers }, (answer) => {
      res.writeHead(answer.statusCode ?? 502, answer.headers)
      res.flushHeaders()
      answer.pipe(res)
      answer.on("error", () => res.destroy())
    })
    ask.on("error", () => res.destroy())
    res.on("close", () => ask.destroy())
    req.pipe(ask)
  })
  await new Promise<void>((ready) => front.listen(0, "127.0.0.1", ready))
  return {
    url: `https://127.0.0.1:${(front.address() as AddressInfo).port}`,
    close: () => {
      front.closeAllConnections()
      front.close()
    },
  }
}
